// SPDX-License-Identifier: AGPL-3.0-only

package comment

import (
	"errors"
	"testing"
	"time"
)

// ⭐ A comment only ever points at a signed source: page-derived addresses are
// converted, and anything else is refused.
func TestACommentRepliesToTheSignedSource(t *testing.T) {
	for in, want := range map[string]string{
		"https://d.polis.pub/content/pub.polis.core/post/20261129/a.md":      "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/posts/20261129/a.html":                          "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/posts/20261129/a.md":                            "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/writing/boogie-woogier":                         "https://d.polis.pub/content/pub.polis.core/post/writing/boogie-woogier.md",
		"https://d.polis.pub/comments/20261129/c.md":                         "https://d.polis.pub/content/pub.polis.core/comment/20261129/c.md",
		"https://d.polis.pub/content/pub.polis.core/comment/20261129/c.html": "https://d.polis.pub/content/pub.polis.core/comment/20261129/c.md",
		"https://d.polis.pub/posts/20261129/café-notes.html":                 "https://d.polis.pub/content/pub.polis.core/post/20261129/café-notes.md",
		"https://d.polis.pub/posts/20261129/caf%C3%A9-notes.html":            "https://d.polis.pub/content/pub.polis.core/post/20261129/café-notes.md",
		"": "",
	} {
		got, err := SourceAddress(in)
		if err != nil || got != want {
			t.Errorf("SourceAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"https://d.polis.pub/", "https://d.polis.pub/about", "ftp://d.polis.pub/posts/1/a.md", "not a url", "https://d.polis.pub/_/write"} {
		if _, err := SourceAddress(bad); !errors.Is(err, ErrNotASource) {
			t.Errorf("SourceAddress(%q) accepted", bad)
		}
	}
}

func TestACommentSourceIsAPlainPath(t *testing.T) {
	for _, bad := range []string{
		"https://x.example/content/pub.polis.core/comment/../../../etc/passwd",
		"https://x.example/content/pub.polis.core/comment//c.md",
	} {
		if _, err := SourceAddress(bad); err == nil {
			t.Errorf("SourceAddress(%q) accepted", bad)
		}
	}
}

// A comment's id is its file name and part of its address, so it is plain
// letters whatever the post it answers is called, and however its address was
// copied. An id with a "%" in it would name a file no server can serve.
func TestACommentIDIsPlainWhateverThePostIsCalled(t *testing.T) {
	when := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"https://alice.polis.pub/posts/20260101/hello-World_1.2.md": "alice-hello-World_1.2-20260102",
		"https://alice.polis.pub/posts/20260101/café-notes.md":      "alice-caf-notes-20260102",
		"https://alice.polis.pub/posts/20260101/caf%C3%A9-notes.md": "alice-caf-notes-20260102",
		"https://alice.polis.pub/posts/20260101/東京.md":              "alice-post-20260102",
		"https://alice.polis.pub/posts/20260101/%2e%2e%2fx.md":      "alice-x-20260102",
	} {
		got := GenerateCommentID(in, when)
		if got != want {
			t.Errorf("GenerateCommentID(%q) = %q, want %q", in, got, want)
		}
		if err := validCommentID(got); err != nil {
			t.Errorf("GenerateCommentID(%q): %v", in, err)
		}
	}
}
