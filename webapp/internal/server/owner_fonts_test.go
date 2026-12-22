// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/csp"
	"github.com/polis-sites/polis/cli-go/pkg/webfont"
	"github.com/polis-sites/polis/webapp/internal/webui"
)

// ⭐ The owner app's fonts are the instance's own: its page names no third
// party, its policy allows none for styles or fonts, and every font file its
// stylesheet names is served from /_/v5/fonts/.
func TestTheOwnerAppsFontsAreServedByTheInstance(t *testing.T) {
	webFS, err := fs.Sub(webui.Assets, "www")
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		ServeV5Owner(w, httptest.NewRequest(http.MethodGet, path, nil), webFS)
		return w
	}
	shell := get("/_/")
	page := shell.Body.String()
	for _, third := range []string{"googleapis", "gstatic", "https://"} {
		if strings.Contains(stripComments(page), third) {
			t.Errorf("the owner app's page names %s", third)
		}
	}
	policy := shell.Header().Get("Content-Security-Policy")
	for _, directive := range []string{"style-src 'self' 'unsafe-inline';", "font-src 'self' data:;"} {
		if !strings.Contains(policy, directive) {
			t.Errorf("the owner app's policy lacks %q: %s", directive, policy)
		}
	}
	if strings.Contains(policy, "googleapis") || strings.Contains(policy, "gstatic") {
		t.Errorf("the owner app's policy still allows Google Fonts: %s", policy)
	}

	m := regexp.MustCompile(`<link rel="stylesheet" href="(` + regexp.QuoteMeta(V5OwnerFontsPrefix) + `fonts\.css\?v=[0-9a-f]+)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("the owner app's page does not load its own fonts.css")
	}
	css := get(m[1])
	if css.Code != http.StatusOK || !strings.HasPrefix(css.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("GET %s = %d %s", m[1], css.Code, css.Header().Get("Content-Type"))
	}
	families := map[string]bool{}
	for _, f := range regexp.MustCompile(`font-family: '([^']+)'`).FindAllStringSubmatch(css.Body.String(), -1) {
		families[f[1]] = true
	}
	if !families["Inter"] || !families["Newsreader"] || families["JetBrains Mono"] {
		t.Errorf("the app's fonts.css declares %v, want Inter and Newsreader as before", families)
	}
	urls := regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(css.Body.String(), -1)
	if len(urls) == 0 {
		t.Fatal("the app's fonts.css names no file")
	}
	for _, u := range urls {
		if !strings.HasPrefix(u[1], V5OwnerFontsPrefix) {
			t.Errorf("fonts.css names %s, outside the app's own fonts", u[1])
			continue
		}
		w := get(u[1])
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "font/woff2" || w.Body.Len() < 1000 {
			t.Errorf("GET %s = %d %s (%d bytes)", u[1], w.Code, w.Header().Get("Content-Type"), w.Body.Len())
		}
	}
	// The licences travel with the fonts; nothing else is served there.
	if w := get(V5OwnerFontsPrefix + "OFL-Inter.txt"); w.Code != http.StatusOK {
		t.Errorf("the Inter licence = %d", w.Code)
	}
	for _, p := range []string{"nope.woff2", "../index.html", "notes.txt", "frame.js"} {
		if w := get(V5OwnerFontsPrefix + p); w.Code != http.StatusNotFound {
			t.Errorf("GET %s%s = %d, want 404", V5OwnerFontsPrefix, p, w.Code)
		}
	}
	// ⛔ The site's own fonts.css is unchanged by the app's variant.
	if !strings.Contains(webfont.Stylesheet(), "url(/fonts/inter-latin.woff2) format('woff2')") {
		t.Error("the site's fonts.css changed its file addresses")
	}
}

func stripComments(page string) string {
	return regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(page, "")
}

// ⭐ The self-hosted server's policy for a public page allows a widget origin
// only when the site uses it, and a v5 site no font origin at all (its fonts
// are its own): a v5 site that leaves the widget out is allowed neither Google
// nor polis.pub, and each choice brings back exactly its own origins.
func TestTheSelfHostedPolicyAllowsOnlyTheOriginsTheSiteUses(t *testing.T) {
	s := newConfiguredServer(t)
	if err := bundle.SetActiveShapeName(s.Site(), V5ShapeName); err != nil {
		t.Fatal(err)
	}
	h := securityHeadersMiddleware(s.instanceHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>page</html>"))
	})))
	policy := func() string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/posts/x.html", nil))
		return w.Header().Get("Content-Security-Policy")
	}
	set := func(name, value string) {
		t.Helper()
		if err := bundle.SetThirdParty(s.Site(), name, value); err != nil {
			t.Fatal(err)
		}
	}

	// ⚠️ Until a render has written the site's own fonts its pages still name
	// Google's (rendered before the sites served their own), so Google stays
	// allowed; once written, no Google host.
	if got := policy(); !strings.Contains(got, "https://fonts.gstatic.com") {
		t.Errorf("a v5 site whose pages predate its own fonts: %s, want Google Fonts still allowed", got)
	}
	if err := webfont.Install(s.Site(), webfont.SiteFamilies("Inter", "Newsreader")...); err != nil {
		t.Fatal(err)
	}
	if got := policy(); got != csp.TenantContent() || strings.Contains(got, "googleapis") || strings.Contains(got, "gstatic") {
		t.Errorf("a v5 site that never chose: %s, want the default policy, naming no Google host", got)
	}
	set("fonts", bundle.FontsSite)
	set("widget", "off")
	set("following-latest", "off")
	if got := policy(); got != csp.TenantContentFor(csp.Origins{}) || strings.Contains(got, "googleapis") || strings.Contains(got, "polis.pub") {
		t.Errorf("a site using no third party: %s", got)
	}
	set("fonts", bundle.FontsSystem)
	set("widget", "on")
	if got := policy(); strings.Contains(got, "googleapis") || !strings.Contains(got, "script-src 'self' https://polis.pub") {
		t.Errorf("the widget alone: %s", got)
	}

	// A JSON answer and the owner app's own policy are not rewritten.
	w := httptest.NewRecorder()
	securityHeadersMiddleware(s.instanceHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", CSPAdminSPA("n"))
		w.WriteHeader(http.StatusOK)
	}))).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/_/", nil))
	if got := w.Header().Get("Content-Security-Policy"); got != CSPAdminSPA("n") {
		t.Errorf("the owner app's policy was rewritten: %s", got)
	}

	// ⚠️ A v3 or v4 site's pages load Google Fonts and the widget whatever the
	// registry says (their templates are unchanged), so it keeps every origin.
	if err := bundle.SetActiveShapeName(s.Site(), "pub.polis.shapes.v4"); err != nil {
		t.Fatal(err)
	}
	set("fonts", bundle.FontsSite)
	set("widget", "off")
	if got := policy(); got != csp.TenantContentFor(csp.AllOrigins) {
		t.Errorf("a v4 site: %s, want every origin", got)
	}
}
