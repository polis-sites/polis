// SPDX-License-Identifier: Apache-2.0

package signing

import (
	"strings"
	"testing"
)

// Only a line that is exactly --- after trimming closes the block
// (docs/spec/frontmatter.md §1).
func TestSplitFrontmatterEndsWhereTheSpecSays(t *testing.T) {
	for name, c := range map[string]struct {
		in, block, rest string
		ok              bool
	}{
		"plain":           {"---\na: 1\n---\n\nbody\n", "a: 1", "\nbody\n", true},
		"four dashes":     {"---\na: 1\n----\nb: 2\n---\nbody", "a: 1|----|b: 2", "body", true},
		"dashes and text": {"---\na: 1\n--- x\nb: 2\n---\nbody", "a: 1|--- x|b: 2", "body", true},
		"trailing space":  {"---\na: 1\n--- \nbody", "a: 1", "body", true},
		"crlf":            {"---\r\na: 1\r\n---\r\nbody", "a: 1\r", "body", true},
		"empty block":     {"---\n---\nbody", "", "body", true},
		"never closed":    {"---\na: 1\nbody", "", "", false},
		"none":            {"a: 1\n---\nbody", "", "", false},
		"four to open":    {"----\na: 1\n---\nbody", "", "", false},
	} {
		block, rest, ok := SplitFrontmatter(c.in)
		if got := strings.Join(block, "|"); got != c.block || rest != c.rest || ok != c.ok {
			t.Errorf("%s: got %q, %q, %v; want %q, %q, %v", name, got, rest, ok, c.block, c.rest, c.ok)
		}
	}
}
