// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

func TestInit_Basic(t *testing.T) {
	dir := t.TempDir()

	// Save and restore global state
	oldDataDir := dataDir
	oldJSON := jsonOutput
	defer func() {
		dataDir = oldDataDir
		jsonOutput = oldJSON
	}()
	dataDir = dir
	jsonOutput = false

	// Capture stdout
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	handleInit([]string{})

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	// Verify .well-known/polis was created
	wellKnownPath := filepath.Join(dir, ".well-known", "polis")
	if _, err := os.Stat(wellKnownPath); errors.Is(err, fs.ErrNotExist) {
		t.Error("Expected .well-known/polis to be created")
	}

	// Verify keys were created
	privKeyPath := filepath.Join(dir, ".polis", "keys", "id_ed25519")
	if _, err := os.Stat(privKeyPath); errors.Is(err, fs.ErrNotExist) {
		t.Error("Expected .polis/keys/id_ed25519 to be created")
	}

	// Verify "Next steps" output mentions polis register
	if !strings.Contains(output, "polis register") {
		t.Error("Expected 'Next steps' to mention 'polis register'")
	}
	if !strings.Contains(output, "Deploy your site") {
		t.Error("Expected 'Next steps' to mention deploying the site")
	}
}

func TestInit_NoRegisterFlag(t *testing.T) {
	// Verify --register is not a recognized flag by checking help output
	// The init handler uses flag.ExitOnError, so we verify it's not defined
	// by checking the help text doesn't include it
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	printUsage()

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	// Check --register does NOT appear in init section
	// Find the init section and verify --register is absent
	initIdx := strings.Index(output, "polis init [options]")
	if initIdx == -1 {
		t.Fatal("Expected to find 'polis init [options]' in help")
	}
	initSection := output[initIdx:]
	// Cut at next command section
	if nextCmd := strings.Index(initSection[1:], "\n  polis "); nextCmd > 0 {
		initSection = initSection[:nextCmd+1]
	}
	if strings.Contains(initSection, "--register") {
		t.Error("--register should NOT appear in init help section")
	}
}

// A new shell does not carry the export the quick start began with, so init
// records the address where every later command in the site directory reads
// it: .env, which the generated .gitignore keeps out of a git deploy.
func TestInitRecordsTheBaseURLInDotEnvForTheNextShell(t *testing.T) {
	oldDataDir, oldJSON, oldBase := dataDir, jsonOutput, baseURL
	defer func() { dataDir, jsonOutput, baseURL = oldDataDir, oldJSON, oldBase }()
	jsonOutput = false

	run := func(dir, base string) string {
		dataDir, baseURL = dir, base
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		handleInit([]string{"--license", "none"})
		w.Close()
		os.Stdout = old
		var buf bytes.Buffer
		buf.ReadFrom(r)
		return buf.String()
	}

	dir := t.TempDir()
	out := run(dir, "https://example.com")
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatalf(".env not written: %v", err)
	}
	if !strings.Contains(string(data), "POLIS_BASE_URL=https://example.com\n") {
		t.Errorf(".env = %q, want it to set POLIS_BASE_URL", data)
	}
	if fi, _ := os.Stat(filepath.Join(dir, ".env")); fi.Mode().Perm() != 0o600 {
		t.Errorf(".env mode = %v, want 0600", fi.Mode().Perm())
	}
	if strings.Contains(out, "Set POLIS_BASE_URL in .env file") {
		t.Errorf("init still tells the user to do what it just did:\n%s", out)
	}

	// An existing .env is the user's, and is left alone.
	mine := t.TempDir()
	if err := os.WriteFile(filepath.Join(mine, ".env"), []byte("POLIS_BASE_URL=https://mine.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(mine, "https://example.com")
	if data, _ := os.ReadFile(filepath.Join(mine, ".env")); string(data) != "POLIS_BASE_URL=https://mine.example\n" {
		t.Errorf("an existing .env was changed: %q", data)
	}

	// No address, nothing to record: the next step says to set one.
	none := t.TempDir()
	out = run(none, "")
	if _, err := os.Stat(filepath.Join(none, ".env")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("init wrote .env with no address to record (%v)", err)
	}
	if !strings.Contains(out, "POLIS_BASE_URL") {
		t.Errorf("with no address, init should say to set POLIS_BASE_URL:\n%s", out)
	}
}

// init names the discovery service the site will use, what registering sends
// and gives, polis.pub's widget, and how to turn each off, in one line, and
// asks nothing about it.
func TestInitSaysWhichDiscoveryServiceItUsesAndHowToRunWithout(t *testing.T) {
	oldDataDir, oldJSON, oldDS := dataDir, jsonOutput, discoveryURL
	defer func() { dataDir, jsonOutput, discoveryURL = oldDataDir, oldJSON, oldDS }()
	jsonOutput = false

	run := func(ds string) string {
		dataDir, discoveryURL = t.TempDir(), ds
		oldIn, oldOut := os.Stdin, os.Stdout
		// An empty stdin: a prompt would read EOF, and the test would see its text.
		in, _ := os.Open(os.DevNull)
		defer in.Close()
		r, w, _ := os.Pipe()
		os.Stdin, os.Stdout = in, w
		handleInit([]string{"--license", "none", "--author", "A"})
		w.Close()
		os.Stdin, os.Stdout = oldIn, oldOut
		var buf bytes.Buffer
		buf.ReadFrom(r)
		return buf.String()
	}
	// The message is one [i] line and its indented continuation lines, joined
	// with spaces, so each element of got is the whole message.
	lines := func(out string) []string {
		var got []string
		in := false
		for _, l := range strings.Split(out, "\n") {
			switch {
			case strings.Contains(l, "Discovery service"):
				got, in = append(got, l), true
			case in && strings.HasPrefix(l, "    "):
				got[len(got)-1] += " " + strings.TrimSpace(l)
			default:
				in = false
			}
		}
		return got
	}

	got := lines(run(DefaultDiscoveryServiceURL))
	if len(got) != 1 || !strings.Contains(got[0], DefaultDiscoveryServiceURL) || !strings.Contains(got[0], "DISCOVERY_SERVICE_URL=none") {
		t.Errorf("default DS: want one line naming %s and DISCOVERY_SERVICE_URL=none, got %q", DefaultDiscoveryServiceURL, got)
	}
	// That publishing sends nothing before polis register, what it sends and gives
	// after, that the pages load nothing from polis.pub, and how to turn the widget on.
	for _, want := range []string{"address", "public key", "each post", "comments reach you", "directory", "load nothing from polis.pub", "polis register offers to turn on", "polis site set widget on", "nothing until you run polis register"} {
		if len(got) == 1 && !strings.Contains(got[0], want) {
			t.Errorf("default DS: the line does not say %q: %q", want, got[0])
		}
	}
	got = lines(run("https://ds.example.org"))
	if len(got) != 1 || !strings.Contains(got[0], "https://ds.example.org") || !strings.Contains(got[0], "DISCOVERY_SERVICE_URL=none") {
		t.Errorf("configured DS: want one line naming it and DISCOVERY_SERVICE_URL=none, got %q", got)
	}
	got = lines(run(""))
	if len(got) != 1 || !strings.Contains(got[0], "none (DISCOVERY_SERVICE_URL=none)") || !strings.Contains(got[0], "no polis.pub widget") {
		t.Errorf("DS off: want one line saying the site runs without one, and without the widget, got %q", got)
	}
	for _, l := range got {
		if strings.Contains(l, "?") {
			t.Errorf("the discovery line asks a question: %q", l)
		}
	}
}

// A site the CLI's init makes starts with polis.pub's widget off, said in so
// many words in its registry, and its pages load nothing from polis.pub.
func TestInitStartsANewSiteWithTheWidgetOff(t *testing.T) {
	oldDataDir, oldJSON, oldDS := dataDir, jsonOutput, discoveryURL
	defer func() { dataDir, jsonOutput, discoveryURL = oldDataDir, oldJSON, oldDS }()
	dataDir, jsonOutput, discoveryURL = t.TempDir(), true, DefaultDiscoveryServiceURL

	oldOut := os.Stdout
	_, w, _ := os.Pipe()
	os.Stdout = w
	handleInit([]string{"--license", "none", "--author", "A"})
	w.Close()
	os.Stdout = oldOut

	reg, err := bundle.LoadRegistry(storage.At(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	if reg.Widget != "off" {
		t.Fatalf(`the new site's registry should say "widget": "off", got %q`, reg.Widget)
	}
	r, err := newCascadeRenderer(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dataDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "polis.pub/widget-") {
		t.Error("a new site's front page loads polis.pub's widget")
	}

	// The same site with no widget setting, as every site made before this
	// was, still loads it: absent means on.
	reg.Widget = ""
	if err := bundle.SaveRegistry(storage.At(dataDir), reg); err != nil {
		t.Fatal(err)
	}
	if r, err = newCascadeRenderer(dataDir); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	if page, err = os.ReadFile(filepath.Join(dataDir, "index.html")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "polis.pub/widget-") {
		t.Error("a site whose registry never chose should still load polis.pub's widget")
	}
}
