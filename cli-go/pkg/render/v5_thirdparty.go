// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"html"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/theme"
	"github.com/polis-sites/polis/cli-go/pkg/webfont"
)

// What a v5 page asks of anyone other than the site: its fonts (Google Fonts,
// unless the owner chose the site's own copy or the reader's system fonts),
// polis.pub's widget (unless the owner left it out), and, on the following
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

// v5FontsTags is the page head's fonts: Google's stylesheet (with its two
// preconnects, as every v5 page always carried them), the site's own, or
// nothing.
func (r *PageRenderer) v5FontsTags() string {
	switch r.v5ThirdParty().Fonts {
	case bundle.FontsSite:
		return `<link rel="stylesheet" href="/` + webfont.StylesheetKey + `?v=` + webfont.Version + `">`
	case bundle.FontsSystem:
		return ""
	}
	return `<link rel="preconnect" href="https://fonts.googleapis.com">` + "\n" +
		`<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>` + "\n" +
		`<link rel="stylesheet" href="` + html.EscapeString(theme.V5FontsHref(r.v5theme)) + `">`
}

// v5WidgetTag is the widget's script tag, carrying its integrity hash, or
// nothing when the owner left the widget out.
func (r *PageRenderer) v5WidgetTag() string {
	if !r.v5ThirdParty().Widget {
		return ""
	}
	return WidgetScriptTag()
}

// installV5Fonts writes the site's own copy of the fonts when it serves them
// itself. A site that does not keeps whatever it has (nothing names it).
func (r *PageRenderer) installV5Fonts() error {
	if r.v5ThirdParty().Fonts != bundle.FontsSite {
		return nil
	}
	return webfont.Install(r.config.Site)
}
