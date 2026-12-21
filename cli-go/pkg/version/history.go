// SPDX-License-Identifier: AGPL-3.0-only

// Package version provides version history parsing and reconstruction.
package version

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// VersionEntry represents a version in the history file.
type VersionEntry struct {
	Hash      string
	Timestamp string
	Parent    string
	// Path is the post's custom path at this version ("" for the system
	// default): a post that moves keeps every address it has had.
	Path string
	// MovedFrom is the source this version moved the post from ("" when it
	// did not move): the durable record a rebuilt index reads its earlier
	// paths from.
	MovedFrom   string
	FullContent string // Only for base version
	Diff        string // Only for non-base versions
}

// HistoryFile represents a parsed .versions file.
type HistoryFile struct {
	FormatVersion string
	CanonicalFile string
	CurrentHash   string
	Versions      []VersionEntry
}

// GetVersionsFilePath returns the path to the versions file for a given canonical file.
func GetVersionsFilePath(canonicalFile, versionsDir string) string {
	dir := filepath.Dir(canonicalFile)
	filename := filepath.Base(canonicalFile)
	return filepath.Join(dir, versionsDir, filename)
}

// ParseHistoryFile parses a versions file.
func ParseHistoryFile(path string) (*HistoryFile, error) {
	// NOT the storage interface: this STREAMS a versions file line by line, and a
	// version history grows without bound.
	file, err := os.Open(path) //nolint:gosec // G304: a versions file under the site, named by its post
	if err != nil {
		return nil, fmt.Errorf("failed to open versions file: %w", err)
	}
	defer file.Close()
	return parseHistory(file)
}

// parseHistory parses a versions file from r.
func parseHistory(r io.Reader) (*HistoryFile, error) {
	h := &HistoryFile{}
	var currentVersion *VersionEntry
	var inDiff, inFullContent bool
	var contentLines []string

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()

		// Parse header lines
		if strings.HasPrefix(line, "# VERSION_FILE_FORMAT=") {
			h.FormatVersion = strings.TrimPrefix(line, "# VERSION_FILE_FORMAT=")
			continue
		}
		if strings.HasPrefix(line, "# CANONICAL_FILE=") {
			h.CanonicalFile = strings.TrimPrefix(line, "# CANONICAL_FILE=")
			continue
		}
		if strings.HasPrefix(line, "# CURRENT_HASH=") {
			h.CurrentHash = strings.TrimPrefix(line, "# CURRENT_HASH=")
			continue
		}

		// Parse version headers
		if strings.HasPrefix(line, "[VERSION ") && strings.HasSuffix(line, "]") {
			// Save previous version if any
			if currentVersion != nil {
				if inDiff {
					currentVersion.Diff = strings.Join(contentLines, "\n")
				} else if inFullContent {
					currentVersion.FullContent = strings.Join(contentLines, "\n")
				}
				h.Versions = append(h.Versions, *currentVersion)
			}

			hash := strings.TrimSuffix(strings.TrimPrefix(line, "[VERSION "), "]")
			currentVersion = &VersionEntry{Hash: hash}
			inDiff = false
			inFullContent = false
			contentLines = nil
			continue
		}

		if currentVersion != nil {
			if strings.HasPrefix(line, "TIMESTAMP=") {
				currentVersion.Timestamp = strings.TrimPrefix(line, "TIMESTAMP=")
				continue
			}
			if strings.HasPrefix(line, "PATH=") && !inDiff && !inFullContent {
				currentVersion.Path = strings.TrimPrefix(line, "PATH=")
				continue
			}
			if strings.HasPrefix(line, "MOVED_FROM=") && !inDiff && !inFullContent {
				currentVersion.MovedFrom = strings.TrimPrefix(line, "MOVED_FROM=")
				continue
			}
			if strings.HasPrefix(line, "PARENT=") {
				currentVersion.Parent = strings.TrimPrefix(line, "PARENT=")
				continue
			}
			if line == "DIFF_START" {
				inDiff = true
				contentLines = nil
				continue
			}
			if line == "DIFF_END" {
				currentVersion.Diff = strings.Join(contentLines, "\n")
				inDiff = false
				continue
			}
			if line == "FULL_CONTENT_START" {
				inFullContent = true
				contentLines = nil
				continue
			}
			if line == "FULL_CONTENT_END" {
				currentVersion.FullContent = strings.Join(contentLines, "\n")
				inFullContent = false
				continue
			}
			if inDiff || inFullContent {
				contentLines = append(contentLines, line)
			}
		}
	}

	// Save last version
	if currentVersion != nil {
		if inDiff {
			currentVersion.Diff = strings.Join(contentLines, "\n")
		} else if inFullContent {
			currentVersion.FullContent = strings.Join(contentLines, "\n")
		}
		h.Versions = append(h.Versions, *currentVersion)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read versions file: %w", err)
	}

	return h, nil
}

// GetVersion retrieves a specific version entry by hash.
func (h *HistoryFile) GetVersion(hash string) *VersionEntry {
	for i := range h.Versions {
		if h.Versions[i].Hash == hash {
			return &h.Versions[i]
		}
	}
	return nil
}

// ErrVersionNotFound is a version the file's history does not record.
var ErrVersionNotFound = errors.New("version not found in history")

// ErrCannotReconstruct is a version the history names but whose text it does
// not hold: nothing rebuilt from it has that version's hash. (Versions
// republished by editing the file in place, before this was fixed, recorded
// an empty change, so their text was never kept.)
var ErrCannotReconstruct = errors.New("the version history does not hold this version's text")

// matches reports whether content is the text whose hash is "sha256:<hex>":
// hashed canonicalized, as publish hashes a body, or as it stands (content
// published before canonicalization, as the bash CLI also accepts).
func matches(content, hash string) bool {
	want := strings.TrimPrefix(hash, "sha256:")
	sum := sha256.Sum256([]byte(canonicalizeContent(content)))
	if hex.EncodeToString(sum[:]) == want {
		return true
	}
	sum = sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:]) == want
}

// ReconstructVersion reconstructs the content of a specific version.
//
// ⛔ It returns only text whose hash is the version's own: every way of
// rebuilding it is checked, and when none matches it fails with
// ErrCannotReconstruct rather than return something else.
func ReconstructVersion(canonicalFile, targetHash, versionsDir string) (string, error) {
	versionsPath := GetVersionsFilePath(canonicalFile, versionsDir)

	history, err := ParseHistoryFile(versionsPath)
	if err != nil {
		return "", err
	}
	if history.GetVersion(targetHash) == nil {
		return "", fmt.Errorf("%w: %s", ErrVersionNotFound, targetHash)
	}

	// From the nearest version stored in full, forward.
	if content, err := reconstructForward(targetHash, history); err == nil && matches(content, targetHash) {
		return content, nil
	}
	// From the current file, backward.
	if content, err := reconstructBackward(canonicalFile, targetHash, history); err == nil && matches(content, targetHash) {
		return content, nil
	}
	return "", fmt.Errorf("%w: %s", ErrCannotReconstruct, targetHash)
}

// reconstructBackward reconstructs by applying reverse patches from current.
func reconstructBackward(canonicalFile, targetHash string, history *HistoryFile) (string, error) {
	// Read current canonical file content (without frontmatter)
	data, err := storage.ReadAtPath(canonicalFile)
	if err != nil {
		return "", err
	}

	content := extractBodyContent(string(data))
	content = canonicalizeContent(content)

	// Walk backward through versions
	currentHash := history.CurrentHash
	for currentHash != targetHash {
		version := history.GetVersion(currentHash)
		if version == nil {
			return "", fmt.Errorf("version %s not found", currentHash)
		}

		if version.Parent == "none" || version.FullContent != "" {
			// A version stored in full carries no change to undo.
			return "", fmt.Errorf("reached a version stored in full without finding target")
		}

		// Apply reverse patch
		content, err = applyReversePatch(content, version.Diff)
		if err != nil {
			return "", err
		}

		currentHash = version.Parent
	}

	return content, nil
}

// reconstructForward rebuilds a version forward from the nearest version
// before it that is stored in full: the base (parent none), or one written in
// full because the change to it could not be recorded.
func reconstructForward(targetHash string, history *HistoryFile) (string, error) {
	var chain []*VersionEntry
	seen := map[string]bool{}
	for h := targetHash; ; {
		v := history.GetVersion(h)
		if v == nil {
			return "", fmt.Errorf("version %s not found", h)
		}
		if seen[h] {
			return "", fmt.Errorf("the history's parents loop at %s", h)
		}
		seen[h] = true
		chain = append(chain, v)
		if v.FullContent != "" || v.Parent == "none" {
			break
		}
		h = v.Parent
	}
	start := chain[len(chain)-1]
	if start.FullContent == "" && start.Parent == "none" && start.Diff != "" {
		return "", fmt.Errorf("no version stored in full before %s", targetHash)
	}
	// The text was recorded without its last newline; publish hashed it with one.
	content := canonicalizeContent(start.FullContent)
	for i := len(chain) - 2; i >= 0; i-- {
		var err error
		if content, err = applyForwardPatch(content, chain[i].Diff); err != nil {
			return "", err
		}
	}
	return content, nil
}

// applyReversePatch applies a unified diff in reverse.
func applyReversePatch(content, diff string) (string, error) {
	if diff == "" {
		return content, nil
	}
	// The history file's parser drops a diff's last newline; patch refuses a
	// hunk whose last line has none.
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}

	// Write content to temp file
	// NOT the storage interface: a temp file outside the site, for diff/patch.
	tempContent, err := os.CreateTemp("", "polis-content-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempContent.Name())

	if _, err := tempContent.WriteString(content); err != nil {
		_ = tempContent.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempContent.Close(); err != nil {
		return "", err
	}

	// Write diff to temp file
	tempDiff, err := os.CreateTemp("", "polis-diff-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempDiff.Name())

	if _, err := tempDiff.WriteString(diff); err != nil {
		_ = tempDiff.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempDiff.Close(); err != nil {
		return "", err
	}

	// Apply reverse patch
	tempOutput, err := os.CreateTemp("", "polis-output-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempOutput.Name())
	_ = tempOutput.Close() // empty: patch writes it by name

	cmd := exec.Command("patch", "-R", "-s", "-o", tempOutput.Name(), tempContent.Name(), tempDiff.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to apply reverse patch: %w", err)
	}

	result, err := storage.ReadAtPath(tempOutput.Name())
	if err != nil {
		return "", err
	}

	return string(result), nil
}

// applyForwardPatch applies a unified diff forward.
func applyForwardPatch(content, diff string) (string, error) {
	if diff == "" {
		return content, nil
	}
	// The history file's parser drops a diff's last newline; patch refuses a
	// hunk whose last line has none.
	if !strings.HasSuffix(diff, "\n") {
		diff += "\n"
	}

	// Write content to temp file
	// NOT the storage interface: a temp file outside the site, for diff/patch.
	tempContent, err := os.CreateTemp("", "polis-content-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempContent.Name())

	if _, err := tempContent.WriteString(content); err != nil {
		_ = tempContent.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempContent.Close(); err != nil {
		return "", err
	}

	// Write diff to temp file
	tempDiff, err := os.CreateTemp("", "polis-diff-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempDiff.Name())

	if _, err := tempDiff.WriteString(diff); err != nil {
		_ = tempDiff.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempDiff.Close(); err != nil {
		return "", err
	}

	// Apply forward patch
	tempOutput, err := os.CreateTemp("", "polis-output-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempOutput.Name())
	_ = tempOutput.Close() // empty: patch writes it by name

	cmd := exec.Command("patch", "-s", "-o", tempOutput.Name(), tempContent.Name(), tempDiff.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to apply forward patch: %w", err)
	}

	result, err := storage.ReadAtPath(tempOutput.Name())
	if err != nil {
		return "", err
	}

	return string(result), nil
}

// extractBodyContent extracts content without frontmatter.
func extractBodyContent(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return content
	}

	inFrontmatter := true
	dashCount := 1
	var bodyLines []string

	for i := 1; i < len(lines); i++ {
		if inFrontmatter && strings.TrimSpace(lines[i]) == "---" {
			dashCount++
			if dashCount == 2 {
				inFrontmatter = false
				continue
			}
		}
		if !inFrontmatter {
			bodyLines = append(bodyLines, lines[i])
		}
	}

	return strings.Join(bodyLines, "\n")
}

// canonicalizeContent normalizes content for consistent hashing.
func canonicalizeContent(content string) string {
	content = strings.TrimLeft(content, "\n")
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n") + "\n"
}

// VersionsKey returns the key of the versions side-car for a canonical file's
// key: the side-car sits in versionsDir beside the file, under its name.
//
// ⚠️ It is PUBLIC content, like the file it records: a .versions directory
// sits in content, not under .polis, so on a remote instance it lands in the
// public store with the post or comment it belongs to.
func VersionsKey(canonicalKey, versionsDir string) string {
	return path.Join(path.Dir(canonicalKey), versionsDir, path.Base(canonicalKey))
}

// InitializeHistory writes the initial version history side-car at versionsKey,
// recording the base (parent=none) version as full content. canonicalPath is the
// site-relative path stored in the header; body is the content without frontmatter;
// hash is the sha256 hex (no "sha256:" prefix); timestamp is RFC3339.
//
// This is content-type agnostic: posts and comments both call it with the
// side-car's key derived via VersionsKey(canonicalKey, ".versions").
//
// ⭐ The store creates the side-car's directory, at 0755: a .versions
// directory sits in content, not under .polis. On a filesystem the write lands
// in place, as it did when it was addressed by path.
func InitializeHistory(site storage.Site, versionsKey, canonicalPath, body, hash, timestamp string) error {
	return InitializeHistoryAt(site, versionsKey, canonicalPath, body, hash, timestamp, "")
}

// pathLine is a version entry's PATH line, "" for the system default. Readers
// match lines by prefix, so one that does not know PATH= skips it.
func pathLine(p string) string {
	if p == "" {
		return ""
	}
	return "PATH=" + p + "\n"
}

func movedLine(from string) string {
	if from == "" {
		return ""
	}
	return "MOVED_FROM=" + from + "\n"
}

// InitializeHistoryAt is InitializeHistory for a post with a custom path,
// recorded on the base version.
func InitializeHistoryAt(site storage.Site, versionsKey, canonicalPath, body, hash, timestamp, postPath string) error {
	if !site.Valid() {
		return fmt.Errorf("initialize version history: site handle is not usable")
	}
	content := fmt.Sprintf(`# VERSION_FILE_FORMAT=1.0
# CANONICAL_FILE=%s
# CURRENT_HASH=sha256:%s

[VERSION sha256:%s]
TIMESTAMP=%s
PARENT=none
%sFULL_CONTENT_START
%sFULL_CONTENT_END

`, canonicalPath, hash, hash, timestamp, pathLine(postPath), body)

	return site.Store().Put(context.Background(), versionsKey, []byte(content))
}

// AppendHistory appends a new version entry — a unified diff of newBody against
// oldBody — to the side-car at versionsKey and advances the CURRENT_HASH header.
// previousHash and newHash are sha256 hex (no prefix). If the side-car does not
// exist yet, it is created with a header (but no base version); callers that need
// the prior content to be reconstructable should InitializeHistory with the old
// content first (see comment republish lazy-init).
func AppendHistory(site storage.Site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody string) error {
	return AppendHistoryAt(site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody, "", "")
}

// AppendHistoryAt is AppendHistory for a post with a custom path, recorded on
// the new version.
// movedFrom is the source the post moved from at this version ("" if none).
func AppendHistoryAt(site storage.Site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody, postPath, movedFrom string) error {
	if !site.Valid() {
		return fmt.Errorf("append version history: site handle is not usable")
	}
	st := site.Store()
	ctx := context.Background()

	// ⭐ THREE ARMS, deliberately: genuinely absent, could-not-tell, and present.
	// This site made that distinction with os.Stat and errors.Is, and then with
	// PathAbsent; Stat through the store draws the same line, since its absence
	// is ErrNotFound and any other failure is "could not tell".
	_, statErr := st.Stat(ctx, versionsKey)
	switch {
	case errors.Is(statErr, storage.ErrNotFound):
		header := fmt.Sprintf(`# VERSION_FILE_FORMAT=1.0
# CANONICAL_FILE=%s
# CURRENT_HASH=sha256:%s

`, canonicalPath, newHash)
		if err := st.Put(ctx, versionsKey, []byte(header)); err != nil {
			return err
		}
	case statErr != nil:
		return statErr
	default:
		if err := updateCurrentHash(st, versionsKey, newHash); err != nil {
			return err
		}
	}

	// ⛔ The change is recorded against the PREVIOUS VERSION'S TEXT, which is not
	// always oldBody: `polis republish` after editing the file in place hands
	// over the edited text as the old one, and a diff of a text against itself
	// recorded an empty change, losing the version. So oldBody is used only when
	// it hashes to previousHash; else the previous text is rebuilt from this
	// history; and if neither is possible, the new version is stored in full,
	// so it and every later one can still be rebuilt.
	base, known := oldBody, previousHash == "" || matches(oldBody, "sha256:"+previousHash)
	if !known {
		if data, err := st.Get(ctx, versionsKey); err == nil {
			if h, err := parseHistory(bytes.NewReader(data)); err == nil {
				if prev, err := reconstructForward("sha256:"+previousHash, h); err == nil && matches(prev, "sha256:"+previousHash) {
					base, known = prev, true
				}
			}
		}
	}

	var body string
	if known {
		diffContent, err := computeUnifiedDiff(base, newBody)
		if err != nil {
			return fmt.Errorf("failed to compute diff: %w", err)
		}
		body = "DIFF_START\n" + diffContent + "DIFF_END\n"
	} else {
		body = "FULL_CONTENT_START\n" + newBody + "FULL_CONTENT_END\n"
	}

	entry := fmt.Sprintf(`[VERSION sha256:%s]
TIMESTAMP=%s
PARENT=sha256:%s
%s%s
`, newHash, timestamp, previousHash, pathLine(postPath)+movedLine(movedFrom), body)

	// ⭐ A version entry is appended to the side-car. The comment that stood
	// here argued against read-modify-write because it would turn "the kernel
	// appends" into "last writer wins".
	//
	// ⛔ But this file has the same two-writer shape as the public index:
	// updateCurrentHash below REWRITES IT WHOLE to change the CURRENT_HASH
	// header. So the kernel's append was never atomic against the other
	// writer, and the story was already last-writer-wins. ⭐⭐ Both now take
	// the same per-key lock, which is what actually makes it safe.
	return storage.Append(ctx, st, versionsKey, []byte(entry), storage.WithMode(0644))
}

// updateCurrentHash rewrites the CURRENT_HASH header line in a side-car file.
func updateCurrentHash(st storage.Store, versionsKey, newHash string) error {
	// ⛔ THE SAME LOCK AppendHistory TAKES. This replaces the whole side-car to
	// change one header line, so without it a concurrent append is clobbered —
	// losing a version entry, which is the record that makes an edit auditable.
	return storage.WithKeyLock(st, versionsKey, func() error {
		return updateCurrentHashLocked(st, versionsKey, newHash)
	})
}

func updateCurrentHashLocked(st storage.Store, versionsKey, newHash string) error {
	ctx := context.Background()
	content, err := st.Get(ctx, versionsKey)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "# CURRENT_HASH=") {
			lines[i] = "# CURRENT_HASH=sha256:" + newHash
			break
		}
	}

	return st.Put(ctx, versionsKey, []byte(strings.Join(lines, "\n")))
}

// computeUnifiedDiff computes a unified diff between old and new content via the
// system `diff -u`. Returns the diff output, or empty string if identical.
func computeUnifiedDiff(oldContent, newContent string) (string, error) {
	// NOT the storage interface: a temp file or directory outside the site.
	tmpDir, err := os.MkdirTemp("", "polis-diff-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}
	// NOT the storage interface: a temp DIRECTORY outside the site.
	defer os.RemoveAll(tmpDir)
	_ = os.Chmod(tmpDir, 0700) //nolint:gosec // G302: a directory: 0700 is owner-only; MkdirTemp already made it 0700; this only restates it

	oldFile, err := os.CreateTemp(tmpDir, "old-*.txt")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file for old content: %w", err)
	}
	defer oldFile.Close()

	newFile, err := os.CreateTemp(tmpDir, "new-*.txt")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file for new content: %w", err)
	}
	defer newFile.Close()

	if _, err := oldFile.WriteString(oldContent); err != nil {
		return "", fmt.Errorf("failed to write old content: %w", err)
	}
	if err := oldFile.Close(); err != nil {
		return "", fmt.Errorf("failed to close old content file: %w", err)
	}

	if _, err := newFile.WriteString(newContent); err != nil {
		return "", fmt.Errorf("failed to write new content: %w", err)
	}
	if err := newFile.Close(); err != nil {
		return "", fmt.Errorf("failed to close new content file: %w", err)
	}

	cmd := exec.Command("diff", "-u", oldFile.Name(), newFile.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	output, err := cmd.Output()

	// diff returns exit code 1 when files differ, which is expected.
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if exitErr.ExitCode() == 1 {
				return string(output), nil
			}
		}
		return "", fmt.Errorf("diff command failed: %w", err)
	}

	return string(output), nil
}

// MoveHistory moves a post's version history with the post (its path
// changed): the side-car is written at its new key, naming its new canonical
// file, and the old side-car removed. Absent history is not an error.
func MoveHistory(site storage.Site, oldVersionsKey, newVersionsKey, newCanonical string) error {
	if !site.Valid() {
		return fmt.Errorf("move version history: site handle is not usable")
	}
	st := site.Store()
	ctx := context.Background()
	data, err := st.Get(ctx, oldVersionsKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "# CANONICAL_FILE=") {
			lines[i] = "# CANONICAL_FILE=" + newCanonical
			break
		}
	}
	if err := st.Put(ctx, newVersionsKey, []byte(strings.Join(lines, "\n")), storage.WithMode(0644)); err != nil {
		return err
	}
	return st.Delete(ctx, oldVersionsKey, storage.IgnoreMissing())
}

// MovedFrom is every source the post at canonicalKey moved from, oldest
// first, read from its version history: what a rebuilt index lists as its
// earlier paths. Nil when it never moved or has no history.
func MovedFrom(site storage.Site, canonicalKey string) []string {
	data, err := site.Store().Get(context.Background(), VersionsKey(canonicalKey, ".versions"))
	if err != nil {
		return nil
	}
	var out []string
	inBody := false
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case line == "DIFF_START" || line == "FULL_CONTENT_START":
			inBody = true
		case line == "DIFF_END" || line == "FULL_CONTENT_END":
			inBody = false
		case !inBody && strings.HasPrefix(line, "MOVED_FROM="):
			out = append(out, strings.TrimPrefix(line, "MOVED_FROM="))
		}
	}
	return out
}
