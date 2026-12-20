// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/atom"
	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/postpath"
	"github.com/polis-sites/polis/cli-go/pkg/site"
)

// v5FeedLink is the auto-discovery link every v5 page carries in its head.
const v5FeedLink = `<link rel="alternate" type="application/atom+xml" title="Feed" href="/feed.xml">`

// writeV5Feed writes feed.xml: the site's newest posts (atom.MaxEntries), in
// full, as an Atom feed. ⭐ A projection of the signed markdown, like every
// page: drawn from the posts' signed sources on each render, never authored
// and never signed, with each entry linking its signed source.
//
// Every render, whole or incremental, writes it from the same reads, so the
// two leave the same bytes. Its cost is bounded by atom.MaxEntries, not by
// the number of posts.
//
// ⭐ Where the site has a live display website (a projection it authorised
// after the website confirmed), each entry's page link is the post's address
// there, the one polis.pub redirects its page to. Without one (none issued,
// or the one issued withdrawn), the polis site's own address. The signed
// source is always the polis site's: it never moves to the display.
func (r *PageRenderer) writeV5Feed(posts []v5Post) error {
	display := attestation.LiveProjectionOrigin(r.config.Site)
	terms, _ := site.SiteTerms(r.config.Site)
	title := r.getSiteTitle()
	if title == "" {
		title = r.getAuthorDomain()
	}
	author := r.getAuthorName()
	if author == "" {
		author = r.getAuthorDomain()
	}
	f := atom.Feed{
		ID:        r.buildURL(atom.Filename),
		Title:     title,
		Author:    author,
		AuthorURI: r.buildURL(""),
		Self:      r.buildURL(atom.Filename),
		Home:      r.buildURL(""),
	}
	if terms != nil {
		f.Rights = TermsSummary(terms)
		f.License = terms.Terms
	}
	for _, p := range posts {
		if len(f.Entries) == atom.MaxEntries {
			break
		}
		e, ok, err := r.v5FeedEntry(p, display)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		f.Entries = append(f.Entries, e)
		if e.Updated > f.Updated {
			f.Updated = e.Updated
		}
	}
	if f.Updated == "" {
		// A feed with no posts still says when it began: the site's creation.
		f.Updated = r.v5SiteCreated()
	}
	body, err := atom.Build(f)
	if err != nil {
		return err
	}
	return atom.Write(r.config.Site, body)
}

// v5FeedEntry is one post's entry, from its signed source. A post with no
// usable date is left out (ok false): a feed date is required, and inventing
// one would be wrong data.
func (r *PageRenderer) v5FeedEntry(p v5Post, display string) (atom.Entry, bool, error) {
	src, err := r.config.Site.Store().Get(context.Background(), p.source)
	if err != nil {
		return atom.Entry{}, false, fmt.Errorf("read post %s: %w", p.source, err)
	}
	fm := parseFrontmatter(string(src))
	body := StripLeadingTitleHeading(stripFrontmatter(string(src)), fm["title"])
	bodyHTML, err := MarkdownToHTML(body)
	if err != nil {
		return atom.Entry{}, false, fmt.Errorf("render post %s: %w", p.source, err)
	}
	published := formatISO(v5Or(fm["published"], p.published))
	updated := formatISO(fm["updated"])
	if published == "" {
		published = formatISO(p.published)
	}
	if updated == "" {
		updated = published
	}
	if updated == "" {
		return atom.Entry{}, false, nil
	}
	title := v5Or(fm["title"], p.title)
	if title == "" {
		title = MarkdownToPlainText(body, 90)
	}
	first := p.source
	if len(p.previous) > 0 {
		first = strings.TrimPrefix(p.previous[0], "/") // oldest first: a moved post keeps its entry
	}
	page := r.buildURL(strings.TrimPrefix(v5Address(p.page), "/"))
	link := page
	if display != "" {
		if a := postpath.PageAddress(p.source); a != "" {
			link = display + a
		}
	}
	e := atom.Entry{
		ID:        r.buildURL(first),
		Title:     title,
		Link:      link,
		Source:    r.buildURL(p.source),
		Published: published,
		Updated:   updated,
		Base:      r.buildURL(p.page),
		HTML:      bodyHTML,
	}
	// A work's own terms, frozen at publish, travel with it; a post without
	// them falls under the feed's (the site's current), as robots.txt says.
	if t := license.ParseBlock(string(src)); t != nil {
		e.Rights = TermsSummary(t)
		e.License = t.Terms
	}
	return e, true, nil
}

// v5SiteCreated is the site's creation time from .well-known/polis, RFC 3339,
// or the epoch when it states none.
func (r *PageRenderer) v5SiteCreated() string {
	if data, err := r.config.Site.Store().Get(context.Background(), ".well-known/polis"); err == nil {
		var wk struct {
			Created string `json:"created"`
		}
		if json.Unmarshal(data, &wk) == nil {
			if t := formatISO(wk.Created); t != "" {
				return t
			}
		}
	}
	return "1970-01-01T00:00:00Z"
}
