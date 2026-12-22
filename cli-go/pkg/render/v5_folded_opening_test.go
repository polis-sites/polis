// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ⭐ Every folded card the server draws carries V5FoldedOpening of its item's
// source, the same words a query's answer gives the v5 script (opening_html)
// for a card it loads as the reader scrolls: one definition, so the two
// cannot differ. A long post with a leading title heading checks both the
// cut and the heading.
func TestEveryFoldedV5CardCarriesV5FoldedOpening(t *testing.T) {
	long := "# Delta\n\n" + strings.Repeat("A sentence about the garden in winter. ", 20) + "\n\nA second paragraph nobody folded sees."
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		writeStreamPost(t, dir, "20260324", "delta", "Delta", long)
	})

	card := regexp.MustCompile(`(?s)<article class="item (post|comment)([^"]*)" data-path="([^"]+)"[^>]*>.*?<div class="ex[^"]*">(.*?)</div>\s*<div class="ifoot">`)
	checked := map[string]bool{}
	for _, page := range []string{"index.html", "posts/20260325/charlie.html", "comments/20260327/still-waiting.html"} {
		html := mustReadFile(t, filepath.Join(dir, page))
		for _, m := range card.FindAllStringSubmatch(html, -1) {
			kind, classes, path, ex := m[1], m[2], m[3], m[4]
			if strings.Contains(classes, "open") {
				continue
			}
			src := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".html") + ".md"
			src = strings.Replace(strings.Replace(src, "posts/", "content/pub.polis.core/post/", 1), "comments/", "content/pub.polis.core/comment/", 1)
			raw, err := os.ReadFile(filepath.Join(dir, src))
			if err != nil {
				t.Fatalf("%s: folded card %s has no source %s: %v", page, path, src, err)
			}
			if want := V5FoldedOpening(string(raw), kind == "comment"); ex != want {
				t.Errorf("%s: folded card %s carries\n%s\nwant V5FoldedOpening's\n%s", page, path, ex, want)
			}
			checked[path] = true
		}
	}
	if !checked["/posts/20260324/delta.html"] {
		t.Fatalf("the long post's folded card was not found; checked %v", checked)
	}
	if len(checked) < 3 {
		t.Errorf("only %d folded cards checked: %v", len(checked), checked)
	}

	got := V5FoldedOpening("---\ntitle: Delta\n---\n"+long+"\n", false)
	if strings.Contains(got, "Delta") || strings.Contains(got, "second paragraph") || !strings.HasPrefix(got, "<p>A sentence") {
		t.Errorf("V5FoldedOpening = %q, want the opening lines without the title heading", got)
	}
}

// A folded card keeps its paragraphs: one <p> each, as the open card shows
// them, never the opening run together as one.
func TestAFoldedV5CardKeepsItsParagraphs(t *testing.T) {
	got := v5Opening("Test post to prove a point.\n\nSomeone knows what\nthat means & why.\n")
	if want := "<p>Test post to prove a point.</p><p>Someone knows what that means &amp; why.</p>"; got != want {
		t.Errorf("v5Opening = %q, want %q", got, want)
	}
	if got := v5Opening(""); got != "<p></p>" {
		t.Errorf("v5Opening of nothing = %q, want an empty paragraph", got)
	}
	long := strings.Repeat("A sentence that runs on for a while. ", 8) + "\n\n" + strings.Repeat("More words in the second one. ", 12)
	got = v5Opening(long)
	if strings.Count(got, "<p>") != 2 || !strings.HasSuffix(got, ".</p>") {
		t.Errorf("a long two-paragraph opening = %q, want both paragraphs, cut at a sentence", got)
	}
	if n := len([]rune(htmlTagPattern.ReplaceAllString(got, ""))); n > 420 {
		t.Errorf("the opening carries %d characters, want at most 420", n)
	}
}
