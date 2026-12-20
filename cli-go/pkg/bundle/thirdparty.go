// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import (
	"fmt"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// What a site's public pages ask of anyone other than the site itself.
//
// ⭐ Three choices, each the owner's, each in the registry (private):
//
//   - fonts: "google" (the default: Google Fonts serves them, and so learns of
//     every page view), "site" (the site serves its own copy of the shape's
//     fonts, pkg/webfont) or "system" (no web font at all: the reader's own).
//   - widget: "on" (the default: polis.pub's comment and follow widget, which
//     the page loads from polis.pub) or "off" (no widget: the page has no
//     comment or follow buttons).
//   - following-latest: "on" (the default: the following page asks each
//     followed site for its latest post, from the reader's browser) or "off"
//     (it lists the sites alone).
//
// ⛔ The defaults are what every site did before these existed, so a site whose
// owner never chooses renders exactly as before.

// Fonts settings.
const (
	FontsGoogle = "google"
	FontsSite   = "site"
	FontsSystem = "system"
)

// ThirdParty is a site's choices, with the defaults filled in.
type ThirdParty struct {
	Fonts           string // FontsGoogle, FontsSite or FontsSystem
	Widget          bool   // the polis.pub widget is on the page
	FollowingLatest bool   // the following page asks followed sites for their latest post
}

// DefaultThirdParty is what a site that never chose gets.
func DefaultThirdParty() ThirdParty {
	return ThirdParty{Fonts: FontsGoogle, Widget: true, FollowingLatest: true}
}

// LoadThirdParty reads the site's choices. A missing registry, or one that
// never chose, is the defaults; an unreadable one is too, because a page must
// still render (the registry's other readers report it).
func LoadThirdParty(site storage.Site) ThirdParty {
	tp := DefaultThirdParty()
	reg, err := LoadRegistry(site)
	if err != nil {
		return tp
	}
	switch reg.Fonts {
	case FontsSite, FontsSystem:
		tp.Fonts = reg.Fonts
	}
	tp.Widget = reg.Widget != "off"
	tp.FollowingLatest = reg.FollowingLatest != "off"
	return tp
}

// ThirdPartySettings names each setting and the values it takes, in the
// order the CLI lists them.
var ThirdPartySettings = []struct {
	Name   string
	Values []string
}{
	{"fonts", []string{FontsGoogle, FontsSite, FontsSystem}},
	{"widget", []string{"on", "off"}},
	{"following-latest", []string{"on", "off"}},
}

// SetThirdParty records one choice. A default value is stored as absent, so a
// site that sets a choice back leaves its registry as it was.
func SetThirdParty(site storage.Site, name, value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	var allowed []string
	for _, s := range ThirdPartySettings {
		if s.Name == name {
			allowed = s.Values
		}
	}
	if allowed == nil {
		return fmt.Errorf("unknown setting %q", name)
	}
	ok := false
	for _, v := range allowed {
		ok = ok || v == value
	}
	if !ok {
		return fmt.Errorf("%s must be one of %s", name, strings.Join(allowed, ", "))
	}
	reg, err := LoadRegistryOrInit(site)
	if err != nil {
		return fmt.Errorf("load registry: %w", err)
	}
	stored := value
	if value == allowed[0] {
		stored = ""
	}
	switch name {
	case "fonts":
		reg.Fonts = stored
	case "widget":
		reg.Widget = stored
	case "following-latest":
		reg.FollowingLatest = stored
	}
	return SaveRegistry(site, reg)
}
