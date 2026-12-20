// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// agentDS is a fake discovery service that records the User-Agent of every
// request it is sent.
type agentDS struct {
	*httptest.Server
	mu     sync.Mutex
	agents map[string][]string // path -> agents
}

func newAgentDS(t *testing.T) *agentDS {
	t.Helper()
	_, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSpace(string(pub))
	d := &agentDS{agents: map[string][]string{}}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		d.agents[r.URL.Path] = append(d.agents[r.URL.Path], r.Header.Get("User-Agent"))
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/sites/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"rows": []any{}, "next_cursor": nil})
		case "/.well-known/polis", "/v1/sites/public-key":
			_ = json.NewEncoder(w).Encode(map[string]string{"public_key": key, "key_id": "k1"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *agentDS) all() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, a := range d.agents {
		out = append(out, a...)
	}
	return out
}

func (d *agentDS) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.agents = map[string][]string{}
}

// withProduct sets the program name for one test and puts the old one back.
func withProduct(t *testing.T, product, version string) {
	t.Helper()
	uaMu.RLock()
	p, v := uaProduct, uaVersion
	uaMu.RUnlock()
	SetProduct(product, version)
	t.Cleanup(func() { SetProduct(p, v) })
}

var uaShape = regexp.MustCompile(`^polis-[a-z-]+/[0-9A-Za-z.+-]+( \([a-z-]+\))?$`)

// ⛔ Every way of building a Client carries the User-Agent, a bare struct
// literal included: it is set where every request goes out (doWithTiming), not
// by a constructor a caller can skip.
func TestEveryDSRequestNamesTheProgramAndVersion(t *testing.T) {
	withProduct(t, "polis-test", "1.2.3")
	ds := newAgentDS(t)
	hc := &http.Client{Timeout: 5 * time.Second}

	clients := map[string]*Client{
		"NewClient":                        NewClient(ds.URL),
		"NewClientWithHTTP":                NewClientWithHTTP(ds.URL, hc),
		"NewAuthenticatedClient":           NewAuthenticatedClient(ds.URL, "", nil),
		"NewAuthenticatedClientWithHTTP":   NewAuthenticatedClientWithHTTP(ds.URL, "", nil, hc),
		"a struct literal, no constructor": {BaseURL: ds.URL, HTTPClient: hc},
	}
	for name, c := range clients {
		ds.reset()
		if _, err := c.ListSites(SiteListOptions{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := ds.all()
		if len(got) != 1 || got[0] != "polis-test/1.2.3" {
			t.Errorf("%s: User-Agent %q, want [polis-test/1.2.3]", name, got)
		}
	}
}

func TestARoleIsNamedOnTheClientAndItsKeyFetches(t *testing.T) {
	withProduct(t, "polis-hosted", "0.73.0")
	ds := newAgentDS(t)
	c := NewClient(ds.URL).As("clerk")
	if _, err := c.ListSites(SiteListOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.DSKeyCache.GetKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDSKeys(nil, "").WithCaller("judge").Key(ds.URL, ""); err != nil {
		t.Fatal(err)
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if got := ds.agents["/v1/sites/list"]; len(got) != 1 || got[0] != "polis-hosted/0.73.0 (clerk)" {
		t.Errorf("list: %q, want polis-hosted/0.73.0 (clerk)", got)
	}
	wk := ds.agents["/.well-known/polis"]
	if len(wk) != 2 || wk[0] != "polis-hosted/0.73.0 (clerk)" || wk[1] != "polis-hosted/0.73.0 (judge)" {
		t.Errorf("key fetches: %q, want the clerk's then the judge's", wk)
	}
}

func TestARequestBuiltOutsideAClientCarriesTheUserAgent(t *testing.T) {
	withProduct(t, "polis-cli-go", "0.73.0")
	ds := newAgentDS(t)
	req, err := NewRequest(context.Background(), http.MethodGet, ds.URL+"/v1/projections?all=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if _, err := FetchDSPublicKey(nil, ds.URL, "k1", ""); err != nil {
		t.Fatal(err)
	}
	for _, a := range ds.all() {
		if a != "polis-cli-go/0.73.0" {
			t.Errorf("User-Agent %q, want polis-cli-go/0.73.0", a)
		}
	}
	if n := len(ds.all()); n != 2 {
		t.Errorf("%d request(s), want 2", n)
	}
}

func TestTheUserAgentHasOneShape(t *testing.T) {
	withProduct(t, "polis-hosted", "0.73.0")
	for _, role := range []string{"", "clerk", "site-latest"} {
		ua := UserAgent(role)
		if !uaShape.MatchString(ua) || strings.Contains(ua, "Go-http-client") {
			t.Errorf("UserAgent(%q) = %q, not product/version (role)", role, ua)
		}
	}
	SetProduct("", "") // empty keeps what is set
	if UserAgent("") != "polis-hosted/0.73.0" {
		t.Errorf("an empty SetProduct changed the name: %q", UserAgent(""))
	}
}
