// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/csp"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// siteOrigins is which third parties this site's public pages use, and so the
// only ones its security policy allows.
//
// ⭐ A v5 site's are its owner's choices (bundle.LoadThirdParty): Google Fonts
// unless it serves its own fonts or the reader's, polis.pub's widget unless it
// left it out, other polis.pub sites while its following page asks them for
// their latest post. ⚠️ A v3 or v4 site's pages load Google Fonts and the
// widget whatever the registry says (those shapes are unsupported and render as
// they always have), so they keep every origin.
func siteOrigins(site storage.Site) csp.Origins {
	if !SiteOnV5(site) {
		return csp.AllOrigins
	}
	tp := bundle.LoadThirdParty(site)
	return csp.Origins{
		GoogleFonts:  tp.Fonts == bundle.FontsGoogle,
		Widget:       tp.Widget,
		PolisNetwork: tp.FollowingLatest,
	}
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
		next.ServeHTTP(&policyWriter{ResponseWriter: w, site: s.Site}, r)
	})
}

// policyWriter replaces the full public policy with the site's own as the
// response's header is written.
type policyWriter struct {
	http.ResponseWriter
	site  func() storage.Site
	wrote bool
}

func (p *policyWriter) WriteHeader(code int) {
	if !p.wrote {
		p.wrote = true
		h := p.Header()
		ct := h.Get("Content-Type")
		if h.Get("Content-Security-Policy") == csp.TenantContent() && (ct == "" || strings.HasPrefix(ct, "text/html")) {
			h.Set("Content-Security-Policy", csp.TenantContentFor(siteOrigins(p.site())))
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
