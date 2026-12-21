// SPDX-License-Identifier: AGPL-3.0-only

package version

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// --- Helpers ---

// writeFile creates a file with the given content inside dir.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	return path
}

// Minimal unified diff: change line "Hello" → "Hello World"
const sampleDiff = `--- a
+++ b
@@ -1 +1 @@
-Hello
+Hello World
`

// A realistic 3-version history file:
//
//	v1 (base, hash=aaa): full content "Alpha\n"
//	v2 (hash=bbb, parent=aaa): change to "Bravo\n"
//	v3 (hash=ccc, parent=bbb): change to "Bravo\nCharlie\n"
//
// The diffs are crafted to work with GNU patch for both forward and reverse application.
var threeVersionHistory = "# VERSION_FILE_FORMAT=1\n" +
	"# CANONICAL_FILE=post.md\n" +
	"# CURRENT_HASH=ccc\n" +
	"[VERSION aaa]\n" +
	"TIMESTAMP=2025-01-01T00:00:00Z\n" +
	"PARENT=none\n" +
	"FULL_CONTENT_START\n" +
	"Alpha\n" +
	"FULL_CONTENT_END\n" +
	"[VERSION bbb]\n" +
	"TIMESTAMP=2025-01-02T00:00:00Z\n" +
	"PARENT=aaa\n" +
	"DIFF_START\n" +
	"--- a\n" +
	"+++ b\n" +
	"@@ -1 +1 @@\n" +
	"-Alpha\n" +
	"+Bravo\n" +
	"\n" +
	"DIFF_END\n" +
	"[VERSION ccc]\n" +
	"TIMESTAMP=2025-01-03T00:00:00Z\n" +
	"PARENT=bbb\n" +
	"DIFF_START\n" +
	"--- a\n" +
	"+++ b\n" +
	"@@ -1 +1,2 @@\n" +
	" Bravo\n" +
	"+Charlie\n" +
	"\n" +
	"DIFF_END\n"

// --- GetVersionsFilePath ---

func TestGetVersionsFilePath(t *testing.T) {
	tests := []struct {
		canonical   string
		versionsDir string
		want        string
	}{
		{"posts/my-post.md", ".versions", "posts/.versions/my-post.md"},
		{"blog/2025/article.md", "_versions", "blog/2025/_versions/article.md"},
		{"root.md", ".versions", ".versions/root.md"},
	}
	for _, tt := range tests {
		got := GetVersionsFilePath(tt.canonical, tt.versionsDir)
		if got != tt.want {
			t.Errorf("GetVersionsFilePath(%q, %q) = %q, want %q", tt.canonical, tt.versionsDir, got, tt.want)
		}
	}
}

// --- ParseHistoryFile ---

func TestParseHistoryFile_Basic(t *testing.T) {
	tmp := t.TempDir()
	path := writeFile(t, tmp, "post.md", threeVersionHistory)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}

	if h.FormatVersion != "1" {
		t.Errorf("FormatVersion = %q, want %q", h.FormatVersion, "1")
	}
	if h.CanonicalFile != "post.md" {
		t.Errorf("CanonicalFile = %q, want %q", h.CanonicalFile, "post.md")
	}
	if h.CurrentHash != "ccc" {
		t.Errorf("CurrentHash = %q, want %q", h.CurrentHash, "ccc")
	}
	if len(h.Versions) != 3 {
		t.Fatalf("len(Versions) = %d, want 3", len(h.Versions))
	}

	// Base version
	v := h.Versions[0]
	if v.Hash != "aaa" {
		t.Errorf("v[0].Hash = %q, want %q", v.Hash, "aaa")
	}
	if v.Timestamp != "2025-01-01T00:00:00Z" {
		t.Errorf("v[0].Timestamp = %q", v.Timestamp)
	}
	if v.Parent != "none" {
		t.Errorf("v[0].Parent = %q, want %q", v.Parent, "none")
	}
	if v.FullContent != "Alpha" {
		t.Errorf("v[0].FullContent = %q, want %q", v.FullContent, "Alpha")
	}
	if v.Diff != "" {
		t.Errorf("v[0].Diff = %q, want empty", v.Diff)
	}

	// Second version (diff-based)
	v = h.Versions[1]
	if v.Hash != "bbb" {
		t.Errorf("v[1].Hash = %q, want %q", v.Hash, "bbb")
	}
	if v.Parent != "aaa" {
		t.Errorf("v[1].Parent = %q, want %q", v.Parent, "aaa")
	}
	if v.FullContent != "" {
		t.Errorf("v[1].FullContent = %q, want empty", v.FullContent)
	}
	if v.Diff == "" {
		t.Error("v[1].Diff is empty, want unified diff")
	}

	// Third version
	v = h.Versions[2]
	if v.Hash != "ccc" {
		t.Errorf("v[2].Hash = %q, want %q", v.Hash, "ccc")
	}
	if v.Parent != "bbb" {
		t.Errorf("v[2].Parent = %q, want %q", v.Parent, "bbb")
	}
}

func TestParseHistoryFile_SingleBaseVersion(t *testing.T) {
	content := `# VERSION_FILE_FORMAT=1
# CANONICAL_FILE=about.md
# CURRENT_HASH=abc123
[VERSION abc123]
TIMESTAMP=2025-06-15T12:00:00Z
PARENT=none
FULL_CONTENT_START
This is my about page.
It has multiple lines.
FULL_CONTENT_END
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "about.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}

	if len(h.Versions) != 1 {
		t.Fatalf("len(Versions) = %d, want 1", len(h.Versions))
	}
	if h.Versions[0].FullContent != "This is my about page.\nIt has multiple lines." {
		t.Errorf("FullContent = %q", h.Versions[0].FullContent)
	}
}

func TestParseHistoryFile_FileNotFound(t *testing.T) {
	_, err := ParseHistoryFile("/nonexistent/path/file")
	if err == nil {
		t.Error("Expected error for missing file, got nil")
	}
}

func TestParseHistoryFile_EmptyFile(t *testing.T) {
	tmp := t.TempDir()
	path := writeFile(t, tmp, "empty.md", "")

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if len(h.Versions) != 0 {
		t.Errorf("Expected 0 versions for empty file, got %d", len(h.Versions))
	}
	if h.FormatVersion != "" {
		t.Errorf("Expected empty FormatVersion, got %q", h.FormatVersion)
	}
}

func TestParseHistoryFile_NoHeaders(t *testing.T) {
	content := `[VERSION xyz]
TIMESTAMP=2025-01-01T00:00:00Z
PARENT=none
FULL_CONTENT_START
Some content
FULL_CONTENT_END
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "noheader.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if h.FormatVersion != "" {
		t.Errorf("FormatVersion = %q, want empty", h.FormatVersion)
	}
	if h.CanonicalFile != "" {
		t.Errorf("CanonicalFile = %q, want empty", h.CanonicalFile)
	}
	if len(h.Versions) != 1 {
		t.Fatalf("len(Versions) = %d, want 1", len(h.Versions))
	}
	if h.Versions[0].FullContent != "Some content" {
		t.Errorf("FullContent = %q, want %q", h.Versions[0].FullContent, "Some content")
	}
}

// --- GetVersion ---

func TestGetVersion(t *testing.T) {
	h := &HistoryFile{
		Versions: []VersionEntry{
			{Hash: "aaa", Timestamp: "t1"},
			{Hash: "bbb", Timestamp: "t2"},
			{Hash: "ccc", Timestamp: "t3"},
		},
	}

	v := h.GetVersion("bbb")
	if v == nil {
		t.Fatal("GetVersion returned nil for existing hash")
	}
	if v.Hash != "bbb" {
		t.Errorf("Hash = %q, want %q", v.Hash, "bbb")
	}

	v = h.GetVersion("nonexistent")
	if v != nil {
		t.Errorf("GetVersion returned non-nil for missing hash: %v", v)
	}
}

// --- extractBodyContent ---

func TestExtractBodyContent(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no frontmatter",
			input: "Just some content\nWith lines",
			want:  "Just some content\nWith lines",
		},
		{
			name:  "with frontmatter",
			input: "---\ntitle: Hello\ndate: 2025-01-01\n---\nBody here\nSecond line",
			want:  "Body here\nSecond line",
		},
		{
			name:  "frontmatter only",
			input: "---\ntitle: Hello\n---",
			want:  "",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "triple dash inside body",
			input: "---\ntitle: Test\n---\nLine one\n---\nLine three",
			want:  "Line one\n---\nLine three",
		},
		{
			name:  "no closing frontmatter delimiter",
			input: "---\ntitle: Hello\nno closing dash",
			want:  "",
		},
		{
			name:  "frontmatter with leading whitespace on dashes",
			input: "  ---  \ntitle: Test\n  ---  \nBody",
			want:  "Body",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractBodyContent(tt.input)
			if got != tt.want {
				t.Errorf("extractBodyContent(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- canonicalizeContent ---

func TestCanonicalizeContent(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "already canonical",
			input: "Hello\n",
			want:  "Hello\n",
		},
		{
			name:  "leading newlines stripped",
			input: "\n\n\nHello\n",
			want:  "Hello\n",
		},
		{
			name:  "trailing whitespace on lines stripped",
			input: "Hello   \nWorld\t\n",
			want:  "Hello\nWorld\n",
		},
		{
			name:  "trailing blank lines stripped",
			input: "Hello\n\n\n",
			want:  "Hello\n",
		},
		{
			name:  "no trailing newline added",
			input: "Hello",
			want:  "Hello\n",
		},
		{
			name:  "empty input",
			input: "",
			want:  "\n",
		},
		{
			name:  "only whitespace",
			input: "   \n\t\n  ",
			want:  "\n",
		},
		{
			name:  "combined leading/trailing/whitespace",
			input: "\n\nLine one  \nLine two\t\n\n\n",
			want:  "Line one\nLine two\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := canonicalizeContent(tt.input)
			if got != tt.want {
				t.Errorf("canonicalizeContent(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- applyForwardPatch ---

func TestApplyForwardPatch(t *testing.T) {
	content := "Hello\n"
	diff := `--- a
+++ b
@@ -1 +1 @@
-Hello
+Hello World
`
	got, err := applyForwardPatch(content, diff)
	if err != nil {
		t.Fatalf("applyForwardPatch failed: %v", err)
	}
	if got != "Hello World\n" {
		t.Errorf("applyForwardPatch = %q, want %q", got, "Hello World\n")
	}
}

func TestApplyForwardPatch_EmptyDiff(t *testing.T) {
	content := "unchanged\n"
	got, err := applyForwardPatch(content, "")
	if err != nil {
		t.Fatalf("applyForwardPatch failed: %v", err)
	}
	if got != content {
		t.Errorf("applyForwardPatch = %q, want %q", got, content)
	}
}

func TestApplyForwardPatch_AddLine(t *testing.T) {
	content := "Line one\n"
	diff := `--- a
+++ b
@@ -1 +1,2 @@
 Line one
+Line two
`
	got, err := applyForwardPatch(content, diff)
	if err != nil {
		t.Fatalf("applyForwardPatch failed: %v", err)
	}
	want := "Line one\nLine two\n"
	if got != want {
		t.Errorf("applyForwardPatch = %q, want %q", got, want)
	}
}

func TestApplyForwardPatch_RemoveLine(t *testing.T) {
	content := "Line one\nLine two\n"
	diff := `--- a
+++ b
@@ -1,2 +1 @@
 Line one
-Line two
`
	got, err := applyForwardPatch(content, diff)
	if err != nil {
		t.Fatalf("applyForwardPatch failed: %v", err)
	}
	want := "Line one\n"
	if got != want {
		t.Errorf("applyForwardPatch = %q, want %q", got, want)
	}
}

func TestApplyForwardPatch_InvalidDiff(t *testing.T) {
	content := "Hello\n"
	diff := "this is not a valid diff"
	_, err := applyForwardPatch(content, diff)
	if err == nil {
		t.Error("Expected error for invalid diff, got nil")
	}
}

// --- applyReversePatch ---

func TestApplyReversePatch(t *testing.T) {
	content := "Hello World\n"
	diff := `--- a
+++ b
@@ -1 +1 @@
-Hello
+Hello World
`
	got, err := applyReversePatch(content, diff)
	if err != nil {
		t.Fatalf("applyReversePatch failed: %v", err)
	}
	if got != "Hello\n" {
		t.Errorf("applyReversePatch = %q, want %q", got, "Hello\n")
	}
}

func TestApplyReversePatch_EmptyDiff(t *testing.T) {
	content := "unchanged\n"
	got, err := applyReversePatch(content, "")
	if err != nil {
		t.Fatalf("applyReversePatch failed: %v", err)
	}
	if got != content {
		t.Errorf("applyReversePatch = %q, want %q", got, content)
	}
}

func TestApplyReversePatch_RoundTrip(t *testing.T) {
	original := "Line one\nLine two\n"
	diff := `--- a
+++ b
@@ -1,2 +1,2 @@
-Line one
-Line two
+Line ONE
+Line TWO
`
	// Forward: original → modified
	modified, err := applyForwardPatch(original, diff)
	if err != nil {
		t.Fatalf("forward patch failed: %v", err)
	}
	// Reverse: modified → original
	restored, err := applyReversePatch(modified, diff)
	if err != nil {
		t.Fatalf("reverse patch failed: %v", err)
	}
	if restored != original {
		t.Errorf("round trip failed: got %q, want %q", restored, original)
	}
}

// --- ReconstructVersion (integration) ---

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// threeVersionHistory with each version's real hash, which ReconstructVersion
// checks what it rebuilds against.
var (
	hA, hB, hC  = sum("Alpha\n"), sum("Bravo\n"), sum("Bravo\nCharlie\n")
	realHistory = strings.NewReplacer(
		"=ccc\n", "="+hC+"\n", "[VERSION aaa]", "[VERSION "+hA+"]", "[VERSION bbb]", "[VERSION "+hB+"]",
		"[VERSION ccc]", "[VERSION "+hC+"]", "PARENT=aaa", "PARENT="+hA, "PARENT=bbb", "PARENT="+hB,
	).Replace(threeVersionHistory)
)

func TestReconstructVersion_BaseVersion(t *testing.T) {
	tmp := t.TempDir()

	// Current canonical content matches v3 (ccc): "Bravo\nCharlie\n"
	writeFile(t, tmp, "post.md", "Bravo\nCharlie\n")
	writeFile(t, tmp, ".versions/post.md", realHistory)

	content, err := ReconstructVersion(filepath.Join(tmp, "post.md"), hA, ".versions")
	if err != nil {
		t.Fatalf("ReconstructVersion failed: %v", err)
	}
	if content != "Alpha\n" {
		t.Errorf("ReconstructVersion(base) = %q, want %q", content, "Alpha\n")
	}
}

func TestReconstructVersion_MiddleVersion(t *testing.T) {
	tmp := t.TempDir()

	// Current canonical content matches v3 (ccc): "Bravo\nCharlie\n"
	writeFile(t, tmp, "post.md", "Bravo\nCharlie\n")
	writeFile(t, tmp, ".versions/post.md", realHistory)

	content, err := ReconstructVersion(filepath.Join(tmp, "post.md"), hB, ".versions")
	if err != nil {
		t.Fatalf("ReconstructVersion failed: %v", err)
	}
	if content != "Bravo\n" {
		t.Errorf("ReconstructVersion(middle) = %q, want %q", content, "Bravo\n")
	}
}

func TestReconstructVersion_CurrentVersion(t *testing.T) {
	tmp := t.TempDir()

	writeFile(t, tmp, "post.md", "Bravo\nCharlie\n")
	writeFile(t, tmp, ".versions/post.md", realHistory)

	content, err := ReconstructVersion(filepath.Join(tmp, "post.md"), hC, ".versions")
	if err != nil {
		t.Fatalf("ReconstructVersion failed: %v", err)
	}
	// Current hash = target, so no patches applied; should return the canonical content
	if content != "Bravo\nCharlie\n" {
		t.Errorf("ReconstructVersion(current) = %q, want %q", content, "Bravo\nCharlie\n")
	}
}

func TestReconstructVersion_NotFound(t *testing.T) {
	tmp := t.TempDir()

	writeFile(t, tmp, "post.md", "Bravo\nCharlie\n")
	writeFile(t, tmp, ".versions/post.md", realHistory)

	_, err := ReconstructVersion(filepath.Join(tmp, "post.md"), "nonexistent", ".versions")
	if err == nil {
		t.Error("Expected error for nonexistent version, got nil")
	}
}

func TestReconstructVersion_MissingVersionsFile(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, tmp, "post.md", "content\n")

	_, err := ReconstructVersion(filepath.Join(tmp, "post.md"), hA, ".versions")
	if err == nil {
		t.Error("Expected error for missing versions file, got nil")
	}
}

func TestReconstructVersion_WithFrontmatter(t *testing.T) {
	tmp := t.TempDir()

	// Canonical file has frontmatter; extractBodyContent should strip it
	canonicalContent := "---\ntitle: My Post\ndate: 2025-01-03\n---\nBravo\nCharlie\n"
	writeFile(t, tmp, "post.md", canonicalContent)
	writeFile(t, tmp, ".versions/post.md", realHistory)

	// Reconstruct v2 (bbb) - "Bravo"
	content, err := ReconstructVersion(filepath.Join(tmp, "post.md"), hB, ".versions")
	if err != nil {
		t.Fatalf("ReconstructVersion failed: %v", err)
	}
	if content != "Bravo\n" {
		t.Errorf("ReconstructVersion with frontmatter = %q, want %q", content, "Bravo\n")
	}
}

// ⛔ A version whose change was recorded empty (republished after editing the
// file in place, before the fix) has no text in the history: refused, never
// answered with another version's text.
func TestReconstructVersion_RefusesAVersionItDoesNotHold(t *testing.T) {
	tmp := t.TempDir()
	h1, h2, h3 := sum("one one\n"), sum("two two\n"), sum("three three\n")
	hist := "# VERSION_FILE_FORMAT=1.0\n# CANONICAL_FILE=post.md\n# CURRENT_HASH=sha256:" + h3 + "\n\n" +
		"[VERSION sha256:" + h1 + "]\nTIMESTAMP=t\nPARENT=none\nFULL_CONTENT_START\none one\nFULL_CONTENT_END\n\n" +
		"[VERSION sha256:" + h2 + "]\nTIMESTAMP=t\nPARENT=sha256:" + h1 + "\nDIFF_START\nDIFF_END\n\n" +
		"[VERSION sha256:" + h3 + "]\nTIMESTAMP=t\nPARENT=sha256:" + h2 + "\nDIFF_START\nDIFF_END\n\n"
	writeFile(t, tmp, "post.md", "---\ntitle: x\n---\nthree three\n")
	writeFile(t, tmp, ".versions/post.md", hist)
	if _, err := ReconstructVersion(filepath.Join(tmp, "post.md"), "sha256:"+h2, ".versions"); !errors.Is(err, ErrCannotReconstruct) {
		t.Errorf("the middle version: err = %v, want ErrCannotReconstruct", err)
	}
	if got, err := ReconstructVersion(filepath.Join(tmp, "post.md"), "sha256:"+h3, ".versions"); err != nil || got != "three three\n" {
		t.Errorf("the current version: %q, %v", got, err)
	}
	if got, err := ReconstructVersion(filepath.Join(tmp, "post.md"), "sha256:"+h1, ".versions"); err != nil || got != "one one\n" {
		t.Errorf("the base: %q, %v", got, err)
	}
}

// ⭐ Republishing after an in-place edit hands over the edited text as the old
// one. The change is recorded against the previous version's own text, rebuilt
// from the history; and where even that is impossible the new version is kept
// in full, so it and later ones can be rebuilt.
func TestAppendHistoryRecordsTheChangeFromThePreviousVersion(t *testing.T) {
	tmp := t.TempDir()
	site := storage.At(tmp)
	key := "post.md"
	vkey := VersionsKey(key, ".versions")
	v1, v2, v3 := "one one\n", "two two\n", "three three\n"
	if err := InitializeHistory(site, vkey, key, v1, sum(v1), "t1"); err != nil {
		t.Fatal(err)
	}
	// In place: the "old" body handed over is already the new text.
	if err := AppendHistory(site, vkey, key, sum(v1), sum(v2), "t2", v2, v2); err != nil {
		t.Fatal(err)
	}
	if err := AppendHistory(site, vkey, key, sum(v2), sum(v3), "t3", v3, v3); err != nil {
		t.Fatal(err)
	}
	writeFile(t, tmp, key, "---\ntitle: x\n---\n"+v3)
	for want, text := range map[string]string{sum(v1): v1, sum(v2): v2, sum(v3): v3} {
		if got, err := ReconstructVersion(filepath.Join(tmp, key), "sha256:"+want, ".versions"); err != nil || got != text {
			t.Errorf("version %q: got %q, %v", text, got, err)
		}
	}

	// A history that cannot give back the previous text: the new version is
	// stored in full, and the one after it is rebuilt from that.
	tmp2 := t.TempDir()
	site2 := storage.At(tmp2)
	broken := "# VERSION_FILE_FORMAT=1.0\n# CANONICAL_FILE=post.md\n# CURRENT_HASH=sha256:" + sum(v2) + "\n\n" +
		"[VERSION sha256:" + sum(v1) + "]\nTIMESTAMP=t\nPARENT=none\nFULL_CONTENT_START\none one\nFULL_CONTENT_END\n\n" +
		"[VERSION sha256:" + sum(v2) + "]\nTIMESTAMP=t\nPARENT=sha256:" + sum(v1) + "\nDIFF_START\nDIFF_END\n\n"
	writeFile(t, tmp2, ".versions/post.md", broken)
	v4 := "four four\n"
	if err := AppendHistory(site2, vkey, key, sum(v2), sum(v3), "t3", v3, v3); err != nil {
		t.Fatal(err)
	}
	if err := AppendHistory(site2, vkey, key, sum(v3), sum(v4), "t4", v4, v4); err != nil {
		t.Fatal(err)
	}
	writeFile(t, tmp2, key, "---\ntitle: x\n---\n"+v4)
	if got, err := ReconstructVersion(filepath.Join(tmp2, key), "sha256:"+sum(v3), ".versions"); err != nil || got != v3 {
		t.Errorf("the version stored in full: %q, %v", got, err)
	}
	if _, err := ReconstructVersion(filepath.Join(tmp2, key), "sha256:"+sum(v2), ".versions"); !errors.Is(err, ErrCannotReconstruct) {
		t.Errorf("the lost version: %v, want ErrCannotReconstruct", err)
	}
}

// --- reconstructForward ---

func TestReconstructForward_NoBaseVersion(t *testing.T) {
	h := &HistoryFile{
		Versions: []VersionEntry{
			{Hash: "bbb", Parent: "aaa", Diff: "some diff"},
		},
	}
	_, err := reconstructForward("bbb", h)
	if err == nil {
		t.Error("Expected error when no base version exists")
	}
}

func TestReconstructForward_NoPathToTarget(t *testing.T) {
	h := &HistoryFile{
		Versions: []VersionEntry{
			{Hash: "aaa", Parent: "none", FullContent: "Hello\n"},
			// zzz has no parent chain from aaa
		},
	}
	_, err := reconstructForward("zzz", h)
	if err == nil {
		t.Error("Expected error when no path to target")
	}
}

// --- ParseHistoryFile edge cases ---

func TestParseHistoryFile_VersionWithoutEndMarkers(t *testing.T) {
	// If DIFF_END or FULL_CONTENT_END is missing, content should still be captured
	// at the end of the file (the "save last version" logic)
	content := `# VERSION_FILE_FORMAT=1
# CURRENT_HASH=aaa
[VERSION aaa]
TIMESTAMP=2025-01-01T00:00:00Z
PARENT=none
FULL_CONTENT_START
Unterminated content here
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "test.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if len(h.Versions) != 1 {
		t.Fatalf("len(Versions) = %d, want 1", len(h.Versions))
	}
	if h.Versions[0].FullContent != "Unterminated content here" {
		t.Errorf("FullContent = %q, want %q", h.Versions[0].FullContent, "Unterminated content here")
	}
}

func TestParseHistoryFile_UnterminatedDiff(t *testing.T) {
	content := `# CURRENT_HASH=bbb
[VERSION bbb]
TIMESTAMP=2025-01-02T00:00:00Z
PARENT=aaa
DIFF_START
--- a
+++ b
@@ -1 +1 @@
-old
+new
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "test.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if len(h.Versions) != 1 {
		t.Fatalf("len(Versions) = %d, want 1", len(h.Versions))
	}
	if h.Versions[0].Diff == "" {
		t.Error("Expected non-empty diff for unterminated DIFF_START")
	}
}

func TestParseHistoryFile_MultipleVersionsLastUnterminated(t *testing.T) {
	content := `# CURRENT_HASH=bbb
[VERSION aaa]
TIMESTAMP=2025-01-01T00:00:00Z
PARENT=none
FULL_CONTENT_START
Base content
FULL_CONTENT_END
[VERSION bbb]
TIMESTAMP=2025-01-02T00:00:00Z
PARENT=aaa
DIFF_START
some diff data
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "test.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if len(h.Versions) != 2 {
		t.Fatalf("len(Versions) = %d, want 2", len(h.Versions))
	}
	if h.Versions[0].FullContent != "Base content" {
		t.Errorf("v[0].FullContent = %q", h.Versions[0].FullContent)
	}
	if h.Versions[1].Diff != "some diff data" {
		t.Errorf("v[1].Diff = %q", h.Versions[1].Diff)
	}
}

func TestParseHistoryFile_MultilineFullContent(t *testing.T) {
	content := `[VERSION abc]
TIMESTAMP=2025-01-01T00:00:00Z
PARENT=none
FULL_CONTENT_START
# Title

First paragraph.

Second paragraph with **bold**.

- List item one
- List item two
FULL_CONTENT_END
`
	tmp := t.TempDir()
	path := writeFile(t, tmp, "test.md", content)

	h, err := ParseHistoryFile(path)
	if err != nil {
		t.Fatalf("ParseHistoryFile failed: %v", err)
	}
	if len(h.Versions) != 1 {
		t.Fatalf("len(Versions) = %d, want 1", len(h.Versions))
	}

	want := "# Title\n\nFirst paragraph.\n\nSecond paragraph with **bold**.\n\n- List item one\n- List item two"
	if h.Versions[0].FullContent != want {
		t.Errorf("FullContent = %q, want %q", h.Versions[0].FullContent, want)
	}
}

// --- Integration: forward reconstruction with realistic patches ---

func TestReconstructForward_FullChain(t *testing.T) {
	// Build a realistic history and test forward reconstruction
	h := &HistoryFile{
		CurrentHash: "ccc",
		Versions: []VersionEntry{
			{
				Hash:        "aaa",
				Parent:      "none",
				FullContent: "Line one\n",
			},
			{
				Hash:   "bbb",
				Parent: "aaa",
				Diff: `--- a
+++ b
@@ -1 +1,2 @@
 Line one
+Line two
`,
			},
			{
				Hash:   "ccc",
				Parent: "bbb",
				Diff: `--- a
+++ b
@@ -1,2 +1,3 @@
 Line one
 Line two
+Line three
`,
			},
		},
	}

	// Forward reconstruct to v3
	content, err := reconstructForward("ccc", h)
	if err != nil {
		t.Fatalf("reconstructForward failed: %v", err)
	}
	want := "Line one\nLine two\nLine three\n"
	if content != want {
		t.Errorf("reconstructForward = %q, want %q", content, want)
	}

	// Forward reconstruct to v2
	content, err = reconstructForward("bbb", h)
	if err != nil {
		t.Fatalf("reconstructForward failed: %v", err)
	}
	want = "Line one\nLine two\n"
	if content != want {
		t.Errorf("reconstructForward = %q, want %q", content, want)
	}

	// Forward reconstruct to base
	content, err = reconstructForward("aaa", h)
	if err != nil {
		t.Fatalf("reconstructForward failed: %v", err)
	}
	want = "Line one\n"
	if content != want {
		t.Errorf("reconstructForward = %q, want %q", content, want)
	}
}
