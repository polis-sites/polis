// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"strings"
	"testing"
)

// The name typed at `polis init` is taken as typed (spaces tidied); enter or a
// closed input gives none, and nothing is pre-filled.
func TestPromptForDisplayNameTakesOnlyWhatWasTyped(t *testing.T) {
	for in, want := range map[string]string{
		"Alice Liddell\n":       "Alice Liddell",
		"  Alice   Liddell  \n": "Alice Liddell",
		"\n":                    "",
		"":                      "",
	} {
		var out strings.Builder
		if got := PromptForDisplayName(strings.NewReader(in), &out); got != want {
			t.Errorf("typed %q: got %q, want %q", in, got, want)
		}
		if !strings.Contains(out.String(), "as readers will see it") {
			t.Errorf("the question was not asked: %q", out.String())
		}
	}
	long := strings.Repeat("a", 300) + "\n"
	if got := PromptForDisplayName(strings.NewReader(long), &strings.Builder{}); len(got) != maxDisplayNameLen {
		t.Errorf("a 300-character name gave %d characters, want %d", len(got), maxDisplayNameLen)
	}
}
