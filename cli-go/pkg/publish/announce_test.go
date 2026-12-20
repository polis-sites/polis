// SPDX-License-Identifier: AGPL-3.0-only

package publish

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// slowDS is a discovery service whose registrations wait for release, or are
// refused while refuse is set. It keeps what it accepted, in order.
type slowDS struct {
	*httptest.Server
	mu       sync.Mutex
	refuse   bool
	held     map[string]string // address -> version
	hidden   map[string]bool   // addresses unpublished since
	accepted []string          // "<address> <version> <previous_url>"
	hold     chan struct{}     // closed to let registrations through
}

func newSlowDS(t *testing.T) *slowDS {
	t.Helper()
	d := &slowDS{held: map[string]string{}, hidden: map[string]bool{}, hold: make(chan struct{})}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/content/check" {
			d.mu.Lock()
			defer d.mu.Unlock()
			v, ok := d.held[r.URL.Query().Get("url")]
			_ = json.NewEncoder(w).Encode(map[string]any{"exists": ok, "version": v})
			return
		}
		if r.Method == http.MethodGet { // the newest registrations
			d.mu.Lock()
			defer d.mu.Unlock()
			records := []map[string]any{}
			for u, v := range d.held {
				if !d.hidden[u] {
					records = append(records, map[string]any{"url": u, "version": v})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"records": records})
			return
		}
		var req struct {
			URL, Version string
			Metadata     struct {
				Previous string `json:"previous_url"`
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		select {
		case <-d.hold:
		case <-r.Context().Done():
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.refuse {
			http.Error(w, `{"error":"no"}`, http.StatusBadRequest)
			return
		}
		d.held[req.URL] = req.Version
		d.accepted = append(d.accepted, strings.TrimSpace(req.URL+" "+req.Version+" "+req.Metadata.Previous))
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *slowDS) release() { close(d.hold) }

func (d *slowDS) got() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.accepted...)
}

func owedPaths(t *testing.T, site storage.Site, ds string) []string {
	t.Helper()
	posts, err := OwedPosts(site, ds)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range posts {
		out = append(out, p.Path)
	}
	return out
}

const aliceBase = "https://alice.example"

// The writer is answered once the wait is over, with the post saved and listed
// as owed; the registration then finishes in the background and clears it.
func TestAPublishIsNotHeldByADiscoveryServiceThatDoesNotAnswer(t *testing.T) {
	ds := newSlowDS(t)
	dir, key := setupDataDir(t, ds.URL)
	site := storage.At(dir)
	var tasks sync.WaitGroup
	var reported []error
	cfg := &Config{DiscoveryURL: ds.URL, BaseURL: aliceBase, Announcer: &Announcer{
		Wait: 100 * time.Millisecond, Background: &tasks,
		Report: func(_ PublishResult, background bool, _ time.Duration, err error) {
			if !background {
				t.Error("reported as finished while the writer waited")
			}
			reported = append(reported, err)
		}}}
	start := time.Now()
	res, err := PublishPost(site, "# Hello\n\nthere\n", "", key, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("publishing took %s", took)
	}
	if res.Discovery != DiscoveryPending {
		t.Errorf("discovery = %q, want pending", res.Discovery)
	}
	if _, ok := currentPost(site, res.Path); !ok {
		t.Error("the post is not saved")
	}
	if got := owedPaths(t, site, ds.URL); !reflect.DeepEqual(got, []string{res.Path}) {
		t.Errorf("owed = %v, want the post, in case the process stops here", got)
	}
	// The caller's key may be zeroed once it has its answer.
	for i := range key {
		key[i] = 0
	}
	ds.release()
	tasks.Wait()
	if got := ds.got(); len(got) != 1 || got[0] != aliceBase+"/"+res.Path+" "+res.Version {
		t.Errorf("registered %v", got)
	}
	if got := owedPaths(t, site, ds.URL); len(got) != 0 {
		t.Errorf("still owed after it was registered: %v", got)
	}
	if len(reported) != 1 || reported[0] != nil {
		t.Errorf("reported %v, want one success", reported)
	}
}

// A second edit made while the first is still being registered: the discovery
// service ends with the newest version, whatever order they were started in.
func TestAnOlderVersionNeverLandsAfterANewerOne(t *testing.T) {
	ds := newSlowDS(t)
	dir, key := setupDataDir(t, ds.URL)
	site := storage.At(dir)
	var tasks sync.WaitGroup
	cfg := &Config{DiscoveryURL: ds.URL, BaseURL: aliceBase, Announcer: &Announcer{Wait: 50 * time.Millisecond, Background: &tasks}}
	first, err := PublishPost(site, "# Hello\n\none\n", "", key, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var last *PublishResult
	for _, text := range []string{"two", "three"} {
		if last, err = RepublishPost(site, first.Path, "# Hello\n\n"+text+"\n", key, cfg); err != nil {
			t.Fatal(err)
		}
	}
	ds.release()
	tasks.Wait()
	got := ds.got()
	addr := aliceBase + "/" + first.Path
	// The second version was replaced before its turn, so it is not sent.
	want := []string{addr + " " + first.Version, addr + " " + last.Version}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("registered %v, want %v", got, want)
	}
	if owed := owedPaths(t, site, ds.URL); len(owed) != 0 {
		t.Errorf("still owed: %v", owed)
	}
}

// With nothing left running afterwards, the writer's wait is the whole of it,
// the retry included, and the post is owed.
func TestWithNoBackgroundARegistrationStopsAtTheWait(t *testing.T) {
	ds := newSlowDS(t)
	dir, key := setupDataDir(t, ds.URL)
	site := storage.At(dir)
	cfg := &Config{DiscoveryURL: ds.URL, BaseURL: aliceBase, Announcer: &Announcer{Wait: 300 * time.Millisecond}}
	start := time.Now()
	res, err := PublishPost(site, "# Hello\n\nthere\n", "", key, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("publishing took %s", took)
	}
	if !strings.HasPrefix(res.Discovery, DiscoveryFailed) {
		t.Errorf("discovery = %q, want a failure", res.Discovery)
	}
	if got := owedPaths(t, site, ds.URL); len(got) != 1 {
		t.Errorf("owed = %v", got)
	}
}

// A registration that fails in the background is reported, stays owed, and is
// made later, once: a move with the address the discovery service last knew.
func TestAFailedRegistrationIsOwedAndMadeLater(t *testing.T) {
	was := registerRetryDelay
	registerRetryDelay = 10 * time.Millisecond
	t.Cleanup(func() { registerRetryDelay = was })
	ds := newSlowDS(t)
	ds.release()
	dir, key := setupDataDir(t, ds.URL)
	site := storage.At(dir)
	var tasks sync.WaitGroup
	var failures atomic.Int32
	cfg := &Config{DiscoveryURL: ds.URL, BaseURL: aliceBase, Announcer: &Announcer{
		Wait: 50 * time.Millisecond, Background: &tasks,
		Report: func(_ PublishResult, _ bool, _ time.Duration, err error) {
			if err != nil {
				failures.Add(1)
			}
		}}}
	first, err := PublishPost(site, "# Hello\n\none\n", "", key, &Config{DiscoveryURL: ds.URL, BaseURL: aliceBase})
	if err != nil || first.Discovery != DiscoveryRegistered {
		t.Fatalf("setup: %v %+v", err, first)
	}

	ds.mu.Lock()
	ds.refuse = true
	ds.mu.Unlock()
	to := "/writing/hello"
	moved, err := RepublishPostAtAs(site, first.Path, "# Hello\n\ntwo\n", &to, key, discovery.AgentMarker{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := RepublishPost(site, moved.Path, "# Hello\n\nthree\n", key, cfg)
	if err != nil {
		t.Fatal(err)
	}
	tasks.Wait()
	if failures.Load() == 0 {
		t.Error("the failure was not reported")
	}
	if _, left, err := RegisterOwedPosts(site, key, cfg, 0); err == nil || left != 1 {
		t.Errorf("still refusing: left %d, %v; want the post still owed and the reason", left, err)
	}

	ds.mu.Lock()
	ds.refuse = false
	ds.mu.Unlock()
	n, left, err := RegisterOwedPosts(site, key, cfg, 0)
	if n != 1 || left != 0 || err != nil {
		t.Fatalf("registered %d, left %d, %v", n, left, err)
	}
	want := aliceBase + "/" + moved.Path + " " + edited.Version + " " + aliceBase + "/" + first.Path
	if got := ds.got(); len(got) != 2 || got[1] != want {
		t.Errorf("registered %v, want the current version, moved from its first address: %s", got, want)
	}

	// Owed, though the discovery service has it (its answer was lost): not
	// announced twice.
	if err := markOwed(site, ds.URL, edited); err != nil {
		t.Fatal(err)
	}
	if n, left, err := RegisterOwedPosts(site, key, cfg, 0); n != 0 || left != 0 || err != nil || len(ds.got()) != 2 {
		t.Errorf("registered %d again, left %d, %v", n, left, err)
	}

	// It has the version, but as an unpublished one: the post is published
	// again, and the discovery service must be told.
	ds.mu.Lock()
	ds.hidden[aliceBase+"/"+edited.Path] = true
	ds.mu.Unlock()
	if err := markOwed(site, ds.URL, edited); err != nil {
		t.Fatal(err)
	}
	if n, left, err := RegisterOwedPosts(site, key, cfg, 0); n != 1 || left != 0 || err != nil || len(ds.got()) != 3 {
		t.Errorf("a post published again was not announced: %d, left %d, %v", n, left, err)
	}
}
