// SPDX-License-Identifier: AGPL-3.0-only

package comment

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⛔ A COMMENT REPUBLISH WHOSE VERSION HISTORY CANNOT RECORD THE NEW VERSION
// IS AN ERROR, and the signed comment is still saved. A blessing pins the hash
// of the version that was blessed, so a version the history never recorded may
// never be reconstructable; the republish used to discard both history errors
// and say nothing.
func TestRepublishCommentReportsAVersionHistoryItCouldNotWrite(t *testing.T) {
	dataDir := t.TempDir()
	_, commentPath, origVersion := setupPublishedComment(t, dataDir, "Great post!")
	privKey := generateTestKey(t)

	// The history's directory cannot be made: a file stands where it goes.
	versionsDir := filepath.Join(dataDir, filepath.Dir(commentPath), ".versions")
	if err := os.RemoveAll(versionsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(versionsDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := RepublishComment(storage.At(dataDir), commentPath, "Edited body.", privKey, &DiscoveryConfig{})
	if !errors.Is(err, publish.ErrVersionHistory) {
		t.Fatalf("RepublishComment with an unwritable history: err = %v, want publish.ErrVersionHistory", err)
	}
	if result == nil {
		t.Fatal("RepublishComment returned no result with its history error; the comment was written")
	}
	if result.Version == origVersion {
		t.Fatalf("version did not change: %s", result.Version)
	}
	if !strings.Contains(err.Error(), commentPath) || !strings.Contains(err.Error(), result.Version) {
		t.Errorf("error %q does not name the comment %s and its new version %s", err, commentPath, result.Version)
	}

	// The signed comment is saved at its new version all the same.
	data, rerr := os.ReadFile(filepath.Join(dataDir, commentPath)) //nolint:gosec // G304: the test's own site
	if rerr != nil {
		t.Fatal(rerr)
	}
	fm := ParseFrontmatter(string(data))
	if fm["current-version"] != result.Version || fm["signature"] == "" {
		t.Errorf("comment on disk: current-version %q (want %q), signature %q", fm["current-version"], result.Version, fm["signature"])
	}
	if !strings.Contains(string(data), "Edited body.") {
		t.Error("the comment's new text was not saved")
	}
}
