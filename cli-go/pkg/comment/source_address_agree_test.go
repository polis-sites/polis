// SPDX-License-Identifier: AGPL-3.0-only

package comment

import (
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/publish"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"
)

// The address a post is published under and the one a reply to it names are the
// same for every base address a new site may have.
func TestAPostHasOneAddressForEveryAcceptedBase(t *testing.T) {
	const path = "content/pub.polis.core/post/20260101/hello.md"
	for _, base := range []string{
		"https://a.example", "https://a.example/", "https://a.example//", "http://localhost:8080",
		"https://A.example", "https://[::1]:8443", "https://münchen.example",
	} {
		if err := polisurl.CheckSiteAddress(base); err != nil {
			t.Errorf("%s: %v", base, err)
			continue
		}
		post := publish.SourceURL(base, path)
		reply, err := SourceAddress(post)
		if err != nil || reply != post {
			t.Errorf("%s: published as %s, replied to as %s (%v)", base, post, reply, err)
		}
	}
	// What the rule is for: with a path the two part ways.
	if base := "https://a.example/blog"; polisurl.CheckSiteAddress(base) == nil {
		t.Errorf("%s accepted", base)
	}
}
