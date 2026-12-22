// SPDX-License-Identifier: AGPL-3.0-only

package version

import (
	"bufio"
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⭐ VERSION HISTORY RUNS NO PROGRAM. A stock Windows has no `diff` or
// `patch`; when history ran them, every edit there lost its version and the
// command still succeeded. With PATH empty, a post is published, edited,
// restored to an earlier version (extracted, then republished) and every
// version extracted again, both forward from the base and backward from the
// current file.
func TestVersionHistoryWorksWithNoDiffOrPatchOnPath(t *testing.T) {
	t.Setenv("PATH", "")
	if _, err := exec.LookPath("diff"); err == nil {
		t.Fatal("diff is still on PATH; the test proves nothing")
	}

	dir := t.TempDir()
	site := storage.At(dir)
	const canonical = "content/pub.polis.core/post/20261221/hedges.md"
	key := VersionsKey(canonical, ".versions")

	bodies := []string{
		"# Hedges\n\nOne.\nTwo.\nThree.\n",
		"# Hedgerows\n\nOne.\nTwo, and a half.\nThree.\nFour.\n",
		"# Hedgerows\n\nTwo, and a half.\nFour.\n",
	}
	// Restore: the first version, extracted and republished as the newest.
	write := func(body string) {
		t.Helper()
		writeFile(t, dir, canonical, "---\ntitle: Hedges\n---\n"+body)
	}
	hashes := []string{sum(bodies[0])}
	if err := InitializeHistory(site, key, canonical, bodies[0], hashes[0], "2026-12-21T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	write(bodies[0])
	record := func(prev, body string) {
		t.Helper()
		h := sum(body)
		if err := AppendHistory(site, key, canonical, hashes[len(hashes)-1], h, "2026-12-21T00:00:01Z", prev, body); err != nil {
			t.Fatalf("recording a version with no diff on PATH: %v", err)
		}
		hashes = append(hashes, h)
		write(body)
	}
	record(bodies[0], bodies[1])
	record(bodies[1], bodies[2])

	// Backward from the current file: the first version, through two undone
	// changes. (Read before the restore below, which records the first
	// version's text, and so its hash, a second time.)
	before, err := ParseHistoryFile(GetVersionsFilePath(filepath.Join(dir, canonical), ".versions"))
	if err != nil {
		t.Fatal(err)
	}
	if back, err := reconstructBackward(filepath.Join(dir, canonical), "sha256:"+hashes[0], before); err != nil || back != bodies[0] {
		t.Errorf("version 0 backward from the current file = %q, %v", back, err)
	}

	restored, err := ReconstructVersion(filepath.Join(dir, canonical), "sha256:"+hashes[0], ".versions")
	if err != nil {
		t.Fatalf("extracting the first version with no patch on PATH: %v", err)
	}
	if restored != bodies[0] {
		t.Fatalf("extracted %q, want %q", restored, bodies[0])
	}
	// Restoring an old version records it again, as a new version on top.
	if err := AppendHistory(site, key, canonical, hashes[2], hashes[0], "2026-12-21T00:00:02Z", bodies[2], restored); err != nil {
		t.Fatalf("recording the restored version: %v", err)
	}
	write(restored)

	h, err := ParseHistoryFile(GetVersionsFilePath(filepath.Join(dir, canonical), ".versions"))
	if err != nil {
		t.Fatal(err)
	}
	if h.CurrentHash != "sha256:"+hashes[0] || len(h.Versions) != 4 {
		t.Fatalf("history holds %d versions, current %s", len(h.Versions), h.CurrentHash)
	}
	for i, want := range bodies {
		got, err := ReconstructVersion(filepath.Join(dir, canonical), "sha256:"+hashes[i], ".versions")
		if err != nil {
			t.Fatalf("version %d: %v", i, err)
		}
		if got != want {
			t.Errorf("version %d = %q, want %q", i, got, want)
		}
		fwd, err := reconstructForward("sha256:"+hashes[i], h)
		if err != nil || fwd != want {
			t.Errorf("version %d forward from the base = %q, %v", i, fwd, err)
		}
	}
}

// texts is a varied set of texts: short and long, with and without a last
// newline, blank lines, repeated lines.
func texts(r *rand.Rand, n int) []string {
	words := []string{"alpha", "bravo", "", "charlie", "delta", "echo", "alpha", "  indented", "}", "-- dash", "+ plus", "@@ at"}
	out := []string{"", "one line", "one line\n", "a\nb\nc\n", "a\nb\nc"}
	for len(out) < n {
		var sb strings.Builder
		lines := r.Intn(60)
		for i := 0; i < lines; i++ {
			sb.WriteString(words[r.Intn(len(words))])
			if i < lines-1 || r.Intn(4) != 0 {
				sb.WriteByte('\n')
			}
		}
		out = append(out, sb.String())
	}
	return out
}

// mutate is s with a few lines changed, added and removed.
func mutate(r *rand.Rand, s string) string {
	lines := splitLines(s)
	for edits := 1 + r.Intn(5); edits > 0; edits-- {
		switch k := r.Intn(3); {
		case k == 0 && len(lines) > 0:
			i := r.Intn(len(lines))
			lines = append(lines[:i:i], lines[i+1:]...)
		case k == 1:
			i := r.Intn(len(lines) + 1)
			lines = append(lines[:i:i], append([]string{fmt.Sprintf("new %d\n", r.Intn(100))}, lines[i:]...)...)
		case len(lines) > 0:
			i := r.Intn(len(lines))
			lines[i] = fmt.Sprintf("changed %d\n", r.Intn(100))
		}
	}
	out := strings.Join(lines, "")
	if r.Intn(4) == 0 {
		out = strings.TrimSuffix(out, "\n")
	}
	return out
}

func TestUnifiedDiffAppliesBothWays(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, a := range texts(r, 300) {
		b := mutate(r, a)
		d := unifiedDiff(a, b)
		if a == b {
			if d != "" {
				t.Fatalf("a diff of a text with itself: %q", d)
			}
			continue
		}
		got, err := applyUnifiedDiff(a, d, false)
		if err != nil || got != b {
			t.Fatalf("forward:\nold %q\nnew %q\ndiff:\n%s\ngot %q, %v", a, b, d, got, err)
		}
		got, err = applyUnifiedDiff(b, d, true)
		if err != nil || got != a {
			t.Fatalf("reverse:\nold %q\nnew %q\ndiff:\n%s\ngot %q, %v", a, b, d, got, err)
		}
	}
}

// A long text rewritten end to end still diffs, within bounded memory.
func TestUnifiedDiffOfAWholeRewrite(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&a, "old line %d\n", i)
		fmt.Fprintf(&b, "new line %d\n", i)
	}
	d := unifiedDiff(a.String(), b.String())
	got, err := applyUnifiedDiff(a.String(), d, false)
	if err != nil || got != b.String() {
		t.Fatalf("a whole rewrite did not apply: %v", err)
	}
}

// ⛔ THE FORMAT IS SHARED WITH THE BASH CLI, which writes with `diff -u` and
// replays with `patch`. Where those tools exist, every diff written here is
// applied by the real `patch` both ways, and every diff the real `diff -u`
// writes is applied here both ways.
func TestDiffsMatchTheSystemTools(t *testing.T) {
	patchBin, perr := exec.LookPath("patch")
	diffBin, derr := exec.LookPath("diff")
	if perr != nil || derr != nil {
		t.Skip("no diff or patch on this machine")
	}
	dir := t.TempDir()
	put := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	r := rand.New(rand.NewSource(2))
	for n, a := range texts(r, 120) {
		b := mutate(r, a)
		if a == b {
			continue
		}
		oldF, newF := put("old", a), put("new", b)

		// Ours, applied by patch.
		ours := put("ours.diff", unifiedDiff(a, b))
		for _, rev := range []bool{false, true} {
			in, want := oldF, b
			args := []string{"-s", "-o", filepath.Join(dir, "out"), in, ours}
			if rev {
				in, want = newF, a
				args = []string{"-R", "-s", "-o", filepath.Join(dir, "out"), in, ours}
			}
			cmd := exec.Command(patchBin, args...) //nolint:gosec // G204: the test's own temp files
			if out, err := cmd.CombinedOutput(); err != nil {
				// Some patch builds refuse a change no diff can express to them: macOS's
				// BSD patch cannot reverse a hunk onto an empty file. That is the tool,
				// not our diff, if it refuses the system's own diff of the same change too.
				sys, _ := exec.Command(diffBin, "-u", oldF, newF).Output() //nolint:gosec // G204: the test's own temp files
				sysF := put("theirs.diff", string(sys))
				sysArgs := append(append([]string{}, args[:len(args)-1]...), sysF)
				if serr := exec.Command(patchBin, sysArgs...).Run(); serr != nil { //nolint:gosec // G204: the test's own temp files
					t.Logf("case %d: this patch refuses the change (reverse %v) from its own diff too; skipped", n, rev)
					continue
				}
				t.Fatalf("case %d: patch (reverse %v) refused our diff but took diff -u's: %v\n%s\ndiff:\n%s", n, rev, err, out, unifiedDiff(a, b))
			}
			got, _ := os.ReadFile(filepath.Join(dir, "out")) //nolint:gosec // G304: the test's own temp file
			if string(got) != want {
				t.Fatalf("case %d: patch (reverse %v) of our diff = %q, want %q", n, rev, got, want)
			}
		}

		// Theirs, applied here.
		out, _ := exec.Command(diffBin, "-u", oldF, newF).Output() //nolint:gosec // G204: the test's own temp files
		theirs := string(out)
		if got, err := applyUnifiedDiff(a, theirs, false); err != nil || got != b {
			t.Fatalf("case %d: diff -u's diff forward = %q, %v\n%s", n, got, err, theirs)
		}
		if got, err := applyUnifiedDiff(b, theirs, true); err != nil || got != a {
			t.Fatalf("case %d: diff -u's diff reverse = %q, %v\n%s", n, got, err, theirs)
		}
	}
}

// bashWrittenVersions reads every version hash a history file names, in order.
func bashWrittenVersions(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // G304: the test's own fixture
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := sc.Text(); strings.HasPrefix(l, "[VERSION ") {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(l, "[VERSION "), "]"))
		}
	}
	return out
}

// ⭐ A HISTORY THE BASH CLI WROTE IS READ HERE. testdata/bash-written is a
// post the bash CLI published and republished three times (changes in two
// places at once, a block deleted, a line with trailing spaces), with its
// .versions file as bash wrote it, `diff -u` headers included. Every version
// is extracted with no program on PATH.
func TestABashWrittenHistoryIsReadWithNoPatchOnPath(t *testing.T) {
	t.Setenv("PATH", "")
	dir := t.TempDir()
	for _, name := range []string{"hedges.md", ".versions/hedges.md"} {
		data, err := os.ReadFile(filepath.Join("testdata", "bash-written", name)) //nolint:gosec // G304: the test's own fixture
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, name, string(data))
	}
	canonical := filepath.Join(dir, "hedges.md")
	versions := bashWrittenVersions(t, GetVersionsFilePath(canonical, ".versions"))
	if len(versions) != 4 {
		t.Fatalf("the fixture names %d versions, want 4", len(versions))
	}
	h, err := ParseHistoryFile(GetVersionsFilePath(canonical, ".versions"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		got, err := ReconstructVersion(canonical, v, ".versions")
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if !matches(got, v) {
			t.Errorf("%s rebuilt to text of another hash", v)
		}
		// Forward from the base, too: every diff bash wrote is applied, not
		// only skipped because the current file already is the version.
		if fwd, err := reconstructForward(v, h); err != nil || !matches(fwd, v) {
			t.Errorf("%s forward from the base: %v", v, err)
		}
	}
}

// ⭐ A HISTORY WRITTEN HERE IS READ BY THE BASH CLI. Where bash, jq and patch
// exist, a history recorded by this package is handed to the bash CLI's
// `polis extract`, which must rebuild every version.
func TestAGoWrittenHistoryIsReadByTheBashCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the bash CLI does not run on Windows")
	}
	bashCLI, _ := filepath.Abs(filepath.Join("..", "..", "..", "cli-bash", "bin", "polis"))
	for _, tool := range []string{"bash", "jq", "patch"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s on this machine", tool)
		}
	}
	if _, err := os.Stat(bashCLI); err != nil {
		t.Skip("the bash CLI is not beside this module")
	}

	dir := t.TempDir()
	site := storage.At(dir)
	const canonical = "content/pub.polis.core/post/20261221/hedges.md"
	key := VersionsKey(canonical, ".versions")
	r := rand.New(rand.NewSource(3))
	var sb strings.Builder
	sb.WriteString("# Hedges\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&sb, "Line %d of the draft.\n", i)
	}
	body := sb.String()
	bodies := []string{body}
	if err := InitializeHistory(site, key, canonical, body, sum(body), "2026-12-21T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		next := canonicalizeContent(mutate(r, bodies[len(bodies)-1]))
		if next == bodies[len(bodies)-1] {
			continue
		}
		prev := bodies[len(bodies)-1]
		if err := AppendHistory(site, key, canonical, sum(prev), sum(next), "2026-12-21T00:00:01Z", prev, next); err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, next)
	}
	writeFile(t, dir, canonical, "---\ntitle: Hedges\n---\n"+bodies[len(bodies)-1])
	if raw, _ := site.Store().Get(context.Background(), key); strings.Count(string(raw), "FULL_CONTENT_START") > 1 {
		t.Fatalf("a version was stored in full, so no diff of ours would be read:\n%s", raw)
	}

	for i, want := range bodies {
		cmd := exec.Command("bash", bashCLI, "extract", canonical, "sha256:"+sum(want)) //nolint:gosec // G204: the repo's own bash CLI over the test's temp site
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "DISCOVERY_SERVICE_URL=none", "POLIS_BASE_URL=https://example.test")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("version %d: the bash CLI could not extract it: %v", i, err)
		}
		// The bash CLI says what it is doing on stdout before the text.
		got := string(out)
		if first, rest, ok := strings.Cut(got, "\n"); ok && strings.Contains(first, "Reconstructing version") {
			got = rest
		}
		if got != want {
			t.Errorf("version %d: the bash CLI extracted %q, want %q", i, got, want)
		}
	}
}
