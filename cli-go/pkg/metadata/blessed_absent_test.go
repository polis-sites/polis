// SPDX-License-Identifier: AGPL-3.0-only

package metadata

import (
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Unblessing on a site that has never blessed anything is nothing to do, not
// a failure: there is no list for the comment to be in.
func TestUnblessWithNoBlessedListIsNothingToDo(t *testing.T) {
	site := storage.At(t.TempDir())
	if err := RemoveBlessedCommentSigned(site, "https://alice.example/comments/20261113/hi.md", nil); err != nil {
		t.Errorf("unbless with no list: %v", err)
	}
}
