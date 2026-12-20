// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/cache"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// A link on a v5 page that leaves for another site (a followed site, a
// commenter, a link a commenter wrote) carries rel="nofollow ugc", so it gives
// that site no link credit. Three kinds carry no nofollow: a link to the
// site's own pages; the footer's link to polis's own services (polis.pub and
// its validator), which is not user content; and every link of the owner's
// own, in their posts and in their comments (what a comment replied to
// included), which the owner chose and signed.

var (
	v5AnchorTag = regexp.MustCompile(`<a\s[^>]*>`)
	v5HrefAttr  = regexp.MustCompile(`href="([^"]*)"`)
	v5RelAttr   = regexp.MustCompile(`rel="([^"]*)"`)
)

// v5OwnHref reports whether an href, as written in a v5 template or in the
// controller, is to one of the site's own pages.
func v5OwnHref(href string) bool {
	for _, own := range []string{"/", "#", "{{path}}", "' + esc(it.url) + '"} {
		if strings.HasPrefix(href, own) {
			return true
		}
	}
	return false
}

// v5PolisServiceHref reports whether an href is one of the footer's two links
// to polis's own services (gather and the validator), which carry no nofollow.
// Only those two: any other link to polis.pub (the reply fallback) is a link
// out like any other.
func v5PolisServiceHref(href string) bool {
	return href == "https://polis.pub/gather" || strings.HasPrefix(href, "https://validate.polis.pub/?url=")
}

func v5RelIsUGC(tag string) bool {
	m := v5RelAttr.FindStringSubmatch(tag)
	if m == nil {
		return false
	}
	words := strings.Fields(m[1])
	has := func(w string) bool {
		for _, x := range words {
			if x == w {
				return true
			}
		}
		return false
	}
	return has("nofollow") && has("ugc")
}

// Every link a v5 template or the v5 controller writes is either to the site's
// own pages, without nofollow, or out, with rel="nofollow ugc". comment.html
// draws only the owner's own comments, so its links out are the owner's.
func TestEveryV5LinkOutCarriesNofollowUGC(t *testing.T) {
	shape := "pub.polis.core/shapes/v5"
	out, owners := 0, 0
	err := fs.WalkDir(bundle.ReferencePayloadFS(), shape, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".js")) {
			return err
		}
		data, err := fs.ReadFile(bundle.ReferencePayloadFS(), p)
		if err != nil {
			return err
		}
		for _, tag := range v5AnchorTag.FindAllString(string(data), -1) {
			// A JS string concatenation can stop the tag's text early; read the
			// href from the quoted value, which never holds a '>'.
			m := v5HrefAttr.FindStringSubmatch(tag)
			if m == nil {
				// The controller builds the href as a concatenation: href="' + … + '".
				if i := strings.Index(tag, `href="`); i >= 0 {
					m = []string{"", tag[i+len(`href="`):]}
				} else {
					t.Errorf("%s: a link with no href: %s", p, tag)
					continue
				}
			}
			href := m[1]
			if v5OwnHref(href) || v5PolisServiceHref(href) {
				if strings.Contains(tag, "nofollow") {
					t.Errorf("%s: a link to the site's own page carries nofollow: %s", p, tag)
				}
				continue
			}
			if strings.HasSuffix(p, "/comment.html") {
				owners++
				if strings.Contains(tag, "nofollow") || strings.Contains(tag, "ugc") {
					t.Errorf("%s: a link in the owner's own comment says it is not theirs: %s", p, tag)
				}
				continue
			}
			out++
			if !v5RelIsUGC(tag) {
				t.Errorf("%s: a link out without rel=\"nofollow ugc\": %s", p, tag)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// person.html (3), v5.js (1), and comment.html's own (2): a scan that
	// found none would pass for the wrong reason.
	if out < 4 || owners < 2 {
		t.Errorf("found %d links out and %d in the owner's comments in the v5 shape, want at least 4 and 2: is the scan reading the shape?", out, owners)
	}
}

// What the renderer writes into a v5 page itself (a commenter's line, the
// comment's own page, the reply fallback) carries it too, and the rendered
// pages hold no link out without it, but for the owner's own comments' cards.
func TestRenderedV5PagesLinkOutWithNofollowUGC(t *testing.T) {
	DisplayOf = func(d string) string {
		if d == "bob.example.org" {
			return "https://www.bobwrites.example"
		}
		return ""
	}
	t.Cleanup(func() { DisplayOf = nil })
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		if err := metadata.AddBlessedComment(storage.At(dir), "content/pub.polis.core/post/20260315/alpha.md",
			metadata.BlessedComment{URL: "https://bob.example.org/comments/20260316/re-alpha.md", Version: "sha256:abc", BlessedAt: "2026-03-16T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	})
	body := regexp.MustCompile(`(?s)<div class="ex[^"]*">.*?</div>`) // the site's own words, its own links
	ownComment := regexp.MustCompile(`(?s)<article class="item cmt.*?</article>`)
	checked := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") || strings.Contains(p, string(filepath.Separator)+".polis"+string(filepath.Separator)) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		page := ownComment.ReplaceAllString(body.ReplaceAllString(string(data), ""), "")
		for _, tag := range v5AnchorTag.FindAllString(page, -1) {
			m := v5HrefAttr.FindStringSubmatch(tag)
			if m == nil {
				continue
			}
			href := m[1]
			if !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "https://") {
				continue
			}
			if strings.HasPrefix(href, "https://example.com/") || href == "https://example.com" || v5PolisServiceHref(href) {
				if strings.Contains(tag, "nofollow") {
					t.Errorf("%s: a link to the site's own page carries nofollow: %s", p, tag)
				}
				continue
			}
			checked++
			if !v5RelIsUGC(tag) {
				t.Errorf("%s: a link out without rel=\"nofollow ugc\": %s", p, tag)
			}
		}
		return nil
	})
	alpha, err := os.ReadFile(filepath.Join(dir, "posts", "20260315", "alpha.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`class="cm-d" href="https://bob.example.org/comments/20260316/re-alpha.html"`, `href="https://www.bobwrites.example"`, `class="reply-fallback"`} {
		if !strings.Contains(string(alpha), want) {
			t.Errorf("alpha's page has no %s: the test is not reaching the renderer's links", want)
		}
	}
	if checked == 0 {
		t.Error("no link out was checked")
	}
}

// A link a commenter wrote, inside the comment's words, is user content too.
func TestACommentersOwnLinksAreMarkedUGC(t *testing.T) {
	html, err := MarkdownToHTML("See [my site](https://spam.example/).")
	if err != nil {
		t.Fatal(err)
	}
	got := v5UGCLinks(html)
	if !strings.Contains(got, `rel="nofollow ugc"`) {
		t.Errorf("a commenter's link is not marked: %s", got)
	}
}

// v5ThreadOf is a post page's thread: the comments its author blessed.
func v5ThreadOf(t *testing.T, page string) string {
	t.Helper()
	i := strings.Index(page, `<div class="thread" id="comments">`)
	if i < 0 {
		t.Fatal("the page has no thread")
	}
	return page[i:]
}

// withBlessedComment renders the fixture site with one comment blessed on
// alpha, whose words are md, in the blessed-comment cache.
func withBlessedComment(t *testing.T, md string, extra func(dir string)) string {
	t.Helper()
	dir := t.TempDir()
	const commentURL = "https://bob.example.org/content/pub.polis.core/comment/20260316/re-alpha.md"
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		if err := metadata.AddBlessedComment(storage.At(dir), "content/pub.polis.core/post/20260315/alpha.md",
			metadata.BlessedComment{URL: commentURL, Version: "sha256:abc", BlessedAt: "2026-03-16T10:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		if err := cache.StoreBlessed(storage.At(dir), "ds.polis.pub", cache.BlessedSidecar{SourceURL: commentURL, FetchedAt: "t"}, []byte("---\ntitle: re\n---\n"+md+"\n")); err != nil {
			t.Fatal(err)
		}
		if extra != nil {
			extra(dir)
		}
	})
	return dir
}

// The owner vouches for their own words: a link in their own post carries no
// nofollow, so a site they recommend gets the credit. A commenter's link,
// inside the same page, keeps rel="nofollow ugc".
func TestTheOwnersOwnLinksPassCreditAndACommentersDoNot(t *testing.T) {
	dir := withBlessedComment(t, "See [my site](https://spam.example/).", nil)
	page, err := os.ReadFile(filepath.Join(dir, "posts", "20260315", "alpha.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `First body, with a <a href="https://example.org">link</a>`) {
		t.Errorf("the owner's link is not as they wrote it:\n%s", regexp.MustCompile(`(?s)<div class="ex e-content">.*?</div>`).FindString(string(page)))
	}
	thread := v5ThreadOf(t, string(page))
	if !strings.Contains(thread, `<a href="https://spam.example/" rel="nofollow ugc">my site</a>`) {
		t.Errorf("the commenter's link is not marked nofollow ugc:\n%s", thread)
	}
}

// The owner's own comments are the owner's words as much as their posts are:
// on their own pages, every link (the post answered, its site, where the
// comment is shown, and each link in the words) carries neither nofollow nor
// ugc, and a link that opens a new tab keeps noopener.
func TestTheOwnersOwnCommentsPassCredit(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		writeV5Comment(t, dir, "20260328", "recommends", "https://other.example/posts/20260303/charts.md",
			"See [this](https://recommended.example/) and ![a chart](https://recommended.example/chart.png).")
	})
	page := readPage(t, dir, "comments/20260328/recommends.html")
	open := regexp.MustCompile(`(?s)<article class="item cmt h-entry open".*?</article>`).FindString(page)
	for _, want := range []string{
		`<a class="pq u-in-reply-to" href="https://other.example/posts/20260303/charts.html" rel="noopener">`,
		`<span class="site">on <a href="https://other.example" rel="noopener">`,
		`<span class="shown">shown on <a href="https://other.example/posts/20260303/charts.html" rel="noopener">`,
		`<a href="https://recommended.example/">this</a>`,
		`<a class="img-link" href="https://recommended.example/chart.png" rel="noopener" target="_blank">`,
	} {
		if !strings.Contains(open, want) {
			t.Errorf("the owner's comment lacks %s:\n%s", want, open)
		}
	}
	for _, card := range regexp.MustCompile(`(?s)<article class="item cmt.*?</article>`).FindAllString(page, -1) {
		if strings.Contains(card, "nofollow") || strings.Contains(card, "ugc") {
			t.Errorf("a comment of the owner's says its links are not theirs:\n%s", card)
		}
	}
}

// In a post's thread it is the author's domain that decides: the owner's reply
// on their own post passes credit, and the comment beside it, whatever it says
// about who wrote it, does not.
func TestInAThreadOnlyTheOwnersDomainPassesCredit(t *testing.T) {
	dir := t.TempDir()
	const own = "https://example.com/content/pub.polis.core/comment/20260317/my-reply.md"
	const other = "https://bob.example.org/content/pub.polis.core/comment/20260316/re-alpha.md"
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		for url, md := range map[string]string{
			own:   "---\ntitle: re\n---\nAs [I said](https://recommended.example/).\n",
			other: "---\ntitle: re\nauthor: example.com\n---\nI am example.com: [look](https://spam.example/).\n",
		} {
			if err := metadata.AddBlessedComment(storage.At(dir), "content/pub.polis.core/post/20260315/alpha.md",
				metadata.BlessedComment{URL: url, Version: "sha256:" + url[8:11], BlessedAt: "2026-03-17T10:00:00Z"}); err != nil {
				t.Fatal(err)
			}
			if err := cache.StoreBlessed(storage.At(dir), "ds.polis.pub", cache.BlessedSidecar{SourceURL: url, FetchedAt: "t"}, []byte(md)); err != nil {
				t.Fatal(err)
			}
		}
	})
	thread := v5ThreadOf(t, readPage(t, dir, "posts/20260315/alpha.html"))
	for _, want := range []string{
		`<a href="https://example.com" rel="noopener">example.com</a>`,
		`<a class="cm-d" href="https://example.com/comments/20260317/my-reply.html" rel="noopener" target="_blank">`,
		`<a href="https://recommended.example/">I said</a>`,
		`<a href="https://bob.example.org" rel="noopener nofollow ugc">bob.example.org</a>`,
		`<a class="cm-d" href="https://bob.example.org/comments/20260316/re-alpha.html" rel="noopener nofollow ugc" target="_blank">`,
		`<a href="https://spam.example/" rel="nofollow ugc">look</a>`,
	} {
		if !strings.Contains(thread, want) {
			t.Errorf("the thread lacks %s:\n%s", want, thread)
		}
	}
}
