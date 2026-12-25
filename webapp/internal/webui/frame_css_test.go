// SPDX-License-Identifier: AGPL-3.0-only

package webui

import (
	"regexp"
	"testing"
)

// An opened card loads the whole post into .ex, which clips what overflows, so
// without an image rule a post's photo was drawn at full size and cut to a
// strip. The rule must scale it down (max-width) and keep its shape (height:
// auto), and must not crop or stretch it.
func TestOwnerAppCardScalesAPostsImageToFit(t *testing.T) {
	css, err := Assets.ReadFile("www/v5/frame.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`(?m)^\.ex img \{([^}]*)\}`).FindSubmatch(css)
	if rule == nil {
		t.Fatal("frame.css has no `.ex img` rule: an opened card crops a post's image instead of scaling it")
	}
	body := string(rule[1])
	for _, want := range []string{"max-width: 100%", "height: auto"} {
		if !regexp.MustCompile(regexp.QuoteMeta(want)).MatchString(body) {
			t.Errorf("`.ex img` lacks %q: %s", want, body)
		}
	}
	for _, never := range []string{"object-fit", "width: 100%;"} {
		if regexp.MustCompile(`(^|[^-])` + regexp.QuoteMeta(never)).MatchString(body) {
			t.Errorf("`.ex img` must not use %q (it crops or stretches): %s", never, body)
		}
	}
}

// The owner app's menu hides a button's label when the bar is tight and on a
// narrow screen, and a hidden label names nothing: the menu builder gives every
// button its section's name in aria-label.
func TestOwnerAppMenuButtonsAreNamedWhenTheirLabelIsHidden(t *testing.T) {
	js, err := Assets.ReadFile("www/v5/frame.js")
	if err != nil {
		t.Fatal(err)
	}
	menu := regexp.MustCompile(`(?s)// ── the menu ──(.*?)ways\.appendChild\(b\)`).FindSubmatch(js)
	if menu == nil {
		t.Fatal("frame.js's menu builder moved: re-check that every button is named")
	}
	if !regexp.MustCompile(`b\.setAttribute\('aria-label', k\)`).Match(menu[1]) {
		t.Error("the owner app's menu buttons carry no aria-label, so a hidden label leaves them unnamed")
	}
	css, err := Assets.ReadFile("www/v5/frame.css")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\.way:not\(\.on\) \.lbl \{ display: none; \}`).Match(css) {
		t.Error("the narrow-screen rule that hides labels moved: re-check the names")
	}
}
