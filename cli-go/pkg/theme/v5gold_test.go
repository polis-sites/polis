// SPDX-License-Identifier: AGPL-3.0-only

package theme

import (
	"math"
	"testing"
)

// A theme's gold is a mark, never words: a focus ring, a count, the site's
// mark, a list marker. WCAG asks 3:1 of a mark that carries meaning,
// against what it is drawn on, and gold is the hue that most easily falls
// short on a light page. So every gold a v5 theme draws as a mark reaches 3:1
// on every background that mark meets:
//
//   - accent-2 is the focus ring on a card and in the bar (every theme's ring,
//     whatever its hue and the page's included, is v5ring_test.go's);
//   - site strokes and marks the card, and its menu box in the bar;
//   - heading-color is the titles, on the card;
//   - rollover-color is a card's edge under the pointer, between the card and
//     the page;
//   - wordmark is in the footer, on the bar;
//   - mark is the site's mark, on a card and in the bar; mark-ink is its
//     initial, on the mark.
//
// A texture's colours are not marks: polis draws the pattern faint, capped so
// it never competes with the cards, and it says nothing.
func TestEveryV5ThemesGoldMarksReach3To1(t *testing.T) {
	marks := []struct {
		token string
		on    []string
	}{
		{"accent-2", []string{"surface", "bar"}},
		{"site", []string{"surface", "bar"}},
		{"heading-color", []string{"surface"}},
		{"rollover-color", []string{"surface", "bg"}},
		{"wordmark", []string{"bar"}},
		{"mark", []string{"surface", "bar"}},
		{"mark-ink", []string{"mark"}},
	}
	golds := 0
	for name, b := range v5Definitions(t) {
		th, err := ParseV5Theme(b)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, m := range marks {
			c, ok := parseHex(th.colour(m.token))
			if !ok || !isGold(c) {
				continue
			}
			golds++
			for _, on := range m.on {
				bg, ok := parseHex(th.colour(on))
				if !ok {
					continue // "own": the owner's colours, not the theme's
				}
				if r := contrast(c, bg); r < 3 {
					t.Errorf("%s: its gold %s (%s) reaches %.2f:1 on %s (%s), needs 3:1", name, m.token, c.hex(), r, on, bg.hex())
				}
			}
		}
	}
	// especial, especial-light and stardust draw gold: a scan that found none
	// would pass for the wrong reason.
	if golds < 3 {
		t.Errorf("found %d gold marks across the themes, want at least 3: is isGold still finding them?", golds)
	}
}

// isGold: a saturated yellow-orange, the hue band gold, ochre and amber share.
func isGold(c rgb) bool {
	hi := math.Max(c.r, math.Max(c.g, c.b))
	lo := math.Min(c.r, math.Min(c.g, c.b))
	if hi-lo < 0.25 {
		return false // grey or nearly
	}
	var h float64
	switch hi {
	case c.r:
		h = math.Mod((c.g-c.b)/(hi-lo), 6) * 60
	case c.g:
		h = ((c.b-c.r)/(hi-lo) + 2) * 60
	default:
		h = ((c.r-c.g)/(hi-lo) + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h >= 38 && h <= 58
}

func TestIsGoldFindsGoldAndNotItsNeighbours(t *testing.T) {
	for hex, want := range map[string]bool{
		"#b8860b": true, "#c8a014": true, "#6e5600": true, "#d8b028": true,
		"#397f84": false, "#e07e52": false, "#e8a060": false, "#d4302f": false, "#808080": false, "#ffffff": false,
	} {
		c, _ := parseHex(hex)
		if got := isGold(c); got != want {
			t.Errorf("isGold(%s) = %v, want %v", hex, got, want)
		}
	}
}
