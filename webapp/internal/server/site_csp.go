// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/csp"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/webfont"
)

// siteOrigins is which third parties this site's public pages use, and so the
// only ones its security policy allows.
//
// ⭐ A v5 site's are its owner's choices (bundle.LoadThirdParty): never a font
// origin (its fonts are its own, or the reader's), polis.pub's widget unless it
// left it out (or the site has no discovery service and the owner did not set
// the widget on explicitly, as its pages then carry none), other polis.pub sites while its following page asks them for
// their latest post. ⚠️ A v3 or v4 site's pages load Google Fonts and the
// widget whatever the registry says (those shapes are unsupported and render as
// they always have), so they keep every origin.
func siteOrigins(site storage.Site, discoveryOff bool) csp.Origins {
	if !SiteOnV5(site) {
		return csp.AllOrigins
	}
	tp := bundle.LoadThirdParty(site)
	return csp.Origins{
		GoogleFonts:  tp.Fonts != bundle.FontsSystem && !ownFontsWritten(site),
		Widget:       tp.WidgetOn(discoveryOff),
		PolisNetwork: tp.FollowingLatest,
	}
}

// ownFontsWritten says whether a render has written the site's own fonts.
// ⚠️ TRANSITIONAL: a v5 site's pages named Google Fonts until the sites served
// their own, and a self-hosted server does not re-render on upgrade, so a site
// whose pages predate that (no fonts/fonts.css yet) keeps Google Fonts allowed
// until its next full render (`polis render`, or the next publish), rather
// than drawing in fallback fonts meanwhile.
func ownFontsWritten(site storage.Site) bool {
	ok, err := site.Store().Exists(context.Background(), webfont.StylesheetKey)
	return err == nil && ok
}

// sitePolicyMiddleware narrows the public pages' security policy to the
// origins the site uses. It runs inside securityHeadersMiddleware, which set
// the full policy; when a page is about to be written still carrying that one,
// it is replaced. A handler that set its own (the owner app's) keeps it.
//
// ⭐ Only an HTML (or not yet typed) response pays for reading the registry:
// the decision is made when the header is written, not per request.
//
// ⭐ Self-hosted only (instanceHandler): polis.pub's tenants are served by the
// hosted layer, whose policy is unchanged. ⚠️ A remote instance's static pages
// are served by its platform's routing, which carries csp.TenantContent and
// never reaches this server.
func (s *Server) sitePolicyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(&policyWriter{ResponseWriter: w, site: s.Site, discoveryOff: s.discoveryOff}, r)
	})
}

// policyWriter replaces the full public policy with the site's own as the
// response's header is written.
type policyWriter struct {
	http.ResponseWriter
	site         func() storage.Site
	discoveryOff bool
	wrote        bool
}

func (p *policyWriter) WriteHeader(code int) {
	if !p.wrote {
		p.wrote = true
		h := p.Header()
		ct := h.Get("Content-Type")
		if h.Get("Content-Security-Policy") == csp.TenantContent() && (ct == "" || strings.HasPrefix(ct, "text/html")) {
			h.Set("Content-Security-Policy", csp.TenantContentFor(siteOrigins(p.site(), p.discoveryOff)))
		}
	}
	p.ResponseWriter.WriteHeader(code)
}

func (p *policyWriter) Write(b []byte) (int, error) {
	if !p.wrote {
		p.WriteHeader(http.StatusOK)
	}
	return p.ResponseWriter.Write(b)
}

// Flush and Unwrap keep a streamed response streaming.
func (p *policyWriter) Flush() {
	if f, ok := p.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (p *policyWriter) Unwrap() http.ResponseWriter { return p.ResponseWriter }
