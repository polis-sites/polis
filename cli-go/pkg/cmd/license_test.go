// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"errors"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/site"
)

// `polis license none` must leave nothing behind.
//
// The command used to call site.WithdrawLicense and return, so robots.txt,
// rsl.xml and the terms page went on asserting terms the site no longer stated
// — published, machine-readable, and with nothing anywhere that would ever
// take them down. Vincent found it with one question: "polis license none will
// clean up all the necessary config/generated files correct?"
//
// The end state asserted here is the one that matters: after withdrawal the
// site is indistinguishable from one that never stated terms.
func TestCLIWithdrawalRemovesEveryProjection(t *testing.T) {
	dir, priv := setupUnpublishSite(t)
	if err := bundle.EnsureReferencePayload(storage.At(dir), "pub.polis.core"); err != nil {
		t.Fatalf("install reference payload: %v", err)
	}

	if stated, err := site.StateLicense(storage.At(dir), "reserved", "https://example.com", priv); err != nil || !stated {
		t.Fatalf("StateLicense: stated=%v err=%v", stated, err)
	}
	renderer, err := render.NewPageRenderer(render.PageConfig{Site: storage.At(dir), BaseURL: "https://example.com"})
	if err != nil {
		t.Fatalf("NewPageRenderer: %v", err)
	}
	if err := renderer.RenderLicenseSurfaces(); err != nil {
		t.Fatalf("RenderLicenseSurfaces: %v", err)
	}

	mount := site.LicenseMountDir(storage.At(dir))
	surfaces := []string{
		"robots.txt",
		"rsl.xml",
		filepath.Join(mount, "index.html"),
		filepath.Join(mount, "reserved-1.html"),
	}
	for _, rel := range surfaces {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("fixture: %s was never written — %v", rel, err)
		}
	}

	// Drive the real command, not the package underneath it.
	prevDataDir, prevJSON := dataDir, jsonOutput
	t.Cleanup(func() { dataDir, jsonOutput = prevDataDir, prevJSON })
	dataDir, jsonOutput = dir, false
	handleLicense([]string{"none"})

	for _, rel := range append(surfaces, mount) {
		if _, err := os.Stat(filepath.Join(dir, rel)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s survived `polis license none`", rel)
		}
	}
	if terms, err := site.SiteTerms(storage.At(dir)); err != nil || terms != nil {
		t.Errorf("after `polis license none` SiteTerms = %v, %v; want nil, nil", terms, err)
	}
	if p := site.LicensePointer(storage.At(dir)); p != "" {
		t.Errorf("licence pointer survived withdrawal: %q", p)
	}
}

// `polis license` renders what it changes: the v5 home page, about and the feed
// state the terms, and stop stating them, with no `polis render`.
func TestCLITermsReachTheV5PagesAndTheFeed(t *testing.T) {
	dir, _ := setupUnpublishSite(t)
	if err := bundle.EnsureReferencePayload(storage.At(dir), "pub.polis.core"); err != nil {
		t.Fatalf("install reference payload: %v", err)
	}
	if err := bundle.SetActiveShapeName(storage.At(dir), "v5"); err != nil {
		t.Fatal(err)
	}
	prevDataDir, prevJSON, prevBase := dataDir, jsonOutput, baseURL
	t.Cleanup(func() { dataDir, jsonOutput, baseURL = prevDataDir, prevJSON, prevBase })
	dataDir, jsonOutput, baseURL = dir, false, "https://example.com"
	for _, step := range []struct {
		profile string
		states  bool
	}{{"reserved", true}, {"none", false}} {
		handleLicense([]string{step.profile})
		for _, name := range []string{"index.html", "about.html", "feed.xml"} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("%s: %v", step.profile, err)
			}
			if got := strings.Contains(string(b), `rel="license"`); got != step.states {
				t.Errorf("polis license %s: %s states terms: %v, want %v", step.profile, name, got, step.states)
			}
		}
	}
}
