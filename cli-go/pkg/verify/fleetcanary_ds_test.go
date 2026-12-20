// SPDX-License-Identifier: AGPL-3.0-only

package verify_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// The canary's requests to the discovery service.
//
// ⛔ The DS limits every address: its key endpoint to 30 requests an hour, its
// site check to 300. A run that fetched the DS key once per site had 46 of 76
// fetches refused and reported 45 registrations "not checked". Three rules keep
// a run inside the limits and honest about it:
//
//   - ONE KEY SET for the run (discovery.DSKeys): each DS key is fetched once.
//   - A PACE between site checks, and a BUDGET of site checks per run below the
//     DS's hourly limit. A site past the budget is reported as not checked
//     because of the budget, never as absent.
//   - A 429 is THROTTLED, not "not checked", and a throttled registration makes
//     the run NOT EVIDENCE, as a throttled polis.pub fetch does.

// fleetDSCaller names the canary in the User-Agent of its DS requests
// (`polis-go/<version> (fleet-canary)`, discovery.UserAgent).
const fleetDSCaller = "fleet-canary"

// defaultFleetDSInterval is the gap between two site checks. 300 an hour is the
// DS's per-address limit; the budget below keeps a run inside it, and the gap
// keeps three concurrent workers from arriving as a burst.
const defaultFleetDSInterval = 250 * time.Millisecond

// defaultFleetDSBudget is the most site checks one run sends: below the DS's
// 300 an hour, leaving room for another run's or a person's requests.
const defaultFleetDSBudget = 250

type fleetDS struct {
	url      string
	hc       *http.Client
	keys     *discovery.DSKeys
	interval time.Duration
	budget   int

	mu   sync.Mutex
	last time.Time
	used int
}

func newFleetDS(url string) *fleetDS {
	hc := &http.Client{Timeout: 30 * time.Second}
	d := &fleetDS{
		url:      url,
		hc:       hc,
		keys:     discovery.NewDSKeys(hc, "").WithCaller(fleetDSCaller).WithTTL(time.Hour),
		interval: defaultFleetDSInterval,
		budget:   defaultFleetDSBudget,
	}
	if v, err := time.ParseDuration(os.Getenv("POLIS_FLEET_DS_INTERVAL")); err == nil && v >= 0 {
		d.interval = v
	}
	if v, err := strconv.Atoi(os.Getenv("POLIS_FLEET_DS_BUDGET")); err == nil && v >= 0 {
		d.budget = v
	}
	return d
}

// take waits out the pace and spends one site check from the budget. False
// means the budget is spent and the request must not be sent.
func (d *fleetDS) take() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.used >= d.budget {
		return false
	}
	if wait := d.interval - time.Since(d.last); !d.last.IsZero() && wait > 0 {
		time.Sleep(wait)
	}
	d.last = time.Now()
	d.used++
	return true
}

func reportFleetDS(t *testing.T, ft *fleetTally) {
	t.Helper()
	if ft.ds == nil {
		return
	}
	t.Logf("DISCOVERY SERVICE: %d site check(s) of a budget of %d, %v apart; %d key fetch(es) (one key set for the run, entries trusted for %v)",
		ft.ds.used, ft.ds.budget, ft.ds.interval, ft.ds.keys.Fetches(), ft.ds.keys.TTL())
	if len(ft.regOverBudget) > 0 {
		t.Logf("  registration NOT CHECKED, over the DS request budget: %d site(s): %s", len(ft.regOverBudget), strings.Join(ft.regOverBudget, ", "))
	}
	// ⛔ The same rule as a throttled site: a 429 says nothing about the
	// registration, and a run that met one is not evidence for it.
	if len(ft.regThrottled) > 0 {
		t.Errorf("REGISTRATION THROTTLED: %d registration(s) were refused by the DS's limit and NOT CHECKED — this run IS NOT EVIDENCE for them: %s",
			len(ft.regThrottled), strings.Join(ft.regThrottled, "; "))
	}
}

// canaryDS is a DS that signs a registration for any domain under one key,
// counting key fetches; keyRefused makes the key endpoint answer 429.
func canaryDS(t *testing.T, keyRefused bool) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int64
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/sites/check":
			domain := r.URL.Query().Get("domain")
			canonical, _ := discovery.SiteRegistrationCanonicalJSON(1, domain)
			sig, _ := signing.SignContent(canonical, priv)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"is_registered": true, "domain": domain, "registration_version": 1,
				"service_attestation": sig, "attestation_key_id": "ds-test-01",
			})
		case "/v1/sites/public-key":
			fetches.Add(1)
			if keyRefused {
				http.Error(w, `{"error":"rate limited"}`, http.StatusTooManyRequests)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"public_key": strings.TrimSpace(string(pub)), "key_id": "ds-test-01"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ds.Close)
	return ds, &fetches
}

func canaryTally(dsURL string) *fleetTally {
	ft := &fleetTally{byType: map[string]*typeTally{}, ds: newFleetDS(dsURL)}
	ft.ds.interval = 0
	return ft
}

// ⭐ The canary's registration pass over a fleet larger than the DS's key limit
// fetches the key once and checks every registration.
func TestTheCanaryChecksEveryRegistrationWithOneKeyFetch(t *testing.T) {
	ds, fetches := canaryDS(t, false)
	ft := canaryTally(ds.URL)
	const sites = 76
	for i := 0; i < sites; i++ {
		checkFleetRegistration(ft, fmt.Sprintf("https://site%02d.polis.pub", i))
	}
	if got := ft.byType["registration"].verified; got != sites {
		t.Errorf("verified %d of %d registrations; notes %v", got, sites, ft.notes)
	}
	if fetches.Load() != 1 {
		t.Errorf("%d sites made %d key fetches, want 1", sites, fetches.Load())
	}
}

// A 429 is throttled, never "not checked" in the notes, and never invalid.
func TestTheCanaryReportsARefusedKeyAsThrottled(t *testing.T) {
	ds, fetches := canaryDS(t, true)
	ft := canaryTally(ds.URL)
	for i := 0; i < 10; i++ {
		checkFleetRegistration(ft, fmt.Sprintf("https://site%02d.polis.pub", i))
	}
	if len(ft.regThrottled) != 10 || len(ft.notes) != 0 || len(ft.failures) != 0 {
		t.Errorf("want 10 throttled, no notes, no failures; got %d throttled, notes %v, failures %v", len(ft.regThrottled), ft.notes, ft.failures)
	}
	if fetches.Load() != 1 {
		t.Errorf("a refusal was retried: %d key fetches, want 1", fetches.Load())
	}
}

// Past the budget, nothing is sent and the site is named as over budget.
func TestTheCanaryStopsAskingTheDSAtItsBudget(t *testing.T) {
	ds, _ := canaryDS(t, false)
	ft := canaryTally(ds.URL)
	ft.ds.budget = 4
	for i := 0; i < 6; i++ {
		checkFleetRegistration(ft, fmt.Sprintf("https://site%02d.polis.pub", i))
	}
	if ft.ds.used != 4 || len(ft.regOverBudget) != 2 || ft.byType["registration"].verified != 4 {
		t.Errorf("used %d, over budget %v, verified %d", ft.ds.used, ft.regOverBudget, ft.byType["registration"].verified)
	}
}
