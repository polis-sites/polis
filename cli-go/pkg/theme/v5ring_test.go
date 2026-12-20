// SPDX-License-Identifier: AGPL-3.0-only

package theme

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
)

// The focus ring says where a keyboard is, so it reaches 3:1 (WCAG 2.2, 1.4.11
// and 2.4.13) on everything it is drawn on, in every theme and whatever its
// hue. ⚠️ The gold test beside this one looks only at gold, so a cyan ring at
// 1.36:1 on a light page passed it.
//
// The ring is accent-2 on a card and in the bar, and --ring-page on the page
// (around a card).

// ringSurfaces is every background the accent-2 ring is drawn on: a card, a
// card under the pointer, the bar (over the page, when it is translucent), and
// the tints a card lays under its links: a quiet chip, the comment panel, a
// quotation in a block.
func ringSurfaces(th *V5Theme) map[string]rgb {
	hex := func(token string) rgb { c, _ := parseHex(th.colour(token)); return c }
	surface, site := hex("surface"), hex("site")
	out := map[string]rgb{
		"surface":       surface,
		"card-hover":    hex("card-hover"),
		"bar":           hex("bar"),
		"a chip":        mix(surface, hex("text"), .06),
		"comment panel": mix(surface, site, .05),
	}
	if th.Get("quote-style") == "block" {
		out["a quotation"] = mix(surface, site, .08)
	}
	if th.Get("top-bar") == "translucent" {
		out["bar over the page"] = mix(hex("bar"), hex("bg"), .22)
	}
	return out
}

func ringProblems(name string, th *V5Theme) []string {
	var out []string
	check := func(ring, on string, bg rgb) {
		c, ok := parseHex(ring)
		if !ok {
			out = append(out, name+": the ring "+ring+" is not a colour")
			return
		}
		if r := contrast(c, bg); r < 3 {
			out = append(out, V5ContrastProblem{name + ": the focus ring " + ring + " on " + on + " " + bg.hex(), r, 3}.String())
		}
	}
	for on, bg := range ringSurfaces(th) {
		check(th.colour("accent-2"), on, bg)
	}
	for _, n := range []string{"bg", "bg-gradient"} {
		if bg, ok := parseHex(th.Get(n)); ok {
			check(drawnPageRing(th), "the page ("+n+")", bg)
		}
	}
	return out
}

var ringPageDecl = regexp.MustCompile(`--ring-page: (#[0-9a-f]+);`)

// drawnPageRing is the page's ring as the stylesheet draws it: what the theme
// writes, else the shape's default, accent-2.
func drawnPageRing(th *V5Theme) string {
	if m := ringPageDecl.FindStringSubmatch(V5ThemeCSS("t", th)); m != nil {
		return m[1]
	}
	return th.colour("accent-2")
}

func TestEveryV5ThemesFocusRingReaches3To1(t *testing.T) {
	defs := v5Definitions(t)
	if len(defs) < 10 {
		t.Fatalf("found %d v5 themes, want every shipped one", len(defs))
	}
	for name, b := range defs {
		th, err := ParseV5Theme(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, p := range ringProblems(name, th) {
			t.Error(p)
		}
		// Only a theme whose accent-2 falls short on its page gets another
		// colour there: every other theme's ring is as it was.
		if own := ringPageDecl.MatchString(V5ThemeCSS(name, th)); own != (name == "elwood-noise") {
			t.Errorf("%s: writes its own page ring: %v", name, own)
		}
	}
	// The polis default, which a site with no theme draws in.
	for _, p := range ringProblems("the default", &V5Theme{}) {
		t.Error(p)
	}
}

// A theme, or an owner's own colours, that no shipped theme resembles: the
// page's ring is still found, on a light page, a dark one and one that fades.
func TestThePageRingIsMovedUntilItReads(t *testing.T) {
	for name, tokens := range map[string]map[string]string{
		"light accent, light page": {"bg": "#ffffff", "accent-2": "#ffee88"},
		"dark accent, dark page":   {"bg": "#101010", "accent-2": "#202060"},
		"accent the page's own":    {"bg": "#808080", "accent-2": "#808080"},
		"a page that fades":        {"bg": "#ffffff", "bg-gradient": "#b0b0b0", "accent-2": "#ffee88"},
	} {
		th := &V5Theme{Tokens: tokens}
		ring, _ := parseHex(drawnPageRing(th))
		for _, n := range []string{"bg", "bg-gradient"} {
			if bg, ok := parseHex(th.Get(n)); ok && contrast(ring, bg) < 3 {
				t.Errorf("%s: the page ring %s reaches %.2f:1 on %s", name, ring.hex(), contrast(ring, bg), bg.hex())
			}
		}
	}
}

// The shape draws the page's ring in --ring-page and every other in accent-2,
// and no other outline exists: a ring this test does not know about would be
// one nothing measures.
func TestTheV5ShapeDrawsNoOtherRing(t *testing.T) {
	b, err := fs.ReadFile(bundle.ReferencePayloadFS(), "pub.polis.core/shapes/v5/v5.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	want := map[string]string{
		":focus-visible":                  "outline: 2px solid var(--accent-2)",
		".item:not(.still):focus-visible": "outline: 2px solid var(--ring-page)",
		".find input":                     "outline: none", // its caret shows the focus
	}
	found := 0
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		if !regexp.MustCompile(`outline(-color)?:`).MatchString(m[2]) {
			continue
		}
		found++
		sel := strings.TrimSpace(m[1])
		if w, ok := want[sel]; !ok || !strings.Contains(m[2], w) {
			t.Errorf("%s draws an outline this test does not measure: %s", sel, strings.TrimSpace(m[2]))
		}
	}
	if found != len(want) {
		t.Errorf("found %d outlines in v5.css, want %d", found, len(want))
	}
}

// A terms page's site name is drawn on the bar, as the site's handle is on
// every other page: straight on the page colour it was unreadable on a theme
// whose cards are dark and whose page is light. On the bar it is the text
// colour, which reaches 4.5:1 there in every theme, and its focus ring
// accent-2's, measured on the bar above. A browser paints no outline on an
// inline link that holds a block, so the link must be one.
func TestTheTermsPagesSiteNameReadsInEveryTheme(t *testing.T) {
	b, err := fs.ReadFile(bundle.ReferencePayloadFS(), "pub.polis.core/shapes/v5/v5.css")
	if err != nil {
		t.Fatal(err)
	}
	for sel, want := range map[string][]string{
		".license-page .site-header":   {"background: var(--bar-fill)", "position: fixed"},
		".license-page .site-header a": {"color: var(--text)", "display: block"},
	} {
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + ` \{([^}]*)\}`).FindStringSubmatch(string(b))
		if m == nil {
			t.Fatalf("v5.css has no %s rule", sel)
		}
		for _, w := range want {
			if !strings.Contains(m[1], w) {
				t.Errorf("%s no longer has %q: re-check that the name reads on what is behind it", sel, w)
			}
		}
	}
	themes := map[string]*V5Theme{"the default": {}}
	for name, def := range v5Definitions(t) {
		th, err := ParseV5Theme(def)
		if err != nil {
			t.Fatal(err)
		}
		themes[name] = th
	}
	for name, th := range themes {
		text, _ := parseHex(th.colour("text"))
		bar, _ := parseHex(th.colour("bar"))
		page, _ := parseHex(th.colour("bg"))
		on := map[string]rgb{"the bar": bar}
		if th.Get("top-bar") == "translucent" {
			on["the bar over the page"] = mix(bar, page, .22)
		}
		for what, bg := range on {
			if r := contrast(text, bg); r < 4.5 {
				t.Errorf("%s: the site name is %.2f:1 on %s, needs 4.5:1", name, r, what)
			}
		}
	}
}
