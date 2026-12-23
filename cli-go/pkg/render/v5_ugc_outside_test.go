// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// On a custodied deployment (UGCOutside set, as polis.pub's binaries set it),
// every link in a site's own posts and comments that leaves the deployment's
// domain carries rel="nofollow ugc": the operator does not vouch for any
// site's words, its own sites' included. A link to one of its sites, a
// relative link and a mailto: keep the owner's credit. Unset, nothing changes
// (TestTheOwnersOwnLinksPassCreditAndACommentersDoNot, TestTheOwnersOwnCommentsPassCredit).

func withUGCOutside(t *testing.T, domain string) {
	t.Helper()
	prev := UGCOutside
	UGCOutside = domain
	t.Cleanup(func() { UGCOutside = prev })
}

func TestACustodiedSitesLinksOutOfItsDomainAreMarkedUGC(t *testing.T) {
	withUGCOutside(t, "polis.pub")
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		writeStreamPost(t, dir, "20260330", "links", "Links",
			"Buy [here](https://spam.example/shop?a=1&b=2), read [a friend](https://friend.polis.pub/posts/20260301/x.html), "+
				"see [the apex](https://polis.pub/gather), [Bravo](/posts/20260320/bravo.html), [mail](mailto:me@example.org).")
		writeV5Comment(t, dir, "20260331", "out", "https://other.example/posts/20260303/charts.md",
			"See [this](https://recommended.example/), [that](https://friend.polis.pub/) and ![a chart](https://spam.example/chart.png).")
		writeV5Comment(t, dir, "20260401", "in", "https://friend.polis.pub/posts/20260303/charts.md", "Agreed.")
	})

	post := readPage(t, dir, "posts/20260330/links.html")
	body := regexp.MustCompile(`(?s)<div class="ex e-content">.*?</div>`).FindString(post)
	for _, want := range []string{
		`<a href="https://spam.example/shop?a=1&amp;b=2" rel="nofollow ugc">here</a>`,
		`<a href="https://friend.polis.pub/posts/20260301/x.html">a friend</a>`,
		`<a href="https://polis.pub/gather">the apex</a>`,
		`<a href="/posts/20260320/bravo.html">Bravo</a>`,
		`<a href="mailto:me@example.org">mail</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the post's body lacks %s:\n%s", want, body)
		}
	}

	out := readPage(t, dir, "comments/20260331/out.html")
	card := regexp.MustCompile(`(?s)<article class="item cmt h-entry open".*?</article>`).FindString(out)
	for _, want := range []string{
		`href="https://other.example/posts/20260303/charts.html" rel="noopener nofollow ugc">`,
		`<span class="site">on <a href="https://other.example" rel="noopener nofollow ugc">`,
		`<a href="https://recommended.example/" rel="nofollow ugc">this</a>`,
		`<a href="https://friend.polis.pub/">that</a>`,
		`<a class="img-link" href="https://spam.example/chart.png" rel="noopener nofollow ugc" target="_blank">`,
	} {
		if !strings.Contains(card, want) {
			t.Errorf("the comment replying off polis.pub lacks %s:\n%s", want, card)
		}
	}

	in := readPage(t, dir, "comments/20260401/in.html")
	card = regexp.MustCompile(`(?s)<article class="item cmt h-entry open".*?</article>`).FindString(in)
	for _, want := range []string{
		`href="https://friend.polis.pub/posts/20260303/charts.html" rel="noopener">`,
		`<span class="site">on <a href="https://friend.polis.pub" rel="noopener">`,
	} {
		if !strings.Contains(card, want) {
			t.Errorf("the comment replying to a polis.pub site lacks %s:\n%s", want, card)
		}
	}
}

// A commenter's words are user content whatever the setting.
func TestACustodiedSitesCommentersLinksStayUGC(t *testing.T) {
	withUGCOutside(t, "polis.pub")
	dir := withBlessedComment(t, "See [my site](https://spam.example/) and [theirs](https://friend.polis.pub/).", nil)
	thread := v5ThreadOf(t, readPage(t, dir, "posts/20260315/alpha.html"))
	for _, want := range []string{
		`<a href="https://spam.example/" rel="nofollow ugc">my site</a>`,
		`<a href="https://friend.polis.pub/" rel="nofollow ugc">theirs</a>`,
	} {
		if !strings.Contains(thread, want) {
			t.Errorf("the commenter's link lacks %s:\n%s", want, thread)
		}
	}
}

func TestLeavingUGCOutsideIsByHost(t *testing.T) {
	withUGCOutside(t, "polis.pub")
	for href, want := range map[string]bool{
		"https://spam.example/":           true,
		"http://spam.example/x":           true,
		"https://notpolis.pub/":           true,
		"https://polis.pub.evil.example/": true,
		"https://polis.pub/":              false,
		"https://a.polis.pub/x":           false,
		"https://A.Polis.Pub./x":          false,
		"https://a.polis.pub:443/x":       false,
		"/posts/x.html":                   false,
		"#top":                            false,
		"mailto:me@example.org":           false,
		"//spam.example/":                 false,
	} {
		if got := v5LeavesUGCOutside(href); got != want {
			t.Errorf("v5LeavesUGCOutside(%q) = %v, want %v", href, got, want)
		}
	}
	UGCOutside = ""
	if v5LeavesUGCOutside("https://spam.example/") {
		t.Error("with no UGCOutside, a link out is not marked")
	}
}

// Setting it changes the payload digest, so Medic re-renders every tenant on
// the deploy that sets it; unset, the digest is what it was.
func TestTheUGCSettingIsInThePayloadDigest(t *testing.T) {
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", nil)
	site := storage.At(dir)
	unset := PayloadDigest(site)
	withUGCOutside(t, "polis.pub")
	set := PayloadDigest(site)
	if set == unset {
		t.Fatal("setting UGCOutside does not change the payload digest")
	}
	UGCOutside = "example.net"
	if PayloadDigest(site) == set {
		t.Error("changing UGCOutside does not change the payload digest")
	}
	UGCOutside = ""
	if PayloadDigest(site) != unset {
		t.Error("an unset UGCOutside changed the digest")
	}
}
