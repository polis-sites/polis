package server

import (
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/mode"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⭐ A start in a folder with no site says how to make one, instead of opening
// an app with nothing to show and no hint.
func TestAStartWithNoSiteSaysToRunPolisInit(t *testing.T) {
	s := &Server{DataDir: t.TempDir()}
	s.Initialize()
	hint := s.noSiteHint()
	if !strings.Contains(hint, "polis init") {
		t.Errorf("no-site hint = %q, want `polis init`", hint)
	}
}

func TestAStartOnASiteSaysNothingAboutInit(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{SiteTitle: "T", BaseURL: "http://localhost:8765"}); err != nil {
		t.Fatalf("site.Init: %v", err)
	}
	s := &Server{DataDir: dir}
	s.Initialize()
	if hint := s.noSiteHint(); hint != "" {
		t.Errorf("a configured site got the no-site hint: %q", hint)
	}
}

// ⭐ A remote server-signed instance makes its own site at first start, so it
// is never told to run polis init.
func TestARemoteServerSignedStartIsNotToldToRunInit(t *testing.T) {
	s := &Server{DataDir: t.TempDir(), Mode: mode.RemoteServerSigned}
	if hint := s.noSiteHint(); hint != "" {
		t.Errorf("a remote server-signed start got the no-site hint: %q", hint)
	}
}
