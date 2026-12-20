// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/feed"
	"github.com/polis-sites/polis/cli-go/pkg/following"
)

// routeHosts sends a request for https://<host>/… to the test server named
// for that host, so a site is "followed" at its real address and read from a
// fake one.
type routeHosts map[string]string

func (h routeHosts) RoundTrip(req *http.Request) (*http.Response, error) {
	to, ok := h[req.URL.Hostname()]
	if !ok {
		return nil, &url.Error{Op: "dial", URL: req.URL.String(), Err: os.ErrNotExist}
	}
	u, _ := url.Parse(to)
	r := req.Clone(req.Context())
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(r)
}

func followAll(t *testing.T, s *Server, urls ...string) {
	t.Helper()
	ff, err := following.LoadSite(s.Site())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range urls {
		ff.Add(u)
	}
	if err := following.SaveSigned(s.Site(), ff, s.PrivateKey); err != nil {
		t.Fatal(err)
	}
}

// ⭐ With no discovery service, a self-hosted owner app's network feed fills
// from the followed sites themselves: one served by a polis server (a real
// one, here), one by a static host. A site that does not answer later keeps
// what was read from it.
func TestTheNetworkFeedFillsFromFollowedSitesWithNoDiscoveryService(t *testing.T) {
	// bob runs polis: he publishes through the API, and his server serves his
	// index.
	bob, bobRoutes := queryRoutes(t)
	bob.BaseURL = "https://bob.example"
	if code, body := apiCall(t, bobRoutes, "POST", "/v1/content/post", mint(t, bob), `{"markdown":"# Bob on a polis server\n\nhello"}`); code != http.StatusCreated {
		t.Fatalf("bob's publish = %d %s", code, body)
	}
	bobHost := httptest.NewServer(bobRoutes)
	defer bobHost.Close()

	// carol's site is static files.
	static := t.TempDir()
	idx := filepath.Join(static, filepath.FromSlash(feed.IndexPath))
	_ = os.MkdirAll(filepath.Dir(idx), 0o755)
	if err := os.WriteFile(idx, []byte(`{"type":"post","path":"content/pub.polis.core/post/20261217/c.md","title":"Carol on a static host","published":"2026-12-17T09:00:00Z","current_version":"sha256:cc"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	carolHost := httptest.NewServer(http.FileServer(http.Dir(static)))

	alice, aliceRoutes := queryRoutes(t)
	alice.BaseURL = "https://alice.example"
	alice.DiscoveryURL = "" // DISCOVERY_SERVICE_URL=none
	alice.directFeedClient = &http.Client{Transport: routeHosts{"bob.example": bobHost.URL, "carol.example": carolHost.URL}}
	followAll(t, alice, "https://bob.example", "https://carol.example")

	if got := alice.runUnifiedSync(); got.NewFeedItems != 2 {
		t.Fatalf("the sync added %d feed items, want 2", got.NewFeedItems)
	}

	// The owner app reads its network through /pql/ (here through /v1/query).
	w := get(t, aliceRoutes, "/v1/query?pql=all+posts+from+my+network", mint(t, alice))
	if w.Code != http.StatusOK {
		t.Fatalf("network read = %d %s", w.Code, w.Body.String())
	}
	for _, want := range []string{"Bob on a polis server", "Carol on a static host"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("the owner's network feed lacks %q:\n%s", want, w.Body.String())
		}
	}

	// carol goes away: her post stays.
	carolHost.Close()
	alice.directFeed.Now = func() time.Time { return time.Now().Add(feed.DirectMinInterval + time.Minute) }
	alice.runUnifiedSync()
	items, err := alice.feedCacheForScope("network").List()
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, it.Title)
	}
	if len(items) != 2 {
		t.Fatalf("after carol stopped answering the feed holds %v, want both posts", titles)
	}
	raw, _ := json.Marshal(titles)
	if !strings.Contains(string(raw), "Carol on a static host") {
		t.Fatalf("carol's post was dropped: %s", raw)
	}
}
