// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/mode"
	"github.com/polis-sites/polis/cli-go/pkg/render"
)

// renderedSite is a v5 site rendered by a server in the given mode.
func renderedSite(t *testing.T, m mode.Mode) *Server {
	t.Helper()
	s := newConfiguredServer(t)
	if err := bundle.EnsureReferencePayload(s.Site(), "pub.polis.core"); err != nil {
		t.Fatal(err)
	}
	if err := bundle.SetActiveShapeName(s.Site(), "v5"); err != nil {
		t.Fatal(err)
	}
	s.Mode = m
	if err := s.RenderSite(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestASiteIsDrawnForTheServerThatPublishesIt(t *testing.T) {
	for m, files := range map[mode.Mode]bool{
		mode.Local: true, mode.RemoteClientSigned: false, mode.RemoteServerSigned: false, mode.Custodied: false,
	} {
		if got := render.SiteDrawnForFiles(renderedSite(t, m).Site()); got != files {
			t.Errorf("%s: drawn for plain files = %v, want %v", m, got, files)
		}
	}
}

// A site drawn on the owner's computer and then put on their own server is
// drawn again when the server starts, unless the owner said plain files.
func TestAServerRedrawsASiteDrawnForPlainFilesWhenItStarts(t *testing.T) {
	for _, tc := range []struct {
		choice   string
		mode     mode.Mode
		borrowed bool
		files    bool // still drawn for plain files afterwards
	}{
		{"auto", mode.RemoteServerSigned, false, false},
		{"auto", mode.RemoteClientSigned, false, false},
		{"static", mode.RemoteServerSigned, false, true},
		{"auto", mode.Local, false, true},
		{"auto", mode.RemoteClientSigned, true, true}, // --dev on a laptop
	} {
		s := renderedSite(t, mode.Local)
		if err := bundle.SetThirdParty(s.Site(), "hosting", tc.choice); err != nil {
			t.Fatal(err)
		}
		s.Mode, s.modeBorrowed = tc.mode, tc.borrowed
		s.drawForThisServer(t.Context())
		if got := render.SiteDrawnForFiles(s.Site()); got != tc.files {
			t.Errorf("%+v: drawn for plain files = %v", tc, got)
		}
		if got := bundle.HostingChoice(s.Site()); got != tc.choice {
			t.Errorf("%+v: the server changed the owner's choice to %q", tc, got)
		}
	}
}

// ⛔ A descriptor file left on a server's disk is never what it answers with.
func TestARunningServerNeverServesADescriptorFile(t *testing.T) {
	if "/"+render.CapabilitiesKey != CapabilitiesPath {
		t.Fatalf("a plain-files site keeps its descriptor at %s, a server answers at %s", render.CapabilitiesKey, CapabilitiesPath)
	}
	s := newConfiguredServer(t)
	s.Mode = mode.RemoteServerSigned
	p := filepath.Join(s.DataDir, "api", "capabilities")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	stale, _ := json.Marshal(capability.ForFiles(true))
	if err := os.WriteFile(p, stale, 0o644); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	SetupRoutes(mux, s)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", CapabilitiesPath, nil))
	var got capability.Set
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Assumed != nil || !got.AnswersPql || !got.HasPublicApi {
		t.Errorf("the server answered from the file: %s", w.Body)
	}
}
