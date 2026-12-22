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
	"github.com/polis-sites/polis/cli-go/pkg/theme"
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
		if !strings.Contains(s, `<link rel="stylesheet" href="/fonts/fonts.css?v=`+fontsVersion(t, dir)+`">`) {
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

// TestASiteThatNeverChoseRendersAsBefore: no choice is the site's own fonts
// (never Google's), the widget with its integrity hash, and nothing for the
// controller; and a choice set back to its default leaves the registry with
// nothing new in it.
func TestASiteThatNeverChoseRendersAsBefore(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`<link rel="stylesheet" href="/fonts/fonts.css?v=` + fontsVersion(t, dir) + `">`,
		WidgetScriptTag(),
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the default page lost %s", want)
		}
	}
	for _, google := range []string{"fonts.googleapis.com", "fonts.gstatic.com"} {
		if strings.Contains(s, google) {
			t.Errorf("the default page names %s", google)
		}
	}
	// "google" is no longer a choice.
	if err := bundle.SetThirdParty(storage.At(dir), "fonts", "google"); err == nil {
		t.Error("fonts google was accepted")
	}
	if strings.Contains(s, "data-following-latest") {
		t.Error("the default page tells the controller not to ask")
	}

	// The widget's "on" is the exception: it is kept as said, because with no
	// discovery service it is what puts the widget on the page.
	before, _ := os.ReadFile(filepath.Join(dir, bundle.RegistryKey))
	setThirdParty(t, dir, "fonts", "system", "fonts", "site", "following-latest", "off", "following-latest", "on")
	after, _ := os.ReadFile(filepath.Join(dir, bundle.RegistryKey))
	if string(before) != string(after) {
		t.Errorf("setting choices back to their defaults changed the registry:\n%s\n%s", before, after)
	}
}

// renderedPages is every HTML page a render wrote into dir, outside .polis.
func renderedPages(t *testing.T, dir string) map[string]string {
	t.Helper()
	pages := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".polis" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".html") {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(dir, p)
			pages[rel] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// TestASiteWithNoDiscoveryServiceLoadsNoWidget: rendered with the discovery
// service off, no page of a v5 site carries polis.pub's widget, because a
// comment or follow made through it could never reach the owner; unless the
// owner set the widget on in so many words, which is honoured.
func TestASiteWithNoDiscoveryServiceLoadsNoWidget(t *testing.T) {
	dsOff := func(c *PageConfig) { c.DiscoveryOff = true }

	dir := t.TempDir()
	renderV5SiteWith(t, dir, "daryl", nil, dsOff)
	pages := renderedPages(t, dir)
	if len(pages) < len(v5Pages) {
		t.Fatalf("only %d pages rendered", len(pages))
	}
	for page, s := range pages {
		if strings.Contains(s, "polis.pub/widget-") {
			t.Errorf("%s loads polis.pub's widget with the discovery service off", page)
		}
	}

	chosen := t.TempDir()
	renderV5SiteWith(t, chosen, "daryl", func(dir string) { setThirdParty(t, dir, "widget", "on") }, dsOff)
	page, err := os.ReadFile(filepath.Join(chosen, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), WidgetScriptTag()) {
		t.Error("the owner set the widget on explicitly, and the page has none")
	}

	// With the discovery service on, a site that never chose keeps the widget.
	on := t.TempDir()
	renderV5SiteWith(t, on, "daryl", nil, nil)
	page, err = os.ReadFile(filepath.Join(on, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), WidgetScriptTag()) {
		t.Error("with the discovery service on, the default page lost the widget")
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

// fontsVersion is the version the site's own fonts.css address carries: a
// hash of the stylesheet the render wrote.
func fontsVersion(t *testing.T, dir string) string {
	t.Helper()
	css, err := os.ReadFile(filepath.Join(dir, "fonts", "fonts.css"))
	if err != nil {
		t.Fatalf("the site's fonts were not written: %v", err)
	}
	return webfont.StylesheetVersion(string(css))
}

// TestEveryThemesFontsAreServedByTheSite: whatever families a theme names
// (Playfair Display, Space Grotesk, …), the site is written each one, with its
// licence, and its stylesheet names nothing it was not written; and a site is
// written no family its theme does not use.
func TestEveryThemesFontsAreServedByTheSite(t *testing.T) {
	for _, themeName := range []string{"daryl", "elwood-noise", "elwood-signal"} {
		dir := t.TempDir()
		renderV5SiteAt(t, dir, themeName, nil)
		v5t, _, err := theme.LoadV5SiteTheme(storage.At(dir), themeName)
		if err != nil {
			t.Fatal(err)
		}
		css, err := os.ReadFile(filepath.Join(dir, "fonts", "fonts.css"))
		if err != nil {
			t.Fatalf("%s: no fonts.css: %v", themeName, err)
		}
		for _, family := range theme.V5FontFamilies(v5t) {
			if !strings.Contains(string(css), "font-family: '"+family+"';") {
				t.Errorf("%s draws in %s, which its fonts.css does not declare", themeName, family)
			}
		}
		for _, m := range regexp.MustCompile(`url\(/fonts/([^)]+)\)`).FindAllStringSubmatch(string(css), -1) {
			if _, err := os.Stat(filepath.Join(dir, "fonts", m[1])); err != nil {
				t.Errorf("%s: fonts.css names %s, which the site does not hold", themeName, m[1])
			}
		}
		for _, f := range webfont.FilesFor(theme.V5FontFamilies(v5t)...) {
			if _, err := os.Stat(filepath.Join(dir, "fonts", f)); err != nil {
				t.Errorf("%s: %s was not written", themeName, f)
			}
		}
		entries, _ := os.ReadDir(filepath.Join(dir, "fonts"))
		if len(entries) != len(webfont.FilesFor(theme.V5FontFamilies(v5t)...))+1 {
			t.Errorf("%s: the site holds %d font files, want only its theme's", themeName, len(entries))
		}
	}
}
