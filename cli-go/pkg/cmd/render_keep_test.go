// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// polis render replaces an edited shipped file with polis's copy; the edit is
// kept first, privately, and nothing is kept when nothing differs.
func TestRenderKeepsAnEditedShippedFileBeforeReplacingIt(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://alice.example", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	if kept, _, err := keepDriftedPayload(dir, time.Now()); err != nil || len(kept) != 0 {
		t.Fatalf("fresh site: kept %v, %v", kept, err)
	}

	rel := filepath.Join(".polis", "bundles", "pub.polis.core", "themes", "vice", "vice.css")
	edited := []byte("/* my edit */\n")
	if err := os.WriteFile(filepath.Join(dir, rel), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	kept, keptDir, err := keepDriftedPayload(dir, time.Date(2026, 11, 15, 1, 2, 3, 0, time.UTC))
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %v, %v", kept, err)
	}
	copyPath := filepath.Join(dir, filepath.FromSlash(keptDir), rel)
	got, err := os.ReadFile(copyPath)
	if err != nil || !bytes.Equal(got, edited) {
		t.Fatalf("kept copy: %v %q", err, got)
	}
	if info, _ := os.Stat(copyPath); info.Mode().Perm() != 0o600 {
		t.Errorf("kept copy mode %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Join(dir, filepath.FromSlash(keptDir))); info.Mode().Perm() != 0o700 {
		t.Errorf("kept dir mode %v", info.Mode().Perm())
	}
}

// A polis older than the one that installed a site's shapes and themes leaves
// the installed files and the registry exactly as they are.
func TestRenderByAnOlderPolisLeavesNewerShapesAlone(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://alice.example", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	reg, err := bundle.LoadRegistry(storage.At(dir))
	if err != nil {
		t.Fatal(err)
	}
	const shape = "v5"
	versions := reg.FindInstalledBundle("pub.polis.core").ShapeVersions
	if versions[shape] == "" {
		t.Fatalf("no recorded version for %s: %v", shape, versions)
	}
	versions[shape] = "999.0.0"
	if err := bundle.SaveRegistry(storage.At(dir), reg); err != nil {
		t.Fatal(err)
	}
	css := filepath.Join(dir, ".polis", "bundles", "pub.polis.core", "themes", "vice", "vice.css")
	if err := os.WriteFile(css, []byte("/* from a newer polis */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	regPath := filepath.Join(dir, filepath.FromSlash(bundle.RegistryKey))
	before, _ := os.ReadFile(regPath)

	newer, kept, _, err := refreshPayload(dir, time.Now())
	if err != nil || len(newer) != 1 || len(kept) != 0 {
		t.Fatalf("newer %v, kept %v, %v; want the one newer shape and nothing kept", newer, kept, err)
	}
	if got, _ := os.ReadFile(css); string(got) != "/* from a newer polis */\n" {
		t.Error("an installed file was replaced by an older polis's copy")
	}
	if after, _ := os.ReadFile(regPath); !bytes.Equal(before, after) {
		t.Error("the registry changed")
	}

	// The same site, recorded at an older version, is refreshed as before.
	versions[shape] = "0.0.1"
	if err := bundle.SaveRegistry(storage.At(dir), reg); err != nil {
		t.Fatal(err)
	}
	if newer, kept, _, err = refreshPayload(dir, time.Now()); err != nil || len(newer) != 0 || len(kept) != 1 {
		t.Fatalf("older record: newer %v, kept %v, %v", newer, kept, err)
	}
	if got, _ := os.ReadFile(css); string(got) == "/* from a newer polis */\n" {
		t.Error("an older installed payload was not refreshed")
	}
}
