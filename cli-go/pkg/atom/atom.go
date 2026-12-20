// SPDX-License-Identifier: AGPL-3.0-only

// Package atom builds a site's Atom feed (RFC 4287), feed.xml at the site's
// root: its newest posts, in full, for any feed reader.
//
// ⭐ THE FEED IS A PROJECTION OF THE SIGNED MARKDOWN, exactly as the HTML pages
// are. The signed markdown is the source; the feed is derived from it on every
// render, regenerated and never authored, and the feed itself is not signed.
// Each entry links the post's signed source, so a reader who wants proof checks
// the signature there. Nothing here is a second copy of the content to keep in
// step: delete feed.xml and the next render writes the same bytes again.
//
// This package only serialises. What goes in an entry (which posts, their
// addresses, their HTML, their terms) is the renderer's, which is the one
// writer (pkg/render, writeV5Feed); Medic reaches it through a render, never
// with a generation of its own.
package atom

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Filename is the feed's key at the site root.
const Filename = "feed.xml"

// MaxEntries is how many posts the feed carries: the newest fifty.
const MaxEntries = 50

// ContentType is the feed's media type, as the pages' auto-discovery link
// names it.
const ContentType = "application/atom+xml"

// Namespace is Atom's XML namespace.
const Namespace = "http://www.w3.org/2005/Atom"

// Feed is what the feed says about the site as a whole.
type Feed struct {
	ID        string // a permanent address: the feed's own on the polis site
	Title     string
	Updated   string // RFC 3339
	Author    string
	AuthorURI string
	Self      string // the feed's address
	Home      string // the site's home page
	Rights    string // the site's current terms, as a sentence ("" when none stated)
	License   string // the site's terms page ("" when none stated)
	Entries   []Entry
}

// Entry is one post.
type Entry struct {
	ID        string // permanent: the address the post was first signed at
	Title     string
	Link      string // the post's page, where readers read it
	Source    string // the post's signed markdown
	Published string // RFC 3339
	Updated   string // RFC 3339
	Rights    string // the post's own terms, frozen at publish ("" when it carries none)
	License   string
	Base      string // the address relative links in Content resolve against
	HTML      string // the post's words, in full
}

type xmlFeed struct {
	XMLName xml.Name   `xml:"feed"`
	XMLNS   string     `xml:"xmlns,attr"`
	ID      string     `xml:"id"`
	Title   xmlText    `xml:"title"`
	Updated string     `xml:"updated"`
	Author  *xmlPerson `xml:"author,omitempty"`
	Links   []xmlLink  `xml:"link"`
	Rights  *xmlText   `xml:"rights,omitempty"`
	Entries []xmlEntry `xml:"entry"`
}

type xmlPerson struct {
	Name string `xml:"name"`
	URI  string `xml:"uri,omitempty"`
}

type xmlLink struct {
	Rel   string `xml:"rel,attr"`
	Type  string `xml:"type,attr,omitempty"`
	Title string `xml:"title,attr,omitempty"`
	Href  string `xml:"href,attr"`
}

type xmlText struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type xmlContent struct {
	Type string `xml:"type,attr"`
	Base string `xml:"http://www.w3.org/XML/1998/namespace base,attr,omitempty"`
	Text string `xml:",cdata"`
}

type xmlEntry struct {
	ID        string     `xml:"id"`
	Title     xmlText    `xml:"title"`
	Links     []xmlLink  `xml:"link"`
	Published string     `xml:"published,omitempty"`
	Updated   string     `xml:"updated"`
	Rights    *xmlText   `xml:"rights,omitempty"`
	Content   xmlContent `xml:"content"`
}

// Build serialises f as an Atom document, entries in the order given. The
// bytes start with the XML declaration and end with a newline.
//
// ⛔ The only markup in the document is Atom's own. A post's HTML is escaped
// content (type="html", in CDATA), so a browser that opens feed.xml as XML
// meets no live element of the post's: the feed can never carry script onto
// the site's origin.
func Build(f Feed) ([]byte, error) {
	out := xmlFeed{
		XMLNS:   Namespace,
		ID:      clean(f.ID),
		Title:   xmlText{Type: "text", Text: clean(f.Title)},
		Updated: f.Updated,
	}
	if f.Author != "" {
		out.Author = &xmlPerson{Name: clean(f.Author), URI: clean(f.AuthorURI)}
	}
	out.Links = append(out.Links, xmlLink{Rel: "self", Type: ContentType, Href: f.Self})
	if f.Home != "" {
		out.Links = append(out.Links, xmlLink{Rel: "alternate", Type: "text/html", Href: f.Home})
	}
	if f.License != "" {
		out.Links = append(out.Links, xmlLink{Rel: "license", Type: "text/html", Href: f.License})
	}
	if f.Rights != "" {
		out.Rights = &xmlText{Type: "text", Text: clean(f.Rights)}
	}
	for _, e := range f.Entries {
		xe := xmlEntry{
			ID:        clean(e.ID),
			Title:     xmlText{Type: "text", Text: clean(e.Title)},
			Published: e.Published,
			Updated:   e.Updated,
			Content:   xmlContent{Type: "html", Base: e.Base, Text: clean(e.HTML)},
		}
		xe.Links = append(xe.Links, xmlLink{Rel: "alternate", Type: "text/html", Href: e.Link})
		if e.Source != "" {
			// "related", not a second "alternate": a reader that takes any
			// alternate as the entry's link must still land on the page.
			xe.Links = append(xe.Links, xmlLink{Rel: "related", Type: "text/markdown", Title: "Signed source", Href: e.Source})
		}
		if e.License != "" {
			xe.Links = append(xe.Links, xmlLink{Rel: "license", Type: "text/html", Href: e.License})
		}
		if e.Rights != "" {
			xe.Rights = &xmlText{Type: "text", Text: clean(e.Rights)}
		}
		out.Entries = append(out.Entries, xe)
	}
	body, err := xml.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal feed: %w", err)
	}
	return append([]byte(`<?xml version="1.0" encoding="utf-8"?>`+"\n"), append(body, '\n')...), nil
}

// Write puts the feed at the site's root. It is derived output a render
// regenerates, so it is written Rebuildable.
func Write(site storage.Site, body []byte) error {
	if !site.Valid() {
		return fmt.Errorf("write feed: site handle is not usable")
	}
	if err := site.Store().Put(context.Background(), Filename, body, storage.WithMode(0o644), storage.Rebuildable()); err != nil {
		return fmt.Errorf("write feed: %w", err)
	}
	return nil
}

// clean drops what XML 1.0 cannot carry at all (most control characters, an
// invalid UTF-8 byte): a post holding one must still produce a feed that
// parses. CDATA, unlike escaped text, has no way to say them.
func clean(s string) string {
	ok := true
	for _, r := range s {
		if !xmlChar(r) {
			ok = false
			break
		}
	}
	if ok && utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if r == utf8.RuneError || !xmlChar(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func xmlChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}
