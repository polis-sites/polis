// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// keyDS is a discovery service that signs a registration for any domain and
// serves its key by id, counting the key fetches it answers. refuse makes the
// key endpoint answer 429, as ds.polis.pub does past its per-address limit.
type keyDS struct {
	*httptest.Server
	priv      []byte
	keyFetch  atomic.Int64
	refuse    atomic.Bool
	pub       atomic.Value // string
	lastAgent atomic.Value // string
}

const keyDSKeyID = "ds-test-01"

func newKeyDS(t *testing.T) *keyDS {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	d := &keyDS{priv: priv}
	d.pub.Store(strings.TrimSpace(string(pub)))
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sites/public-key" {
			http.NotFound(w, r)
			return
		}
		d.keyFetch.Add(1)
		d.lastAgent.Store(r.Header.Get("User-Agent"))
		if d.refuse.Load() {
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		if r.URL.Query().Get("key_id") != keyDSKeyID {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"public_key": d.pub.Load().(string), "key_id": keyDSKeyID})
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *keyDS) attest(t *testing.T, domain string) string {
	t.Helper()
	canonical, err := SiteRegistrationCanonicalJSON(1, domain)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := signing.SignContent(canonical, d.priv)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// ⭐ The fix, counted: verifying the registrations of many sites, all made with
// one DS key, fetches that key ONCE. Before the shared set, this was one fetch
// per site, and past 30 an hour the DS refused the rest.
func TestManySitesVerifyAgainstOneKeyFetch(t *testing.T) {
	ds := newKeyDS(t)
	keys := NewDSKeys(ds.Client(), "")

	const sites = 120
	var wg sync.WaitGroup
	errs := make(chan error, sites)
	for i := 0; i < sites; i++ {
		domain := fmt.Sprintf("site%03d.polis.pub", i)
		att := ds.attest(t, domain)
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- VerifyRegistrationAttestationWith(keys, ds.URL, domain, 1, keyDSKeyID, att)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a valid registration must verify: %v", err)
		}
	}
	if got := ds.keyFetch.Load(); got != 1 {
		t.Errorf("%d sites made %d key fetches; one key should be fetched once", sites, got)
	}
	if keys.Fetches() != 1 {
		t.Errorf("the set counts %d fetches, want 1", keys.Fetches())
	}
}

// Sharing a key does not share a verdict: a signature over another domain still
// fails, against the cached key.
func TestACachedKeyStillRefusesAnAttestationForAnotherDomain(t *testing.T) {
	ds := newKeyDS(t)
	keys := NewDSKeys(ds.Client(), "")
	if err := VerifyRegistrationAttestationWith(keys, ds.URL, "a.polis.pub", 1, keyDSKeyID, ds.attest(t, "a.polis.pub")); err != nil {
		t.Fatal(err)
	}
	err := VerifyRegistrationAttestationWith(keys, ds.URL, "b.polis.pub", 1, keyDSKeyID, ds.attest(t, "a.polis.pub"))
	if err == nil || keyUnavailable(err) {
		t.Fatalf("an attestation for another domain must NOT verify, and not as 'not checked': %v", err)
	}
	if ds.keyFetch.Load() != 1 {
		t.Errorf("key fetched %d times, want 1", ds.keyFetch.Load())
	}
}

// ⚠️ A refusal is cached too: one 429 is not retried for every site that names
// the same key, and every one of them reports NOT CHECKED.
func TestARefusedKeyFetchIsNotRetriedForEverySite(t *testing.T) {
	ds := newKeyDS(t)
	ds.refuse.Store(true)
	keys := NewDSKeys(ds.Client(), "")
	for i := 0; i < 50; i++ {
		domain := fmt.Sprintf("s%d.polis.pub", i)
		err := VerifyRegistrationAttestationWith(keys, ds.URL, domain, 1, keyDSKeyID, ds.attest(t, domain))
		if !keyUnavailable(err) {
			t.Fatalf("a refused key fetch must read as NOT CHECKED, got %v", err)
		}
		if !errors.Is(err, ErrRateLimited) {
			t.Fatalf("a 429 must stay recognisable as one, so a caller can report it as throttled: %v", err)
		}
	}
	if ds.keyFetch.Load() != 1 {
		t.Errorf("50 sites behind one refusal made %d key fetches, want 1", ds.keyFetch.Load())
	}
}

// The bound on staleness: an entry older than the TTL is fetched again, so a
// key the DS changes is seen within TTL.
func TestAKeyIsFetchedAgainAfterItsTTL(t *testing.T) {
	ds := newKeyDS(t)
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	keys := NewDSKeys(ds.Client(), "")
	keys.now = func() time.Time { return now }
	if keys.TTL() != DefaultDSKeyTTL {
		t.Fatalf("TTL %v, want the default %v", keys.TTL(), DefaultDSKeyTTL)
	}

	first, err := keys.Key(ds.URL, keyDSKeyID)
	if err != nil {
		t.Fatal(err)
	}
	_, newPub, _ := signing.GenerateKeypair()
	ds.pub.Store(strings.TrimSpace(string(newPub)))

	now = now.Add(DefaultDSKeyTTL - time.Second)
	if k, _ := keys.Key(ds.URL, keyDSKeyID); k != first || ds.keyFetch.Load() != 1 {
		t.Fatalf("inside the TTL the cached key must be used without a fetch (fetches %d)", ds.keyFetch.Load())
	}
	now = now.Add(2 * time.Second)
	k, err := keys.Key(ds.URL, keyDSKeyID)
	if err != nil {
		t.Fatal(err)
	}
	if k == first || ds.keyFetch.Load() != 2 {
		t.Errorf("past the TTL the key must be fetched again and the new one returned (fetches %d)", ds.keyFetch.Load())
	}
}

// Different DSes and different key ids are different entries.
func TestEachDSAndKeyIDIsItsOwnEntry(t *testing.T) {
	a, b := newKeyDS(t), newKeyDS(t)
	keys := NewDSKeys(nil, "")
	for i := 0; i < 5; i++ {
		keys.Key(a.URL, keyDSKeyID)
		keys.Key(b.URL, keyDSKeyID)
		keys.Key(a.URL+"/", keyDSKeyID) // the same DS
		keys.Key(a.URL, "ds-other")
	}
	if a.keyFetch.Load() != 2 || b.keyFetch.Load() != 1 {
		t.Errorf("fetches: a=%d (want 2: two key ids), b=%d (want 1)", a.keyFetch.Load(), b.keyFetch.Load())
	}
}

func TestTheCallerIsNamedOnAKeyFetch(t *testing.T) {
	ds := newKeyDS(t)
	if _, err := NewDSKeys(ds.Client(), "").WithCaller("judge").Key(ds.URL, keyDSKeyID); err != nil {
		t.Fatal(err)
	}
	if got, _ := ds.lastAgent.Load().(string); got != UserAgent("judge") {
		t.Errorf("User-Agent %q, want %q", got, UserAgent("judge"))
	}
}

// keyUnavailable reports whether err is a could-not-check.
func keyUnavailable(err error) bool { return errors.Is(err, ErrDSKeyUnavailable) }
