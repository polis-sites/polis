// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// The list holds this site's own comments, which it cannot bless itself, so
// the text names each comment and its post and suggests no blessing command.
func TestNotificationsListsYourCommentsAwaitingABlessing(t *testing.T) {
	const comment = "https://bob.example/content/pub.polis.core/comment/20260102/reply.md"
	const post = "https://alice.example/content/pub.polis.core/post/20260101/hello.md"
	var out bytes.Buffer
	printCommentsAwaitingBlessing(&out, []map[string]interface{}{
		{"author": "bob.example", "in_reply_to": post, "comment_url": comment},
	})
	for _, want := range []string{"Your Comments Awaiting a Blessing (1)", comment, post} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	for _, bad := range []string{"polis blessing", "nil"} {
		if strings.Contains(out.String(), bad) {
			t.Errorf("%q in:\n%s", bad, out.String())
		}
	}
}
