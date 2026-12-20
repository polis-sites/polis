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
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/webfont"
)

// fetchedElsewhere is every address a page makes a reader's browser fetch
// from another origin: a stylesheet, preconnect, script, image or frame, and
// a CSS url() or @import. A link the reader may follow (<a href>, the page's
// own canonical address) is not a fetch.
func fetchedElsewhere(page string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<(?:link|script|img|iframe|source|video|audio)\b[^>]*?\b(?:href|src)="((?:https?:)?//[^"]+)"`).FindAllStringSubmatch(page, -1) {
		// A link to another address of the page or the site is not a fetch: no browser asks for it.
		if strings.Contains(m[0], `rel="canonical"`) || strings.Contains(m[0], `rel="alternate"`) || strings.Contains(m[0], `rel="me"`) {
			continue
		}
		out = append(out, m[1])
	}
	for _, m := range regexp.MustCompile(`(?:url\(|@import\s+)["']?((?:https?:)?//[^"')\s]+)`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

func setThirdParty(t *testing.T, dir string, settings ...string) {
	t.Helper()
	for i := 0; i+1 < len(settings); i += 2 {
		if err := bundle.SetThirdParty(storage.At(dir), settings[i], settings[i+1]); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAV5SiteCanRenderAskingNoOneElseForAnything: with its fonts its own and
// the widget left out, no page of a v5 site makes a reader's browser fetch
// anything from another origin, and the fonts it names are in the site.
func TestAV5SiteCanRenderAskingNoOneElseForAnything(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		setThirdParty(t, dir, "fonts", "site", "widget", "off", "following-latest", "off")
	})
	for _, page := range v5Pages {
		data, err := os.ReadFile(filepath.Join(dir, page))
		if err != nil {
			t.Fatalf("%s: %v", page, err)
		}
		s := string(data)
		if got := fetchedElsewhere(s); len(got) > 0 {
			t.Errorf("%s fetches from elsewhere: %v", page, got)
		}
		if !strings.Contains(s, `<link rel="stylesheet" href="/fonts/fonts.css?v=`+webfont.Version+`">`) {
			t.Errorf("%s does not name the site's own fonts", page)
		}
		if !strings.Contains(s, `data-following-latest="off"`) {
			t.Errorf("%s does not tell the controller to ask no followed site", page)
		}
	}
	css, err := os.ReadFile(filepath.Join(dir, "styles.css"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fetchedElsewhere(string(css)); len(got) > 0 {
		t.Errorf("styles.css fetches from elsewhere: %v", got)
	}
	fonts, err := os.ReadFile(filepath.Join(dir, "fonts", "fonts.css"))
	if err != nil {
		t.Fatalf("the site's fonts were not written: %v", err)
	}
	for _, m := range regexp.MustCompile(`url\(/fonts/([^)]+)\)`).FindAllStringSubmatch(string(fonts), -1) {
		if _, err := os.Stat(filepath.Join(dir, "fonts", m[1])); err != nil {
			t.Errorf("fonts.css names %s, which the site does not hold", m[1])
		}
	}
	for _, lic := range []string{"OFL-Inter.txt", "OFL-Newsreader.txt", "OFL-JetBrainsMono.txt"} {
		if _, err := os.Stat(filepath.Join(dir, "fonts", lic)); err != nil {
			t.Errorf("the licence %s is not beside the fonts", lic)
		}
	}
}

// TestSystemFontsNameNoFontsAtAll: "system" leaves the page with no font
// stylesheet, and writes no font files.
func TestSystemFontsNameNoFontsAtAll(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) { setThirdParty(t, dir, "fonts", "system") })
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, not := range []string{"fonts.googleapis.com", "fonts.gstatic.com", "/fonts/fonts.css"} {
		if strings.Contains(string(data), not) {
			t.Errorf("a system-fonts page names %s", not)
		}
	}
	if !strings.Contains(string(data), WidgetScriptTag()) {
		t.Error("the widget left the page, though only the fonts changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "fonts")); err == nil {
		t.Error("a system-fonts site was given font files")
	}
}

// TestASiteThatNeverChoseRendersAsBefore: no choice is Google's fonts, the
// widget with its integrity hash, and nothing for the controller; and a choice
// set back to its default leaves the registry with nothing new in it.
func TestASiteThatNeverChoseRendersAsBefore(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`<link rel="preconnect" href="https://fonts.googleapis.com">`,
		`<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>`,
		`<link rel="stylesheet" href="https://fonts.googleapis.com/css2?`,
		WidgetScriptTag(),
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the default page lost %s", want)
		}
	}
	if strings.Contains(s, "data-following-latest") {
		t.Error("the default page tells the controller not to ask")
	}

	before, _ := os.ReadFile(filepath.Join(dir, bundle.RegistryKey))
	setThirdParty(t, dir, "widget", "off", "widget", "on", "fonts", "site", "fonts", "google")
	after, _ := os.ReadFile(filepath.Join(dir, bundle.RegistryKey))
	if string(before) != string(after) {
		t.Errorf("setting choices back to their defaults changed the registry:\n%s\n%s", before, after)
	}
}

// TestTheControllerAsksNoFollowedSiteWhenTheOwnerSaidNot: the following page's
// questions to each followed site stop at the page's data-following-latest.
// (The controller has no JavaScript tests; this pins the guard before the
// queue that does the asking.)
func TestTheControllerAsksNoFollowedSiteWhenTheOwnerSaidNot(t *testing.T) {
	js, err := fs.ReadFile(bundle.ReferencePayloadFS(), "pub.polis.core/shapes/v5/v5.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(js)
	guard := strings.Index(s, `document.body.dataset.followingLatest === 'off') return;`)
	ask := strings.Index(s, `const answer = await askLatest(d);`)
	if guard < 0 || ask < 0 || guard > ask {
		t.Fatal("v5.js does not stop before asking followed sites when the page says data-following-latest=\"off\"")
	}
}
