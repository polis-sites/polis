// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// hostRouter sends a request for "https://<host>/..." to the fake site the
// test named for that host (POLIS_TEST_DISCOVER_SITES=host=url,...).
type hostRouter map[string]*url.URL

func (h hostRouter) RoundTrip(req *http.Request) (*http.Response, error) {
	if to, ok := h[req.URL.Hostname()]; ok {
		r := req.Clone(req.Context())
		r.URL.Scheme, r.URL.Host = to.Scheme, to.Host
		return http.DefaultTransport.RoundTrip(r)
	}
	return nil, &url.Error{Op: "dial", URL: req.URL.String(), Err: os.ErrNotExist}
}

// With no discovery service, `polis discover` reads each followed site's own
// index: a static host answers, an unreachable site is reported and skipped,
// and a second run lists nothing new (the posts are held, not re-announced).
func TestDiscoverReadsFollowedSitesWithNoDiscoveryService(t *testing.T) {
	if os.Getenv("POLIS_TEST_DISCOVER_HELPER") == "1" {
		dataDir = os.Getenv("POLIS_TEST_DIR")
		baseURL = os.Getenv("POLIS_BASE_URL")
		discoveryURL = os.Getenv("POLIS_TEST_DS")
		jsonOutput = true
		routes := hostRouter{}
		for _, kv := range strings.Split(os.Getenv("POLIS_TEST_DISCOVER_SITES"), ",") {
			if host, to, ok := strings.Cut(kv, "="); ok {
				u, _ := url.Parse(to)
				routes[host] = u
			}
		}
		discoverHTTPClient = func() *http.Client { return &http.Client{Transport: routes} }
		handleDiscover(nil)
		os.Exit(0)
	}

	static := t.TempDir()
	idx := filepath.Join(static, "content", "pub.polis.core", "index.jsonl")
	if err := os.MkdirAll(filepath.Dir(idx), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idx, []byte(`{"type":"post","path":"content/pub.polis.core/post/20261217/hello.md","title":"Hello from a static host","published":"2026-12-17T10:00:00Z","current_version":"sha256:aa"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(http.FileServer(http.Dir(static)))
	defer host.Close()
	brokenDS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", 503) }))
	defer brokenDS.Close()

	dir := t.TempDir()
	st := storage.At(dir)
	if _, err := site.Init(st, site.InitOptions{BaseURL: "https://alice.example", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	ff, err := following.LoadSite(st)
	if err != nil {
		t.Fatal(err)
	}
	ff.Add("https://bob.example")
	ff.Add("https://gone.example")
	key, err := os.ReadFile(filepath.Join(dir, ".polis", "keys", "id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	if err := following.SaveSigned(st, ff, key); err != nil {
		t.Fatal(err)
	}

	run := func(ds string) map[string]interface{} {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestDiscoverReadsFollowedSitesWithNoDiscoveryService$")
		cmd.Env = append(os.Environ(),
			"POLIS_TEST_DISCOVER_HELPER=1", "POLIS_TEST_DIR="+dir, "POLIS_BASE_URL=https://alice.example",
			"POLIS_TEST_DS="+ds, "POLIS_TEST_DISCOVER_SITES=bob.example="+host.URL,
		)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("polis discover: %v\n%s", err, out)
		}
		var got struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatalf("discover output: %v\n%s", err, out)
		}
		return got.Data
	}

	data := run("")
	items, _ := data["items"].([]interface{})
	if data["source"] != "sites" || len(items) != 1 || data["sites_failed"] != float64(1) {
		t.Fatalf("first run = %+v", data)
	}
	item := items[0].(map[string]interface{})
	if item["title"] != "Hello from a static host" || item["url"] != "https://bob.example/content/pub.polis.core/post/20261217/hello.md" {
		t.Fatalf("item = %+v", item)
	}

	// Again at once: bob was read within the interval, and gone is backing off.
	data = run("")
	if data["total_new_items"] != float64(0) || data["sites_waiting"] != float64(2) {
		t.Fatalf("second run = %+v", data)
	}

	// A discovery service that does not answer: discover reads the sites
	// itself instead of failing.
	if err := os.RemoveAll(filepath.Join(dir, ".polis", "ds")); err != nil {
		t.Fatal(err)
	}
	data = run(brokenDS.URL)
	items, _ = data["items"].([]interface{})
	if data["source"] != "sites" || len(items) != 1 {
		t.Fatalf("with the discovery service down = %+v", data)
	}
}
