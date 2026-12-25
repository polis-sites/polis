// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/feed"
)

// What the owner app is given to draw keeps no class but action on a v5 site,
// as the site's pages do; a v4 site's bodies are as they were.
func TestBodiesServedOnAV5SiteKeepNoClassButAction(t *testing.T) {
	s := newConfiguredServer(t)
	const key, addr = "content/pub.polis.core/post/20260101/a.md", "https://test-site.polis.pub/content/pub.polis.core/post/20260101/a.md"
	if err := s.Site().Store().Put(context.Background(), key, []byte("---\ntitle: A\n---\n<p class=\"sr-only\">x</p>\n\n<a class=\"action\" href=\"https://a.example/\">y</a>\n")); err != nil {
		t.Fatal(err)
	}
	for shape, want := range map[string]string{
		"v5": `<p>x</p>`,
		"v4": `<p class="sr-only">x</p>`,
	} {
		if err := bundle.SetActiveShapeName(s.Site(), shape); err != nil {
			t.Fatal(err)
		}
		got := s.buildPostBodies([]feed.CachedFeedItem{{Type: "post", AuthorDomain: "test-site.polis.pub", URL: addr}},
			"test-site.polis.pub", map[string]string{addr: key})[addr]
		if !strings.Contains(got, want) || !strings.Contains(got, `class="action"`) {
			t.Errorf("%s body = %s, want %s and the action link", shape, got, want)
		}
	}
}
