// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var currentVersionLine = regexp.MustCompile(`(?m)^current-version: (sha256:[0-9a-f]{64})$`)

// ⭐ VERSION HISTORY NEEDS NO `diff` OR `patch`, and when it cannot record a
// version the command fails, and `polis validate` reports a history that lost
// one.
//
// A stock Windows has neither program. When history ran them, `polis
// republish` there printed a warning and exited 0, the history's header named
// the new version with no entry for it, `polis extract` could not find it,
// and `polis validate` said nothing was wrong.
func TestVersionHistoryEndToEndWithNoDiffOrPatch(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := filepath.Join(buildPolis(t), "polis")
	home, dir := t.TempDir(), t.TempDir()
	env := []string{"HOME=" + home, "PATH=", "POLIS_BASE_URL=https://alice.example", "DISCOVERY_SERVICE_URL=none"}
	run := func(args ...string) dsOffRun {
		t.Helper()
		return runPolisIn(t, bin, dir, env, args...)
	}
	mustRun := func(args ...string) dsOffRun {
		t.Helper()
		r := run(args...)
		if r.code != 0 {
			t.Fatalf("polis %v: exit %d\n%s\n%s", args, r.code, r.stdout, r.stderr)
		}
		return r
	}

	mustRun("init")
	if err := os.WriteFile(filepath.Join(dir, "hello.md"), []byte("# Hello\n\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun("post", "hello.md")
	posts, _ := filepath.Glob(filepath.Join(dir, "content", "pub.polis.core", "post", "*", "hello.md"))
	if len(posts) != 1 {
		t.Fatalf("polis post did not publish: %v", posts)
	}
	post := posts[0]
	rel, _ := filepath.Rel(dir, post)
	versionOf := func() string {
		t.Helper()
		data, err := os.ReadFile(post) //nolint:gosec // G304: the test's own site
		if err != nil {
			t.Fatal(err)
		}
		m := currentVersionLine.FindStringSubmatch(string(data))
		if m == nil {
			t.Fatalf("no current-version in\n%s", data)
		}
		return m[1]
	}
	first := versionOf()

	// Edit in place and republish, with nothing on PATH.
	edit := func(body string) {
		t.Helper()
		data, _ := os.ReadFile(post) //nolint:gosec // G304: the test's own site
		s := string(data)
		i := strings.Index(s, "\n---\n")
		if err := os.WriteFile(post, []byte(s[:i+5]+"\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	edit("# Hello\n\nworld, again\n")
	r := mustRun("republish", rel)
	if strings.Contains(r.stderr, "version history") {
		t.Errorf("polis republish warned about its version history:\n%s", r.stderr)
	}
	second := versionOf()

	for v, want := range map[string]string{first: "world\n", second: "world, again\n"} {
		out := mustRun("extract", rel, v).stdout
		if !strings.HasSuffix(out, want) {
			t.Errorf("polis extract %s = %q, want text ending %q", v, out, want)
		}
	}
	if r := run("validate"); r.code != 0 {
		t.Fatalf("polis validate on a whole history: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}

	// A history that lost its current version: validate reports it.
	versions := filepath.Join(filepath.Dir(post), ".versions", "hello.md")
	data, err := os.ReadFile(versions) //nolint:gosec // G304: the test's own site
	if err != nil {
		t.Fatal(err)
	}
	cut := strings.Index(string(data), "[VERSION "+second+"]")
	if cut < 0 {
		t.Fatalf("no entry for %s:\n%s", second, data)
	}
	if err := os.WriteFile(versions, data[:cut], 0o600); err != nil {
		t.Fatal(err)
	}
	r = run("validate")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "names "+second+" as the current version but holds no entry for it") {
		t.Errorf("polis validate on a history with no entry for its current version: exit %d, want a failure naming it\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if err := os.WriteFile(versions, data, 0o600); err != nil {
		t.Fatal(err)
	}

	// A history that cannot be written: the republish fails, saying so.
	versionsDir := filepath.Dir(versions)
	if err := os.RemoveAll(versionsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(versionsDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	edit("# Hello\n\nworld, a third time\n")
	r = run("republish", rel)
	if r.code == 0 {
		t.Errorf("polis republish whose version history could not be written exited 0\n%s\n%s", r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "version history could not record this version") {
		t.Errorf("polis republish did not say its version history failed; stderr:\n%s", r.stderr)
	}
}
