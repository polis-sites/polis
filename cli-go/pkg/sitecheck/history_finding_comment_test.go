// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"context"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/version"
)

// ⛔ validate reports a COMMENT whose version history lost its current
// version, as it does a post's, naming the comment as what to republish. A
// blessing pins the version that was blessed, so a lost one matters more for a
// comment than for a post.
func TestValidateReportsACommentWhoseHistoryLostItsCurrentVersion(t *testing.T) {
	site := storage.At(t.TempDir())
	key := "content/pub.polis.core/comment/20260301/a-reply.md"
	vkey := version.VersionsKey(key, ".versions")
	first := "sha256:" + strings.Repeat("a", 64)
	second := "sha256:" + strings.Repeat("b", 64)
	if err := version.InitializeHistory(site, vkey, key, "Original reply.\n", strings.TrimPrefix(first, "sha256:"), "2026-03-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := version.AppendHistory(site, vkey, key, strings.TrimPrefix(first, "sha256:"), strings.TrimPrefix(second, "sha256:"), "2026-03-02T00:00:00Z", "Original reply.\n", "Edited reply.\n"); err != nil {
		t.Fatal(err)
	}
	if f := historyFinding(site.Store(), key, "comment"); f != "" {
		t.Fatalf("a whole comment history has a finding: %s", f)
	}

	// Cut the entry for the current version, as a lost write leaves it.
	data, err := site.Store().Get(context.Background(), vkey)
	if err != nil {
		t.Fatal(err)
	}
	cut := strings.Index(string(data), "[VERSION "+second+"]")
	if cut < 0 {
		t.Fatalf("no entry for %s:\n%s", second, data)
	}
	if err := site.Store().Put(context.Background(), vkey, data[:cut]); err != nil {
		t.Fatal(err)
	}
	f := historyFinding(site.Store(), key, "comment")
	if !strings.Contains(f, "holds no entry for it") || !strings.Contains(f, "republishing the comment") {
		t.Errorf("finding for a comment history with no entry for its current version = %q", f)
	}
}
