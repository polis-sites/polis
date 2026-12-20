// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

const termsTestBase = "https://example.com"

// termsPost is a post published while the site's terms were open: they are
// frozen in its frontmatter.
const termsPost = "---\ntitle: Early\npublished: 2026-03-15T12:00:00Z\nlicense:\n" +
	"  v: " + license.SchemaVersion + "\n  profile: " + license.ProfileOpen + "\n" +
	"  train-ai: y\n  search: y\n  ai-input: y\n" +
	"  terms: https://example.com/license\n  asserted: 2026-03-15T12:00:00Z\n" +
	"signature: not-checked-here\n---\nWords.\n"

// termsSite is a v5 site with one post, and the host half of SetTerms with a
// real renderer and recorded events and warnings.
func termsSite(t *testing.T) (dir string, c TermsSite, events *[]emitted, warnings *[]string) {
	t.Helper()
	dir = t.TempDir()
	s := storage.At(dir)
	priv, _, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		".well-known/polis":                             `{"base_url":"https://example.com","site_title":"Alice","created":"2026-01-02T00:00:00Z"}`,
		"content/pub.polis.core/post/20260315/early.md": termsPost,
	} {
		p := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := metadata.AppendToPublicIndex(s, &metadata.IndexEntry{Type: "post", Title: "Early",
		Path: "content/pub.polis.core/post/20260315/early.md", Published: "2026-03-15T12:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := bundle.EnsureReferencePayload(s, "pub.polis.core"); err != nil {
		t.Fatal(err)
	}
	if err := bundle.SetActiveShapeName(s, "v5"); err != nil {
		t.Fatal(err)
	}
	if err := bundle.SetActiveThemeName(s, "daryl"); err != nil {
		t.Fatal(err)
	}
	events, warnings = &[]emitted{}, &[]string{}
	return dir, TermsSite{
		Site: s, BaseURL: termsTestBase, PrivateKey: priv,
		NewRenderer: func() (SiteRenderer, error) {
			return render.NewPageRenderer(render.PageConfig{Site: s, BaseURL: termsTestBase, Offline: true,
				PostsSourceDir: "content/pub.polis.core/post", PostsMountDir: "posts",
				CommentsSourceDir: "content/pub.polis.core/comment", CommentsMountDir: "comments"})
		},
		Emit: func(a string, f map[string]any) { *events = append(*events, emitted{a, f}) },
		Warn: func(f string, a ...any) { *warnings = append(*warnings, f) },
	}, events, warnings
}

// ⭐ After the owner states, changes or withdraws their terms, every v5 page
// that states the site's terms states the new ones, with no other render: the
// feed, the home page, about, robots.txt. The post keeps the terms it was
// published under, byte for byte.
func TestAChangeOfTermsReachesEverySurfaceThatStatesThem(t *testing.T) {
	dir, c, events, warnings := termsSite(t)
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	// What each surface says when the site states terms: by profile, what the
	// page must carry.
	const post = "posts/20260315/early.html"
	for _, step := range []struct{ choice, usage string }{
		{"reserved", "train-ai=n, search=y"},
		{"open", "train-ai=y, search=y"},
		{"none", ""},
		{"reserved", "train-ai=n, search=y"},
	} {
		set, err := SetTerms(context.Background(), c, step.choice)
		if err != nil {
			t.Fatalf("%s: %v", step.choice, err)
		}
		if !set.Rendered || len(*warnings) != 0 {
			t.Fatalf("%s: rendered %v, warnings %q", step.choice, set.Rendered, *warnings)
		}
		if (set.Terms != nil) != (step.usage != "") {
			t.Errorf("%s: terms = %+v", step.choice, set.Terms)
		}
		// The feed's own rights come before its first entry; an entry's are the post's.
		feed, _, _ := strings.Cut(read("feed.xml"), "<entry>")
		if !strings.Contains(feed, "<feed") {
			t.Fatalf("%s: no feed was written", step.choice)
		}
		for _, page := range []string{"index.html", "about.html"} {
			body := read(page)
			head, _, _ := strings.Cut(body, "</head>")
			if step.usage == "" {
				if strings.Contains(head, `rel="license"`) || strings.Contains(head, "content-usage") {
					t.Errorf("%s: %s still states terms:\n%s", step.choice, page, head)
				}
				continue
			}
			if !strings.Contains(head, `<meta name="content-usage" content="`+step.usage+`">`) || !strings.Contains(head, `rel="license"`) {
				t.Errorf("%s: %s does not state the site's terms:\n%s", step.choice, page, head)
			}
		}
		about := read("about.html")
		if step.usage == "" {
			if strings.Contains(feed, "<rights") || strings.Contains(feed, `rel="license"`) {
				t.Errorf("%s: the feed still states terms:\n%s", step.choice, feed)
			}
			if strings.Contains(about, ">TERMS<") {
				t.Errorf("%s: about still states terms", step.choice)
			}
			if read("robots.txt") != "" {
				t.Errorf("%s: robots.txt is still there", step.choice)
			}
		} else {
			want := render.TermsSummary(set.Terms)
			if !strings.Contains(feed, want) || !strings.Contains(feed, `rel="license"`) {
				t.Errorf("%s: the feed does not state %q:\n%s", step.choice, want, feed)
			}
			if !strings.Contains(about, want) {
				t.Errorf("%s: about does not state %q", step.choice, want)
			}
			if !strings.Contains(read("robots.txt"), step.usage) {
				t.Errorf("%s: robots.txt = %s", step.choice, read("robots.txt"))
			}
		}
		// ⛔ Not retroactive.
		if read("content/pub.polis.core/post/20260315/early.md") != termsPost {
			t.Fatalf("%s: the published post's source changed", step.choice)
		}
		if head, _, _ := strings.Cut(read(post), "</head>"); !strings.Contains(head, "train-ai=y, search=y") {
			t.Errorf("%s: the post's page does not state the terms it was published under", step.choice)
		}
	}
	if n := len(named(*events, "pub.polis.license.stated")); n != 3 {
		t.Errorf("%d stated events, want 3", n)
	}
	if n := len(named(*events, "pub.polis.license.withdrawn")); n != 1 {
		t.Errorf("%d withdrawn events, want 1", n)
	}
	if n := len(named(*events, "pub.polis.site.render")); n != 4 {
		t.Errorf("%d render events, want 4", n)
	}
}

// An empty or unknown profile is refused before anything changes: only a
// withdrawal that says "none" withdraws.
func TestTermsNobodyNamedAreRefusedAndKeepWhatWasStated(t *testing.T) {
	dir, c, _, _ := termsSite(t)
	if _, err := SetTerms(context.Background(), c, "reserved"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", "  ", "whatever"} {
		if _, err := SetTerms(context.Background(), c, p); !errors.Is(err, ErrTermsRefused) {
			t.Errorf("%q: %v, want a refusal", p, err)
		}
	}
	if terms, err := site.SiteTerms(storage.At(dir)); err != nil || terms == nil {
		t.Errorf("a refused change withdrew the terms: %v, %v", terms, err)
	}
}

// failingRender cannot render the site, but can write the licence's own files.
type failingRender struct {
	fakeRenderer
	surfaces int
}

func (f *failingRender) RenderAll(bool) (*render.RenderStats, error) {
	return nil, errors.New("a page failed")
}
func (f *failingRender) RenderLicenseSurfaces() error { f.surfaces++; return nil }

// A render that fails never undoes the change, is reported, and still writes
// the licence's own files.
func TestAFailedRenderKeepsTheTermsAndWritesTheLicencesFiles(t *testing.T) {
	_, c, _, warnings := termsSite(t)
	fr := &failingRender{}
	c.NewRenderer = func() (SiteRenderer, error) { return fr, nil }
	set, err := SetTerms(context.Background(), c, "open")
	if err != nil || set.Terms == nil || set.Rendered {
		t.Fatalf("set = %+v, %v; want the terms stated and not rendered", set, err)
	}
	if fr.surfaces != 1 || len(*warnings) != 1 {
		t.Errorf("licence files written %d times, %d warnings; want 1 and 1", fr.surfaces, len(*warnings))
	}
}
