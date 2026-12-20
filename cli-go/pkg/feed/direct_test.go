// SPDX-License-Identifier: AGPL-3.0-only

package feed

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// fakeWeb routes every request to the fake site named by its host, so tests
// read "https://alice.example/..." without touching the network.
type fakeWeb struct {
	mu    sync.Mutex
	sites map[string]http.Handler
	asks  map[string]int
}

func newFakeWeb() *fakeWeb {
	return &fakeWeb{sites: map[string]http.Handler{}, asks: map[string]int{}}
}

func (w *fakeWeb) RoundTrip(req *http.Request) (*http.Response, error) {
	w.mu.Lock()
	h, ok := w.sites[req.URL.Hostname()]
	w.asks[req.URL.Hostname()]++
	w.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("dial %s: connection refused", req.URL.Hostname())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func (w *fakeWeb) set(host string, h http.Handler) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sites[host] = h
}

func (w *fakeWeb) drop(host string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.sites, host)
}

func (w *fakeWeb) asked(host string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.asks[host]
}

// staticSite is a static host: a directory of files behind http.FileServer
// (which honours Range and If-Modified-Since, as most static hosts do).
func staticSite(t *testing.T, lines ...string) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	writeIndex(t, dir, lines...)
	return http.FileServer(http.Dir(dir)), dir
}

func writeIndex(t *testing.T, dir string, lines ...string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(IndexPath))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func postLine(path, title, published string) string {
	return fmt.Sprintf(`{"type":"post","path":%q,"title":%q,"published":%q,"current_version":"sha256:aa"}`, path, title, published)
}

type directRig struct {
	web *fakeWeb
	r   *DirectReader
	cm  *CacheManager
	now time.Time
}

func newDirectRig(t *testing.T) *directRig {
	t.Helper()
	site := storage.At(t.TempDir())
	g := &directRig{web: newFakeWeb(), now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	g.r = &DirectReader{Site: site, StateKey: DirectStateKey("default"), Client: &http.Client{Transport: g.web}, Now: func() time.Time { return g.now }}
	g.cm = NewCacheManager(site, "default")
	return g
}

func (g *directRig) fill(t *testing.T, follows ...string) ([]FeedItem, DirectResult) {
	t.Helper()
	fresh, res, err := DirectFill(context.Background(), g.r, g.cm, DirectSitesFrom(follows))
	if err != nil {
		t.Fatal(err)
	}
	return fresh, res
}

func (g *directRig) held(t *testing.T) []CachedFeedItem {
	t.Helper()
	items, err := g.cm.List()
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestAStaticHostsPostsFillTheFeedWithNoDiscoveryService(t *testing.T) {
	g := newDirectRig(t)
	h, _ := staticSite(t,
		postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"),
		`{"type":"comment","path":"content/pub.polis.core/comment/20261202/c.md","title":"Re","published":"2026-12-02T00:00:00Z","current_version":"sha256:bb","in_reply_to":{"url":"https://b.example/p.md"}}`,
		postLine("content/pub.polis.core/post/20261203/two.md", "Two", "2026-12-03T10:00:00Z"),
	)
	g.web.set("alice.example", h)

	fresh, res := g.fill(t, "https://alice.example")
	if res.Read != 1 || len(fresh) != 2 {
		t.Fatalf("read %d, fresh %d (%+v)", res.Read, len(fresh), fresh)
	}
	items := g.held(t)
	if len(items) != 2 || items[0].Title != "Two" || items[0].URL != "https://alice.example/content/pub.polis.core/post/20261203/two.md" || items[0].AuthorDomain != "alice.example" {
		t.Fatalf("held = %+v", items)
	}
}

func TestASiteAtAPathIsReadUnderThatPath(t *testing.T) {
	g := newDirectRig(t)
	_, dir := staticSite(t)
	writeIndex(t, filepath.Join(dir, "blog"), postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
	g.web.set("user.example", http.FileServer(http.Dir(dir)))
	fresh, _ := g.fill(t, "https://user.example/blog/")
	if len(fresh) != 1 || fresh[0].URL != "https://user.example/blog/content/pub.polis.core/post/20261201/one.md" {
		t.Fatalf("fresh = %+v", fresh)
	}
}

func TestASiteIsReadAtMostOncePerInterval(t *testing.T) {
	g := newDirectRig(t)
	h, _ := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
	g.web.set("alice.example", h)
	g.fill(t, "https://alice.example")
	g.now = g.now.Add(DirectMinInterval - time.Second)
	_, res := g.fill(t, "https://alice.example")
	if res.Waiting != 1 || g.web.asked("alice.example") != 1 {
		t.Fatalf("waiting %d, asked %d", res.Waiting, g.web.asked("alice.example"))
	}
	g.now = g.now.Add(2 * time.Second)
	g.fill(t, "https://alice.example")
	if g.web.asked("alice.example") != 2 {
		t.Fatalf("asked %d after the interval", g.web.asked("alice.example"))
	}
}

func TestAPassReadsAtMostTheCapOfSites(t *testing.T) {
	g := newDirectRig(t)
	var follows []string
	for i := 0; i < DirectFetchCap+5; i++ {
		host := fmt.Sprintf("s%d.example", i)
		h, _ := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
		g.web.set(host, h)
		follows = append(follows, "https://"+host)
	}
	_, res := g.fill(t, follows...)
	if res.Read != DirectFetchCap || res.Waiting != 5 {
		t.Fatalf("read %d waiting %d", res.Read, res.Waiting)
	}
	// The next pass reads the ones left over first.
	_, res = g.fill(t, follows...)
	if res.Read != 5 {
		t.Fatalf("second pass read %d", res.Read)
	}
}

func TestASiteThatDoesNotAnswerKeepsThePostsAlreadyHeld(t *testing.T) {
	g := newDirectRig(t)
	h, _ := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
	g.web.set("alice.example", h)
	g.fill(t, "https://alice.example")

	g.web.drop("alice.example") // unreachable
	g.now = g.now.Add(DirectMinInterval)
	_, res := g.fill(t, "https://alice.example")
	if res.Failed != 1 || len(g.held(t)) != 1 {
		t.Fatalf("failed %d, held %d", res.Failed, len(g.held(t)))
	}
	// An error answer, and an index that no longer lists the post, keep it too.
	g.web.set("alice.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", 503) }))
	g.now = g.now.Add(time.Hour)
	g.fill(t, "https://alice.example")
	h2, _ := staticSite(t)
	g.web.set("alice.example", h2)
	g.now = g.now.Add(7 * time.Hour)
	_, res = g.fill(t, "https://alice.example")
	if res.Read != 1 || len(g.held(t)) != 1 {
		t.Fatalf("read %d, held %d", res.Read, len(g.held(t)))
	}
}

func TestAFailedSiteIsRetriedWithBackoff(t *testing.T) {
	g := newDirectRig(t)
	g.fill(t, "https://gone.example")
	g.now = g.now.Add(DirectMinInterval)
	g.fill(t, "https://gone.example") // second failure: 15 minutes
	g.now = g.now.Add(10 * time.Minute)
	_, res := g.fill(t, "https://gone.example")
	if res.Waiting != 1 || g.web.asked("gone.example") != 2 {
		t.Fatalf("waiting %d, asked %d", res.Waiting, g.web.asked("gone.example"))
	}
}

func TestAPostSeenDirectlyAndThroughTheDiscoveryServiceIsOneItem(t *testing.T) {
	const postURL = "https://alice.example/content/pub.polis.core/post/20261201/one.md"
	dsItems := (&FeedHandler{MyDomain: "me.example"}).Process([]discovery.StreamEvent{{
		Type: "pub.polis.post.published", Actor: "alice.example", Timestamp: "2026-12-01T10:00:05Z",
		Payload: map[string]interface{}{"url": postURL, "title": "One", "published_at": "2026-12-01T10:00:05Z", "version": "sha256:aa"},
	}})
	for _, dsFirst := range []bool{true, false} {
		g := newDirectRig(t)
		h, _ := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
		g.web.set("alice.example", h)
		if dsFirst {
			if _, err := g.cm.MergeItems(dsItems); err != nil {
				t.Fatal(err)
			}
		}
		fresh, _ := g.fill(t, "https://alice.example")
		if !dsFirst {
			if _, err := g.cm.MergeItems(dsItems); err != nil {
				t.Fatal(err)
			}
		}
		if n := len(g.held(t)); n != 1 {
			t.Fatalf("dsFirst=%v: %d items held, want 1", dsFirst, n)
		}
		if dsFirst && len(fresh) != 0 {
			t.Fatalf("a post the discovery service already brought is reported new: %+v", fresh)
		}
	}
}

func TestAMovedPostMovesItsItem(t *testing.T) {
	g := newDirectRig(t)
	_, dir := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
	g.web.set("alice.example", http.FileServer(http.Dir(dir)))
	g.fill(t, "https://alice.example")
	writeIndex(t, dir, `{"type":"post","path":"content/pub.polis.core/post/20261201/won.md","title":"Won","published":"2026-12-01T10:00:00Z","current_version":"sha256:ab","previous":["content/pub.polis.core/post/20261201/one.md"]}`)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(IndexPath)), later, later); err != nil {
		t.Fatal(err)
	}
	g.now = g.now.Add(DirectMinInterval)
	g.fill(t, "https://alice.example")
	items := g.held(t)
	if len(items) != 1 || !strings.HasSuffix(items[0].URL, "/won.md") {
		t.Fatalf("held = %+v", items)
	}
}

func TestOnlyTheTailOfALargeIndexIsKept(t *testing.T) {
	g := newDirectRig(t)
	var b strings.Builder
	pad := strings.Repeat("x", 900)
	n := 0
	for b.Len() < DirectMaxIndex*2 {
		fmt.Fprintf(&b, `{"type":"post","path":"content/pub.polis.core/post/2026/p%d.md","title":"%s","published":"2026-01-01T00:00:00Z","current_version":"sha256:aa"}`+"\n", n, pad)
		n++
	}
	fmt.Fprintf(&b, "%s\n", postLine("content/pub.polis.core/post/20261218/newest.md", "Newest", "2026-12-18T00:00:00Z"))
	body := b.String()
	// A host that ignores Range answers the whole file.
	g.web.set("big.example", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	fresh, res := g.fill(t, "https://big.example")
	if res.Read != 1 || len(fresh) != DirectPostsPerSite || fresh[0].Title != "Newest" {
		t.Fatalf("read %d, fresh %d, first %+v", res.Read, len(fresh), fresh[0])
	}

	// One that honours it sends only the tail.
	g2 := newDirectRig(t)
	_, dir := staticSite(t)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(IndexPath)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	g2.web.set("big.example", http.FileServer(http.Dir(dir)))
	fresh, _ = g2.fill(t, "https://big.example")
	if len(fresh) == 0 || fresh[0].Title != "Newest" {
		t.Fatalf("range read: %d fresh", len(fresh))
	}
}

func TestAnUnchangedIndexIsNotResent(t *testing.T) {
	g := newDirectRig(t)
	var conditional int
	h, _ := staticSite(t, postLine("content/pub.polis.core/post/20261201/one.md", "One", "2026-12-01T10:00:00Z"))
	g.web.set("alice.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Modified-Since") != "" {
			conditional++
		}
		h.ServeHTTP(w, r)
	}))
	g.fill(t, "https://alice.example")
	g.now = g.now.Add(DirectMinInterval)
	_, res := g.fill(t, "https://alice.example")
	if res.Read != 1 || conditional != 1 || len(g.held(t)) != 1 {
		t.Fatalf("read %d, conditional %d, held %d", res.Read, conditional, len(g.held(t)))
	}
}

func TestAnIndexEntryOffTheSiteIsIgnored(t *testing.T) {
	g := newDirectRig(t)
	h, _ := staticSite(t,
		postLine("../escape.md", "Bad", "2026-12-01T10:00:00Z"),
		postLine("https://elsewhere.example/x.md", "Bad", "2026-12-01T10:00:00Z"),
		postLine("/abs.md", "Bad", "2026-12-01T10:00:00Z"),
	)
	g.web.set("alice.example", h)
	if fresh, _ := g.fill(t, "https://alice.example"); len(fresh) != 0 {
		t.Fatalf("fresh = %+v", fresh)
	}
}

func TestDirectSitesFromSkipsWhatIsNotASite(t *testing.T) {
	got := DirectSitesFrom([]string{"https://A.example/", "https://a.example", "ftp://b.example", "nonsense", "https://u:p@c.example"})
	if len(got) != 1 || got[0].Domain != "a.example" || got[0].BaseURL != "https://a.example" {
		t.Fatalf("got %+v", got)
	}
}
