// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// v5HeadingLevels is the level of every heading a page carries, in order.
func v5HeadingLevels(page string) []int {
	var out []int
	for _, m := range regexp.MustCompile(`<h([1-6])[\s>]`).FindAllStringSubmatch(page, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

// A page's headings never skip a level going down (WCAG 1.3.1): under the
// page's one h1, each card's title, and following's heading, is an h2.
func TestV5PagesNeverSkipAHeadingLevel(t *testing.T) {
	dir := renderV5Site(t, "vice")
	for _, p := range v5Pages {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		levels := v5HeadingLevels(string(b))
		if n := strings.Count(string(b), "<h1"); n != 1 {
			t.Errorf("%s has %d h1, want one", p, n)
		}
		prev := 1
		for _, l := range levels {
			if l > prev+1 {
				t.Errorf("%s goes from h%d to h%d (headings %v)", p, prev, l, levels)
				break
			}
			prev = l
		}
	}
}

// On every item's own page the item's h1 is the page's first heading, and the
// neighbours' headings follow it: a reader moving by heading meets the item
// first. The newer neighbours above it carry their titles as words, still
// drawn as titles. The fixture's middle post has neighbours on both sides.
func TestOnAV5ItemPageTheItemsH1IsTheFirstHeading(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "vice", func(dir string) {
		writeStreamPost(t, dir, "20260330", "delta", "Delta", "Fourth body.")
	})
	pages := []string{"posts/20260315/alpha.html", "posts/20260320/bravo.html", "posts/20260325/charlie.html", "posts/20260330/delta.html",
		"comments/20260326/on-their-post.html", "comments/20260327/still-waiting.html", "about.html"}
	sawAbove := false
	for _, p := range pages {
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		levels := v5HeadingLevels(page)
		if len(levels) == 0 || levels[0] != 1 {
			t.Errorf("%s: the first heading is not the page's h1 (headings %v)", p, levels)
		}
		focus := strings.Index(page, "data-focus")
		if focus < 0 && p != "about.html" {
			t.Fatalf("%s has no item of its own", p)
		}
		// A post's neighbours are posts, each with a title; a comment's are comments, which have none.
		if above := strings.Count(page[:max(focus, 0)], `data-neighbour`); above > 0 && strings.HasPrefix(p, "posts/") {
			sawAbove = true
			if n := strings.Count(page[:focus], `<div class="ttl`); n != above {
				t.Errorf("%s: %d neighbours above the item, %d with their title as words", p, above, n)
			}
		}
		if p == "posts/20260320/bravo.html" && !strings.Contains(page[focus:], `<h2 class="p-name">`) {
			t.Errorf("%s: the neighbours below the item lost their headings", p)
		}
	}
	if !sawAbove {
		t.Error("no item page had a neighbour above it: the test checks nothing")
	}
}

// The menu hides a link's label when it is tight and on a narrow screen, and a
// hidden label names nothing: every menu link carries its name in aria-label.
func TestV5MenuLinksAreNamedWhenTheirLabelIsHidden(t *testing.T) {
	dir := renderV5Site(t, "vice")
	b, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	links := regexp.MustCompile(`<a class="way[^"]*"[^>]*>`).FindAllString(string(b), -1)
	if len(links) < 4 {
		t.Fatalf("found %d menu links", len(links))
	}
	for _, l := range links {
		title := regexp.MustCompile(`title="([^"]+)"`).FindStringSubmatch(l)
		if title == nil || !strings.Contains(l, `aria-label="`+title[1]+`"`) {
			t.Errorf("a menu link has no aria-label matching its title: %s", l)
		}
	}
}

// A site states its language in .well-known/polis; every v5 page says it in
// <html lang>. A site that states none is English, as every page said before.
func TestV5PagesCarryTheSitesLanguage(t *testing.T) {
	dir := renderV5Site(t, "vice")
	for _, p := range v5Pages {
		b, _ := os.ReadFile(filepath.Join(dir, p))
		if !strings.Contains(string(b), `<html lang="en">`) {
			t.Errorf("%s: a site that states no language is not lang=\"en\"", p)
		}
	}
	dir = t.TempDir()
	renderV5SiteAt(t, dir, "vice", func(dir string) {
		wkPath := filepath.Join(dir, ".well-known", "polis")
		raw, err := os.ReadFile(wkPath)
		if err != nil {
			t.Fatal(err)
		}
		var wk map[string]any
		if err := json.Unmarshal(raw, &wk); err != nil {
			t.Fatal(err)
		}
		wk["language"] = "pt-BR"
		out, _ := json.MarshalIndent(wk, "", "  ")
		if err := os.WriteFile(wkPath, out, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	for _, p := range v5Pages {
		b, _ := os.ReadFile(filepath.Join(dir, p))
		if !strings.Contains(string(b), `<html lang="pt-BR">`) {
			t.Errorf("%s does not carry the site's language", p)
		}
	}
}

// A language that is not a well-formed tag is never written into a page: the
// page falls back to English rather than carrying the bytes as written.
func TestV5PagesRefuseAMalformedLanguage(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "vice", func(dir string) {
		wkPath := filepath.Join(dir, ".well-known", "polis")
		raw, _ := os.ReadFile(wkPath)
		var wk map[string]any
		_ = json.Unmarshal(raw, &wk)
		wk["language"] = `en"><script>x</script>`
		out, _ := json.MarshalIndent(wk, "", "  ")
		_ = os.WriteFile(wkPath, out, 0o644)
	})
	b, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if !strings.Contains(string(b), `<html lang="en">`) || strings.Contains(string(b), "<script>x") {
		t.Error("a malformed language reached the page")
	}
}
