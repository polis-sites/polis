// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// filesRenderer draws dir as the command line on a person's own computer does.
func filesRenderer(t *testing.T, dir string) *PageRenderer {
	t.Helper()
	r, err := NewPageRenderer(PageConfig{
		Site: storage.At(dir), BaseURL: "https://example.com",
		PostsSourceDir: "content/pub.polis.core/post", PostsMountDir: "posts",
		CommentsSourceDir: "content/pub.polis.core/comment", CommentsMountDir: "comments", Offline: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func writeFollows(t *testing.T, dir string, domains ...string) {
	t.Helper()
	var entries []string
	for _, d := range domains {
		entries = append(entries, `{"url":"https://`+d+`","added_at":"2026-03-01T00:00:00Z"}`)
	}
	p := filepath.Join(dir, "content", "pub.polis.core", "follow", "following.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"version":"test","following":[`+strings.Join(entries, ",")+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// filesSite is a site with more posts than a server's home page carries, a
// comment and two follows, drawn for plain files.
func filesSite(t *testing.T) string {
	t.Helper()
	dir, _ := incrementalSite(t, 12)
	writeV5Comment(t, dir, "20260326", "a-reply", "https://other.example/posts/20260301/theirs.html", "What I said there.")
	writeFollows(t, dir, "alice.example", "bob.example")
	if _, err := filesRenderer(t, dir).RenderAll(true); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fileHost serves dir as GitHub Pages does: a file at its path, a directory's
// index.html, an address with .html left off, and 404.html, with a 404, for the
// rest. Nothing in it is polis.
func fileHost(t *testing.T, dir string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.Trim(r.URL.Path, "/")
		if !strings.HasPrefix(p, ".polis") {
			for _, c := range []string{p, p + "/index.html", p + ".html"} {
				if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c))); err == nil {
					_, _ = w.Write(b)
					return
				}
			}
		}
		b, _ := os.ReadFile(filepath.Join(dir, "404.html"))
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(b)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func fetchPage(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url) //nolint:gosec // the test's own server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

var (
	anchorTag = regexp.MustCompile(`<a [^>]*>`)
	hrefAttr  = regexp.MustCompile(` href="([^"]*)"`)
)

// ⭐ The bug this pins: on a file host the menu's comments and following
// answered 404. Every same-site link a reader can see, on every page, leads to
// a page. (own-only links are hidden from everyone but a signed-in owner.)
func TestEveryLinkOnASiteDrawnForFilesOpensAPage(t *testing.T) {
	dir := filesSite(t)
	ts := fileHost(t, dir)
	pages, links := 0, 0
	seen := map[string]int{}
	for key, body := range published(t, dir) {
		if !strings.HasSuffix(key, ".html") {
			continue
		}
		pages++
		if strings.Contains(body, `href="/pql/`) || strings.Contains(body, `class="find`) || strings.Contains(body, `data-way="home"`) {
			t.Errorf("%s offers something only a server answers", key)
		}
		for _, a := range anchorTag.FindAllString(body, -1) {
			m := hrefAttr.FindStringSubmatch(a)
			if m == nil || strings.Contains(a, "own-only") || !strings.HasPrefix(m[1], "/") {
				continue
			}
			links++
			path, _, _ := strings.Cut(m[1], "#")
			if _, ok := seen[path]; !ok {
				seen[path], _ = fetchPage(t, ts.URL+path)
			}
			if seen[path] != http.StatusOK {
				t.Errorf("%s links %s, which answers %d", key, m[1], seen[path])
			}
		}
	}
	if pages < 15 || links < 50 || seen["/comments"] != 200 || seen["/following"] != 200 {
		t.Fatalf("checked %d pages and %d links (%v): too few to mean anything", pages, links, seen)
	}
}

func TestASiteDrawnForFilesShowsEverythingItHas(t *testing.T) {
	dir := filesSite(t)
	ts := fileHost(t, dir)
	_, home := fetchPage(t, ts.URL+"/")
	if n := strings.Count(home, `<article class="item post`); n != 12 {
		t.Errorf("the home page carries %d posts of 12, and nothing can load the rest", n)
	}
	if _, c := fetchPage(t, ts.URL+"/comments"); !strings.Contains(c, "What I said there.") {
		t.Error("/comments lacks the site's comment")
	}
	_, f := fetchPage(t, ts.URL+"/following")
	for _, d := range []string{"https://alice.example", "https://bob.example", "2 sites"} {
		if !strings.Contains(f, d) {
			t.Errorf("/following lacks %s", d)
		}
	}
	code, nf := fetchPage(t, ts.URL+"/pql/all+comments+by+date")
	if code != http.StatusNotFound || !strings.Contains(nf, "plain files") {
		t.Errorf("a query answered %d without saying the site is plain files", code)
	}
}

func TestAnEmptySiteDrawnForFilesSaysSo(t *testing.T) {
	dir := t.TempDir()
	setupStreamTestSite(t, dir)
	if err := bundle.SetActiveShapeName(storage.At(dir), "v5"); err != nil {
		t.Fatal(err)
	}
	if _, err := filesRenderer(t, dir).RenderAll(true); err != nil {
		t.Fatal(err)
	}
	pages := published(t, dir)
	if !strings.Contains(pages["comments/index.html"], "Nothing here yet.") || !strings.Contains(pages["following/index.html"], "Not following anyone yet.") {
		t.Error("an empty comments or following page does not say it is empty")
	}
}

// The owner's choice wins over the guess either way, and a render after a
// change of choice leaves nothing behind from before.
func TestTheOwnersHostingChoiceBeatsTheGuess(t *testing.T) {
	dir := filesSite(t)
	s := storage.At(dir)
	extra := []string{"comments/index.html", "following/index.html", "404.html", CapabilitiesKey}
	for _, key := range extra {
		if ok, _ := s.Store().Exists(t.Context(), key); !ok {
			t.Fatalf("drawn for plain files without %s", key)
		}
	}

	if err := bundle.SetThirdParty(s, "hosting", "server"); err != nil {
		t.Fatal(err)
	}
	if _, err := filesRenderer(t, dir).RenderAll(false); err != nil {
		t.Fatal(err)
	}
	for _, key := range extra {
		if ok, _ := s.Store().Exists(t.Context(), key); ok {
			t.Errorf("%s was left behind on a site drawn for a server", key)
		}
	}
	if SiteDrawnForFiles(s) {
		t.Error("the owner said server, and the site was drawn for plain files")
	}

	if err := bundle.SetThirdParty(s, "hosting", "static"); err != nil {
		t.Fatal(err)
	}
	if _, err := newIncrementalRenderer(t, dir).RenderAll(false); err != nil { // guesses server
		t.Fatal(err)
	}
	if !SiteDrawnForFiles(s) {
		t.Error("the owner said plain files, and the site was drawn for a server")
	}
}

// An operator serving the site knows where it is, whatever the site's files say.
func TestAnOperatorIsNotOverruledByTheSitesSetting(t *testing.T) {
	dir := t.TempDir()
	setupStreamTestSite(t, dir)
	if err := bundle.SetThirdParty(storage.At(dir), "hosting", "static"); err != nil {
		t.Fatal(err)
	}
	if bundle.ResolveHosting(storage.At(dir), false, true).Static {
		t.Error("a site an operator serves was drawn for plain files")
	}
}

func TestAnOwnersOwn404PageIsKept(t *testing.T) {
	dir, _ := incrementalSite(t, 1)
	own := filepath.Join(dir, "404.html")
	if err := os.WriteFile(own, []byte("<h1>mine</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range []*PageRenderer{filesRenderer(t, dir), newIncrementalRenderer(t, dir)} {
		if _, err := r.RenderAll(true); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(own); string(b) != "<h1>mine</h1>" {
			t.Fatalf("the owner's 404.html became %.60q", b)
		}
	}
}

// ⭐ One answer draws the pages and writes the descriptor.
func TestTheDescriptorSaysWhatDrewThePages(t *testing.T) {
	dir := filesSite(t)
	read := func() (s capability.Set) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "api", "capabilities"))
		if err != nil || json.Unmarshal(b, &s) != nil {
			t.Fatalf("no descriptor: %v", err)
		}
		return s
	}
	got := read()
	if got.AnswersPql || got.HasPublicApi || got.ActorsRunOnSchedule || got.Assumed == nil || got.Assumed.Basis != capability.BasisGuess {
		t.Errorf("a guessed plain-files site describes itself as %+v", got)
	}
	if err := bundle.SetThirdParty(storage.At(dir), "hosting", "static"); err != nil {
		t.Fatal(err)
	}
	if _, err := filesRenderer(t, dir).RenderAll(false); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Assumed == nil || got.Assumed.Basis != capability.BasisChoice {
		t.Errorf("a chosen plain-files site describes itself as %+v", got)
	}
}

// ⛔ The descriptor is a cross-check: editing it changes nothing about how the
// site is drawn.
func TestTheDescriptorDecidesNothing(t *testing.T) {
	dir := filesSite(t)
	before := published(t, dir)
	b, _ := json.Marshal(capability.Set{V: capability.Version, HasPublicApi: true, AnswersPql: true})
	if err := os.WriteFile(filepath.Join(dir, "api", "capabilities"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := filesRenderer(t, dir).RenderAll(false); err != nil {
		t.Fatal(err)
	}
	for key, body := range published(t, dir) {
		if strings.HasSuffix(key, ".html") && body != before[key] {
			t.Errorf("%s changed because the descriptor did", key)
		}
	}
}

// A render for a server removes the pages a plain-files render wrote, also when
// index.html is gone and cannot say how the site was drawn.
func TestAServerRenderRemovesThePlainFilesPagesWithoutAHomePage(t *testing.T) {
	dir := filesSite(t)
	if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := newIncrementalRenderer(t, dir).RenderAll(true); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{v5CommentsPage, v5FollowingPage, v5NotFoundPage, CapabilitiesKey} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(key))); !os.IsNotExist(err) {
			t.Errorf("%s was left behind (err=%v)", key, err)
		}
	}
}
