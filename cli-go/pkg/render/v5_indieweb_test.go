// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/cache"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// An IndieWeb reader (a feed reader, a Webmention receiver, a social reader)
// reads a page's microformats2: it finds the page's h-entry and its author's
// h-card. These tests read rendered v5 pages the way such a reader does, with
// the microformats2 parsing rules (roots, the four property prefixes, the
// value each element gives, implied names and addresses), so what they check
// is what a reader would find.

// mf2Item is one microformat: its types and its properties.
type mf2Item struct {
	types []string
	props map[string][]mf2Value
}

// mf2Value is a property's value: a string, an embedded item, or e-* HTML.
type mf2Value struct {
	text string
	html string
	item *mf2Item
}

func (it *mf2Item) is(t string) bool {
	for _, x := range it.types {
		if x == t {
			return true
		}
	}
	return false
}

func (it *mf2Item) texts(name string) []string {
	var out []string
	for _, v := range it.props[name] {
		out = append(out, v.text)
	}
	return out
}

// mf2Parse is a page's top-level microformats, its addresses resolved
// against base.
func mf2Parse(t *testing.T, page, base string) []*mf2Item {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := url.Parse(base)
	p := mf2Parser{base: b}
	var out []*mf2Item
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if roots, _ := mf2Classes(n); len(roots) > 0 {
				out = append(out, p.item(n, roots))
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

type mf2Parser struct{ base *url.URL }

func attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

// mf2Classes splits an element's classes into roots (h-*) and properties.
func mf2Classes(n *html.Node) (roots, props []string) {
	c, _ := attr(n, "class")
	for _, w := range strings.Fields(c) {
		switch {
		case strings.HasPrefix(w, "h-") && len(w) > 2:
			roots = append(roots, w)
		case strings.HasPrefix(w, "p-"), strings.HasPrefix(w, "u-"), strings.HasPrefix(w, "dt-"), strings.HasPrefix(w, "e-"):
			props = append(props, w)
		}
	}
	return roots, props
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func (p mf2Parser) resolve(u string) string {
	r, err := p.base.Parse(u)
	if err != nil {
		return u
	}
	return r.String()
}

// item parses root n and its properties, stopping at nested roots.
func (p mf2Parser) item(n *html.Node, types []string) *mf2Item {
	it := &mf2Item{types: types, props: map[string][]mf2Value{}}
	add := func(name string, v mf2Value) { it.props[name] = append(it.props[name], v) }
	explicitName, explicitURL, nested := false, false, false
	var walk func(*html.Node)
	walk = func(c *html.Node) {
		for ; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			roots, props := mf2Classes(c)
			if len(roots) > 0 {
				nested = true
				child := p.item(c, roots)
				for _, pr := range props {
					name := pr[strings.Index(pr, "-")+1:]
					v := mf2Value{item: child}
					if ns := child.texts("name"); len(ns) > 0 {
						v.text = ns[0]
					}
					add(name, v)
				}
				continue // a nested root's properties are its own
			}
			for _, pr := range props {
				prefix, name := pr[:strings.Index(pr, "-")], pr[strings.Index(pr, "-")+1:]
				switch prefix {
				case "p":
					v := textOf(c)
					if c.Data == "data" || c.Data == "input" {
						v, _ = attr(c, "value")
					} else if c.Data == "abbr" {
						if a, ok := attr(c, "title"); ok {
							v = a
						}
					} else if c.Data == "img" || c.Data == "area" {
						v, _ = attr(c, "alt")
					}
					add(name, mf2Value{text: v})
					explicitName = true
				case "u":
					v, ok := "", false
					switch c.Data {
					case "a", "area", "link":
						v, ok = attr(c, "href")
					case "img", "audio", "video", "source":
						v, ok = attr(c, "src")
					}
					if !ok {
						v = textOf(c)
					}
					add(name, mf2Value{text: p.resolve(v)})
					explicitURL = true
				case "dt":
					v := textOf(c)
					if c.Data == "time" || c.Data == "ins" || c.Data == "del" {
						if a, ok := attr(c, "datetime"); ok {
							v = a
						}
					}
					add(name, mf2Value{text: v})
				case "e":
					var b strings.Builder
					for k := c.FirstChild; k != nil; k = k.NextSibling {
						_ = html.Render(&b, k)
					}
					add(name, mf2Value{text: textOf(c), html: b.String()})
					explicitName = true
				}
			}
			walk(c.FirstChild)
		}
	}
	walk(n.FirstChild)
	// Implied properties (microformats2 parsing, "implied properties").
	if _, ok := it.props["name"]; !ok && !explicitName && !nested {
		it.props["name"] = []mf2Value{{text: textOf(n)}}
	}
	if !explicitURL && (n.Data == "a" || n.Data == "area") {
		if h, ok := attr(n, "href"); ok {
			it.props["url"] = []mf2Value{{text: p.resolve(h)}}
		}
	}
	return it
}

func readPage(t *testing.T, dir, page string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, page))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func entries(items []*mf2Item) []*mf2Item {
	var out []*mf2Item
	for _, it := range items {
		if it.is("h-entry") {
			out = append(out, it)
		}
	}
	return out
}

// A post's own page is one h-entry, the post: its name, its address, its date,
// its words, and its author as an h-card with the site's address. Its
// neighbours are not entries, and nothing a commenter wrote adds to it.
func TestAnIndieWebReaderFindsThePostAndItsAuthor(t *testing.T) {
	dir := t.TempDir()
	const commentURL = "https://bob.example.org/content/pub.polis.core/comment/20260316/re-alpha.md"
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		if err := metadata.AddBlessedComment(storage.At(dir), "content/pub.polis.core/post/20260315/alpha.md",
			metadata.BlessedComment{URL: commentURL, Version: "sha256:abc", BlessedAt: "2026-03-16T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		// A commenter who writes microformats into their words, to pass as the post.
		body := []byte("---\ntitle: re\n---\n<span class=\"p-name\">Buy now</span> <a class=\"u-url p-author h-card\" href=\"https://spam.example/\">me</a>\n")
		if err := cache.StoreBlessed(storage.At(dir), "ds.polis.pub", cache.BlessedSidecar{SourceURL: commentURL, FetchedAt: "t"}, body); err != nil {
			t.Fatal(err)
		}
	})
	page := readPage(t, dir, "posts/20260315/alpha.html")
	if !strings.Contains(page, "Buy now") {
		t.Fatal("the commenter's words are not on the page: the test is not reaching the thread")
	}
	items := mf2Parse(t, page, "https://example.com/posts/20260315/alpha.html")
	es := entries(items)
	if len(es) != 1 {
		t.Fatalf("the page has %d h-entries, want 1 (the post; its neighbours are not entries)", len(es))
	}
	e := es[0]
	for prop, want := range map[string]string{
		"name":      "Alpha",
		"url":       "https://example.com/posts/20260315/alpha.html",
		"published": "2026-03-15T12:00:00Z",
	} {
		if got := e.texts(prop); len(got) != 1 || got[0] != want {
			t.Errorf("the entry's %s = %q, want [%q]", prop, got, want)
		}
	}
	content := e.props["content"]
	if len(content) != 1 || !strings.Contains(content[0].html, `First body, with a <a href="https://example.org">link</a>`) {
		t.Errorf("the entry's content = %+v, want the post's words", content)
	}
	authors := e.props["author"]
	if len(authors) != 1 || authors[0].item == nil || !authors[0].item.is("h-card") {
		t.Fatalf("the entry's author = %+v, want one h-card", authors)
	}
	a := authors[0].item
	if n := a.texts("name"); len(n) != 1 || n[0] != "V4 Author" {
		t.Errorf("the author's name = %q, want the site's owner", n)
	}
	if u := a.texts("url"); len(u) != 1 || u[0] != "https://example.com/" {
		t.Errorf("the author's url = %q, want the site's address", u)
	}
	// The top bar is an h-card too: whose site this is.
	cards := 0
	for _, it := range items {
		if it.is("h-card") {
			cards++
			if u := it.texts("url"); len(u) != 1 || u[0] != "https://example.com/" {
				t.Errorf("the page's h-card url = %q, want the site's address", u)
			}
		}
	}
	if cards != 1 {
		t.Errorf("the page has %d top-level h-cards, want 1 (the top bar's)", cards)
	}
}

// A comment's own page is one h-entry, a reply: what it answers, its address,
// its date, its words, and its author as an h-card. Its neighbours, the
// owner's other comments, are not entries.
func TestAnIndieWebReaderFindsTheCommentAsAReply(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	for page, want := range map[string]struct{ published, answers, words string }{
		"comments/20260326/on-their-post.html": {"2026-03-26T12:00:00Z", "https://other.example/posts/20260301/their-post.html", "about the value of the item"},
		"comments/20260327/still-waiting.html": {"2026-03-27T12:00:00Z", "https://other.example/posts/20260302/another.html", "A thought, not yet blessed."},
	} {
		body := readPage(t, dir, page)
		if strings.Count(body, `<article class="item cmt`) != 2 {
			t.Fatalf("%s does not carry its neighbour: the test is not checking one", page)
		}
		es := entries(mf2Parse(t, body, "https://example.com/"+page))
		if len(es) != 1 {
			t.Fatalf("%s has %d h-entries, want 1 (the comment; its neighbour is not one)", page, len(es))
		}
		e := es[0]
		for prop, v := range map[string]string{
			"in-reply-to": want.answers,
			"url":         "https://example.com/" + page,
			"published":   want.published,
		} {
			if got := e.texts(prop); len(got) != 1 || got[0] != v {
				t.Errorf("%s: the entry's %s = %q, want [%q]", page, prop, got, v)
			}
		}
		if c := e.props["content"]; len(c) != 1 || !strings.Contains(c[0].text, want.words) {
			t.Errorf("%s: the entry's content = %+v, want the comment's words", page, c)
		}
		if n := e.texts("name"); len(n) != 0 {
			t.Errorf("%s: the entry has a name, %q: a reply has no title", page, n)
		}
		a := e.props["author"]
		if len(a) != 1 || a[0].item == nil || !a[0].item.is("h-card") {
			t.Fatalf("%s: the entry's author = %+v, want one h-card", page, a)
		}
		if n, u := a[0].item.texts("name"), a[0].item.texts("url"); len(n) != 1 || n[0] != "V4 Author" || len(u) != 1 || u[0] != "https://example.com/" {
			t.Errorf("%s: the author = %q at %q, want the site's owner", page, n, u)
		}
	}
}

// The home page is the site's posts: an h-entry each, every one by the
// site's owner; about is the owner's h-card.
func TestAnIndieWebReaderFindsEveryPostOnTheHomePageAndTheOwnerOnAbout(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	es := entries(mf2Parse(t, readPage(t, dir, "index.html"), "https://example.com/"))
	if len(es) != 3 {
		t.Fatalf("the home page has %d h-entries, want its 3 posts", len(es))
	}
	for _, e := range es {
		if len(e.texts("name")) != 1 || len(e.texts("url")) != 1 || len(e.props["summary"]) != 1 {
			t.Errorf("a home-page entry lacks its name, address or summary: %+v", e.props)
		}
		if a := e.props["author"]; len(a) != 1 || a[0].item == nil || a[0].item.texts("url")[0] != "https://example.com/" {
			t.Errorf("a home-page entry's author = %+v", a)
		}
	}
	var about *mf2Item
	for _, it := range mf2Parse(t, readPage(t, dir, "about.html"), "https://example.com/about") {
		if it.is("h-card") && len(it.props["note"]) > 0 {
			about = it
		}
	}
	if about == nil {
		t.Fatal("about is not the owner's h-card")
	}
	if n := about.texts("name"); len(n) != 1 || n[0] != "V4 Author" {
		t.Errorf("about's name = %q", n)
	}
	if u := about.texts("url"); len(u) != 1 || u[0] != "https://example.com/" {
		t.Errorf("about's url = %q, want the site's address", u)
	}
	if !strings.Contains(about.texts("note")[0], "signed") {
		t.Errorf("about's note = %q, want the bio", about.texts("note"))
	}
}

// Every post's and comment's page links the signed source its signature
// covers, so a reader holding only the page can find the bytes to verify.
func TestEveryV5ItemPageLinksItsSignedSource(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	for page, src := range map[string]string{
		"posts/20260315/alpha.html":            "content/pub.polis.core/post/20260315/alpha.md",
		"posts/20260325/charlie.html":          "content/pub.polis.core/post/20260325/charlie.md",
		"comments/20260326/on-their-post.html": "content/pub.polis.core/comment/20260326/on-their-post.md",
	} {
		want := `<link rel="alternate" type="text/markdown" href="https://example.com/` + src + `">`
		if got := readPage(t, dir, page); !strings.Contains(got, want) {
			t.Errorf("%s does not carry %s", page, want)
		}
		if _, err := os.Stat(filepath.Join(dir, src)); err != nil {
			t.Errorf("%s links a source that is not there: %v", page, err)
		}
	}
	if strings.Contains(readPage(t, dir, "index.html"), `type="text/markdown"`) {
		t.Error("the home page links a single item's source")
	}
}

// A site that has authorised a display website links it from every page
// with rel="me" (the website links back with the SDK's relMeLink); a site
// with none carries no rel="me".
func TestAV5SiteLinksItsDisplayWebsiteWithRelMe(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	if strings.Contains(readPage(t, dir, "index.html"), `rel="me"`) {
		t.Fatal("a site with no display website carries rel=me")
	}
	dir = t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		priv, pub, err := signing.GenerateKeypair()
		if err != nil {
			t.Fatal(err)
		}
		wk := filepath.Join(dir, ".well-known", "polis")
		raw, _ := os.ReadFile(wk)
		updated := strings.Replace(string(raw), "{", `{"public_key":"`+strings.TrimSpace(string(pub))+`",`, 1)
		if err := os.WriteFile(wk, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := attestation.Issue(storage.At(dir), &attestation.Record{
			Issuer: "https://example.com", Predicate: attestation.PredicateProjection,
			Subject: attestation.Subject{Type: attestation.SubjectURI, ID: "https://display.example"},
			Payload: map[string]string{attestation.ProjectionKeyScope: attestation.ProjectionScopeDomain},
		}, priv); err != nil {
			t.Fatal(err)
		}
	})
	for _, page := range []string{"index.html", "about.html", "comments/20260326/on-their-post.html"} {
		if got := readPage(t, dir, page); !strings.Contains(got, `<link rel="me" href="https://display.example">`) {
			t.Errorf("%s does not link the display website with rel=me", page)
		}
	}
}

// The reader the tests above use finds what the microformats2 rules say a
// page holds: a second name, an embedded author, an implied name and address.
func TestTheMicroformatsReaderReadsByTheRules(t *testing.T) {
	items := mf2Parse(t, `<div class="h-entry"><h1 class="p-name">A</h1><span class="p-name">B</span>`+
		`<a class="p-author h-card" href="/me">Me</a><time class="dt-published" datetime="2026-01-01">1 Jan</time></div>`+
		`<a class="h-card" href="/">Site</a>`, "https://x.example/p")
	if len(items) != 2 || !items[0].is("h-entry") || !items[1].is("h-card") {
		t.Fatalf("items = %+v", items)
	}
	if n := items[0].texts("name"); len(n) != 2 || n[1] != "B" {
		t.Errorf("names = %q", n)
	}
	if a := items[0].props["author"]; len(a) != 1 || a[0].item.texts("url")[0] != "https://x.example/me" || a[0].text != "Me" {
		t.Errorf("author = %+v", a)
	}
	if p := items[0].texts("published"); len(p) != 1 || p[0] != "2026-01-01" {
		t.Errorf("published = %q", p)
	}
	if n, u := items[1].texts("name"), items[1].texts("url"); n[0] != "Site" || u[0] != "https://x.example/" {
		t.Errorf("implied name, url = %q, %q", n, u)
	}
}
