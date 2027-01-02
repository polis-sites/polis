// SPDX-License-Identifier: AGPL-3.0-only

package render

import "testing"

// Rendering reads a frontmatter block as the verifier does: only a line that is
// exactly --- ends it, and an indented line is never a field.
func TestAFrontmatterBlockEndsOnlyAtAnExactFence(t *testing.T) {
	src := "---\ntitle: \"Hello\"\nnote: a\n----\n--- x\n title: nested\n  date: nested\npublished: 2026-01-01T00:00:00Z\n---\n\nBody.\n\n---\n\nMore.\n"
	fm := parseFrontmatter(src)
	if fm["title"] != "Hello" || fm["published"] != "2026-01-01T00:00:00Z" {
		t.Errorf("fields = %v", fm)
	}
	if _, ok := fm["date"]; ok {
		t.Error("an indented key was read as a field")
	}
	if got := stripFrontmatter(src); got != "Body.\n\n---\n\nMore." {
		t.Errorf("body = %q", got)
	}
	unclosed := "---\ntitle: x\nBody."
	if got := stripFrontmatter(unclosed); got != unclosed || len(parseFrontmatter(unclosed)) != 0 {
		t.Errorf("an unclosed block was read as one: %q", got)
	}
}
