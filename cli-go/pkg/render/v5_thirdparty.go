// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/theme"
	"github.com/polis-sites/polis/cli-go/pkg/webfont"
)

// What a v5 page asks of anyone other than the site: never its fonts (the
// site serves its own copy, pkg/webfont, or the owner chose the reader's
// system fonts), but polis.pub's widget (unless the owner left it out, or the site has no
// discovery service and the owner did not ask for it), and, on the following
// page, each followed site's latest post (unless the owner said not to). The
// owner's choices are in the registry (bundle.LoadThirdParty); a site that
// never chose renders as it always has.

// v5ThirdParty is the site's choices, read once per renderer.
func (r *PageRenderer) v5ThirdParty() bundle.ThirdParty {
	if r.thirdParty == nil {
		tp := bundle.LoadThirdParty(r.config.Site)
		r.thirdParty = &tp
	}
	return *r.thirdParty
}

// v5FontFamilies is the families the theme's pages draw in, which the site
// serves itself.
func (r *PageRenderer) v5FontFamilies() []string { return theme.V5FontFamilies(r.v5theme) }

// v5FontsTags is the page head's fonts: the site's own stylesheet, its
// address versioned by its bytes (so a theme naming other families is a new
// address), or nothing when the owner chose the reader's system fonts.
func (r *PageRenderer) v5FontsTags() string {
	if r.v5ThirdParty().Fonts == bundle.FontsSystem {
		return ""
	}
	css := webfont.Stylesheet(r.v5FontFamilies()...)
	return `<link rel="stylesheet" href="/` + webfont.StylesheetKey + `?v=` + webfont.StylesheetVersion(css) + `">`
}

// v5WidgetTag is the widget's script tag, carrying its integrity hash, or
// nothing when the owner left the widget out, or the site has no discovery
// service and the owner did not set the widget on explicitly.
func (r *PageRenderer) v5WidgetTag() string {
	if !r.v5ThirdParty().WidgetOn(r.config.DiscoveryOff) {
		return ""
	}
	return WidgetScriptTag()
}

// installV5Fonts writes the site's own copy of the families its theme draws
// in. A site on system fonts keeps whatever it has (nothing names it). ⚠️ It
// needs r.v5theme, so it runs after the theme is read.
func (r *PageRenderer) installV5Fonts() error {
	if r.v5ThirdParty().Fonts == bundle.FontsSystem {
		return nil
	}
	return webfont.Install(r.config.Site, r.v5FontFamilies()...)
}
