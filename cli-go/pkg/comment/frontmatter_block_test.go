// SPDX-License-Identifier: AGPL-3.0-only

package comment

import (
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// The writer's parser ends a frontmatter block where the signing base does, and
// an indented line is never a field of its own.
func TestFrontmatterBlockMatchesTheSigningBase(t *testing.T) {
	doc := "---\ntitle: One\n----\nlicense:\n title: nested\nsignature: SIG\n---\n\nThe body.\n"
	fm := ParseFrontmatter(doc)
	if fm["title"] != "One" {
		t.Errorf("title = %q: an indented key was read as a field", fm["title"])
	}
	if fm["signature"] != "SIG" {
		t.Errorf("signature = %q: the block ended at ----", fm["signature"])
	}
	if got := strings.TrimSpace(StripFrontmatter(doc)); got != "The body." {
		t.Errorf("body = %q", got)
	}
	// The signature the parser read is the line the signing base leaves out.
	if strings.Contains(signing.MarkdownSigningBase(doc, signing.TypePost), "SIG") {
		t.Error("the signing base kept the signature")
	}
}
