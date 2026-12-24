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
//   - fonts: "site" (the default: the site serves its own copy of the fonts
//     its theme names, pkg/webfont) or "system" (no web font at all: the
//     reader's own). ⚠️ "google" (Google Fonts serves them, and so learns of
//     every page view) was the default until the sites served their own; it
//     is no longer offered, and a registry naming it reads as "site". No
//     registry could hold it: a default is stored as absent.
//   - widget: "on" (the default: polis.pub's comment and follow widget, which
//     the page loads from polis.pub) or "off" (no widget: the page has no
//     comment or follow buttons). ⚠️ A site with no discovery service
//     (DISCOVERY_SERVICE_URL=none) renders no widget unless its owner said
//     "on" in so many words (WidgetOn): a comment or follow made through it
//     could never reach the owner. So "on" is stored as given, not as absent.
//   - following-latest: "on" (the default: the following page asks each
//     followed site for its latest post, from the reader's browser) or "off"
//     (it lists the sites alone).
//
// ⛔ The defaults are what every site did before these existed, so a site whose
// owner never chooses renders as before, except that its fonts are its own.

// Fonts settings.
const (
	FontsSite   = "site"
	FontsSystem = "system"
)

// ThirdParty is a site's choices, with the defaults filled in.
type ThirdParty struct {
	Fonts           string // FontsSite or FontsSystem
	Widget          bool   // the polis.pub widget is on the page
	WidgetChosen    bool   // the owner set the widget "on" in so many words (not just never chose)
	FollowingLatest bool   // the following page asks followed sites for their latest post
}

// WidgetOn reports whether a page carries polis.pub's widget. With the
// discovery service switched off it does only when the owner set it on
// explicitly: nothing a reader did through it could reach the owner.
func (tp ThirdParty) WidgetOn(discoveryOff bool) bool {
	if discoveryOff {
		return tp.Widget && tp.WidgetChosen
	}
	return tp.Widget
}

// DefaultThirdParty is what a site that never chose gets.
func DefaultThirdParty() ThirdParty {
	return ThirdParty{Fonts: FontsSite, Widget: true, FollowingLatest: true}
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
	if reg.Fonts == FontsSystem {
		tp.Fonts = FontsSystem
	}
	tp.Widget = reg.Widget != "off"
	tp.WidgetChosen = reg.Widget == "on"
	tp.FollowingLatest = reg.FollowingLatest != "off"
	return tp
}

// ThirdPartySettings names each setting and the values it takes, in the
// order the CLI lists them.
var ThirdPartySettings = []struct {
	Name   string
	Values []string
}{
	{"fonts", []string{FontsSite, FontsSystem}},
	{"widget", []string{"on", "off"}},
	{"following-latest", []string{"on", "off"}},
	// Not about a third party, but chosen, stored and rendered the same way:
	// where the pages are published (hosting.go).
	{"hosting", []string{HostingAuto, HostingStatic, HostingServer}},
}

// SetThirdParty records one choice. A default value is stored as absent, so a
// site that sets a choice back leaves its registry as it was, except the
// widget's "on", which is kept as said: with no discovery service it is what
// puts the widget on the page (WidgetOn).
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
	if value == allowed[0] && name != "widget" {
		stored = ""
	}
	switch name {
	case "fonts":
		reg.Fonts = stored
	case "widget":
		reg.Widget = stored
	case "following-latest":
		reg.FollowingLatest = stored
	case "hosting":
		reg.Hosting = stored
	}
	return SaveRegistry(site, reg)
}
