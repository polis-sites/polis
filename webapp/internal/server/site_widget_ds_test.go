// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
)

// A self-hosted instance with no discovery service (DISCOVERY_SERVICE_URL=none)
// renders its v5 pages without polis.pub's widget, and its pages' policy no
// longer allows polis.pub's script; the owner's explicit "on" brings both back.
func TestAnInstanceWithNoDiscoveryServiceRendersNoWidget(t *testing.T) {
	s := newConfiguredServer(t)
	if err := bundle.EnsureReferencePayload(s.Site(), "pub.polis.core"); err != nil {
		t.Fatal(err)
	}
	if err := bundle.SetActiveShapeName(s.Site(), V5ShapeName); err != nil {
		t.Fatal(err)
	}
	s.discoveryOff = true

	page := func() string {
		t.Helper()
		if err := s.RenderSite(); err != nil {
			t.Fatalf("RenderSite: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(s.DataDir, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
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

	if strings.Contains(page(), "polis.pub/widget-") {
		t.Error("with the discovery service off, the rendered page loads polis.pub's widget")
	}
	if got := policy(); strings.Contains(got, "script-src 'self' https://polis.pub") {
		t.Errorf("with the discovery service off, the policy still allows the widget: %s", got)
	}

	if err := bundle.SetThirdParty(s.Site(), "widget", "on"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page(), "polis.pub/widget-") {
		t.Error("the owner set the widget on explicitly, and the rendered page has none")
	}
	if got := policy(); !strings.Contains(got, "script-src 'self' https://polis.pub") {
		t.Errorf("the owner set the widget on explicitly, and the policy does not allow it: %s", got)
	}
}
