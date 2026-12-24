// SPDX-License-Identifier: AGPL-3.0-only

package render

// ⭐ A v5 SITE DRAWN FOR PLAIN FILES (GitHub Pages, any file host).
//
// On a polis server the menu's comments, following and "with comments" are
// questions (/pql/<sentence>) the server answers. A file host answers none of
// them, so a site drawn for one (bundle.ResolveHosting) has pages instead:
//
//   - comments/index.html and following/index.html, at /comments and
//     /following. ⛔ Never at a PQL address: a sentence in an address says it
//     can be edited, and here it cannot.
//   - the home page carries every post, folded: nothing can load the rest.
//   - 404.html, which says the site is plain files and where its pages are.
//     GitHub Pages serves it for any address it has no file for.
//   - api/capabilities, the capability descriptor (capability.ForFiles): what
//     polis assumed, for a reader to compare with what the host does. ⛔ It is
//     written from the answer that drew the pages, and nothing reads it back to
//     decide anything.
//
// Every page says data-host="files" on its body: the controller then asks its
// own site nothing, and the toolbar has no search and no "with comments".
//
// ⚠️ Always a full render. An incremental one leaves the counts of the pages
// it did not touch to be corrected from /pql/, and nothing here can.

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

const (
	v5CommentsPage  = "comments/index.html"
	v5FollowingPage = "following/index.html"
	v5NotFoundPage  = "404.html"
	// CapabilitiesKey is where a site drawn for plain files keeps its
	// capability descriptor: the address a polis server answers it at.
	CapabilitiesKey = "api/capabilities"
)

// Hosting is where this renderer draws the site for, and how it knows.
func (r *PageRenderer) Hosting() bundle.Hosting {
	if r.hosting == nil {
		h := bundle.ResolveHosting(r.config.Site, r.config.Served, r.config.Operator)
		r.hosting = &h
	}
	return *r.hosting
}

// SiteDrawnForFiles reports whether the site's front page was. A site with no
// front page, or one that cannot be read, reads as not.
func SiteDrawnForFiles(s storage.Site) bool {
	page, err := s.Store().Get(context.Background(), "index.html")
	return err == nil && bundle.DrawnForFiles(page)
}

// v5FilesNote is the toolbar of a page drawn for plain files: the count of
// what the page lists, and nothing that needs an answer from a server.
func v5FilesNote(section string, n int) string {
	one := map[string]string{"posts": "post", "comments": "comment", "following": "site"}[section]
	if one == "" {
		return ""
	}
	if n != 1 {
		one += "s"
	}
	return fmt.Sprintf(`<div class="tbar on" data-for="%s"><span class="note"><b>%d</b> %s</span></div>`, section, n, one)
}

// v5Followed is the domains the site follows, in its follow file's order.
func (r *PageRenderer) v5Followed() []string {
	f, err := following.LoadSite(r.config.Site)
	if err != nil || f == nil {
		return nil
	}
	var out []string
	for _, e := range f.Following {
		if u, err := url.Parse(e.URL); err == nil && u.Host != "" {
			out = append(out, strings.ToLower(u.Host))
		}
	}
	return out
}

// writeV5Files writes the pages only a site drawn for plain files has.
func (r *PageRenderer) writeV5Files(commentFolded []string, counts v5Counts) error {
	head, err := r.v5SiteHead("comments")
	if err != nil {
		return err
	}
	cards := strings.Join(commentFolded, "")
	if cards == "" {
		cards = `<p class="empty">Nothing here yet.</p>`
	}
	if err := r.writeV5Page(v5CommentsPage, "comments", false, cards, "comments", head, "", counts); err != nil {
		return err
	}
	if err := r.writeV5FollowingPage(); err != nil {
		return err
	}
	if err := r.writeV5NotFound(); err != nil {
		return err
	}
	return r.writeV5Capabilities()
}

// writeV5FollowingPage writes the sites this site follows. The rows are in the
// page, so it reads without script; the same list, as data, lets the controller
// draw them as it does on a server, each with its latest post.
func (r *PageRenderer) writeV5FollowingPage() error {
	if !r.ownsOrAbsent(v5FollowingPage) {
		return nil
	}
	sites := r.v5Followed()
	type item struct {
		Domain    string `json:"author_domain"`
		Following bool   `json:"following"`
	}
	items := make([]item, 0, len(sites))
	var rows strings.Builder
	for _, d := range sites {
		items = append(items, item{d, true})
		row, err := r.renderV5("person", map[string]string{
			"domain": html.EscapeString(d), "name": html.EscapeString(d),
			"initial":  html.EscapeString(strings.ToUpper(d[:1])),
			"site_url": html.EscapeString("https://" + d), "mark_style": "", "name_title": "", "polis_link": "",
			"post_url": "", "post_title": "", "post_date": "", "post_hidden": " hidden", "none_hidden": " hidden",
		})
		if err != nil {
			return err
		}
		rows.WriteString(strings.TrimSpace(row))
	}
	name := v5Or(r.getAuthorName(), r.getAuthorDomain())
	noun := "sites"
	if len(sites) == 1 {
		noun = "site"
	}
	card, err := r.renderV5("following", map[string]string{
		"path": "/following", "mark": r.v5Mark(), "count": fmt.Sprintf("%d %s", len(sites), noun),
		"site_name": html.EscapeString(name), "sum": html.EscapeString(r.v5FollowingSum(name)), "rows": rows.String(),
	})
	if err != nil {
		return err
	}
	if len(sites) == 0 {
		card += `<p class="empty">Not following anyone yet.</p>`
	}
	templates, err := r.v5Templates()
	if err != nil {
		return err
	}
	// json.Marshal writes <, > and & as escapes, so the block cannot be closed early.
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	templates += `<script type="application/json" id="v5-sites">` + string(data) + `</script>`
	head, err := r.v5SiteHead("following")
	if err != nil {
		return err
	}
	return r.writeV5Page(v5FollowingPage, "following", false, card, "following", head, templates)
}

// writeV5NotFound writes the page a file host answers an unknown address with.
func (r *PageRenderer) writeV5NotFound() error {
	if !r.ownsOrAbsent(v5NotFoundPage) {
		return nil
	}
	card := `<article class="item still open notfound"><h1>There is nothing at this address</h1>` +
		`<div class="ex"><p>This site is plain files, so it can’t answer queries. Everything it has is on these pages: ` +
		`<a href="/">posts</a>, <a href="/comments">comments</a>, <a href="/following">following</a> and <a href="/about">about</a>.</p></div></article>`
	return r.writeV5Page(v5NotFoundPage, "", true, card, "not found", `<meta name="robots" content="noindex">`+"\n"+v5FeedLink, "")
}

// v5FooterTerms is the frame's link to the site's terms page.
const v5FooterTerms = `<a class="terms" href="/license">terms</a>`

// withoutDeadTermsLink drops the footer's terms link from a site that has
// stated no terms: it has no terms page, so on a file host the link is a 404.
func (r *PageRenderer) withoutDeadTermsLink(page string) string {
	if terms, err := site.SiteTerms(r.config.Site); err != nil || terms != nil {
		return page
	}
	return strings.Replace(page, v5FooterTerms, "", 1)
}

// writeV5Capabilities writes the capability descriptor.
func (r *PageRenderer) writeV5Capabilities() error {
	data, err := json.MarshalIndent(capability.ForFiles(r.Hosting().Chosen), "", "  ")
	if err != nil {
		return err
	}
	if err := r.config.Site.Store().Put(context.Background(), CapabilitiesKey, append(data, '\n'), storage.Rebuildable()); err != nil {
		return fmt.Errorf("write %s: %w", CapabilitiesKey, err)
	}
	return nil
}

// ownsOrAbsent reports whether a page may be written at key: nothing is there,
// or a page polis drew for plain files is. ⛔ An owner's own 404.html (or
// following page) is theirs: it is kept, and said so.
func (r *PageRenderer) ownsOrAbsent(key string) bool {
	page, err := r.config.Site.Store().Get(context.Background(), key)
	if err != nil || bundle.DrawnForFiles(page) {
		return true
	}
	fmt.Fprintf(os.Stderr, "[!] keeping your own %s: polis did not write it\n", key)
	return false
}

// removeV5Files removes what writeV5Files wrote, when a site drawn for plain
// files is drawn for a server: the server answers all of it itself. ⛔ Only
// what polis wrote.
func (r *PageRenderer) removeV5Files() {
	ctx, store := context.Background(), r.config.Site.Store()
	for _, key := range []string{v5CommentsPage, v5FollowingPage, v5NotFoundPage} {
		if page, err := store.Get(ctx, key); err == nil && bundle.DrawnForFiles(page) {
			_ = store.Delete(ctx, key, storage.IgnoreMissing())
		}
	}
	if data, err := store.Get(ctx, CapabilitiesKey); err == nil && capability.IsForFiles(data) {
		_ = store.Delete(ctx, CapabilitiesKey, storage.IgnoreMissing())
	}
}
