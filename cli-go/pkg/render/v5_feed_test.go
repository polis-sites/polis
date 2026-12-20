// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/atom"
	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// parsedFeed is an Atom document read back generically, every element by its
// namespace, so a test can check what RFC 4287 requires of it.
type parsedFeed struct {
	XMLName xml.Name
	ID      []string      `xml:"http://www.w3.org/2005/Atom id"`
	Title   []string      `xml:"http://www.w3.org/2005/Atom title"`
	Updated []string      `xml:"http://www.w3.org/2005/Atom updated"`
	Author  []parsedName  `xml:"http://www.w3.org/2005/Atom author"`
	Links   []parsedLink  `xml:"http://www.w3.org/2005/Atom link"`
	Rights  []string      `xml:"http://www.w3.org/2005/Atom rights"`
	Entries []parsedEntry `xml:"http://www.w3.org/2005/Atom entry"`
}

type parsedName struct {
	Name []string `xml:"http://www.w3.org/2005/Atom name"`
}

type parsedLink struct {
	Rel      string `xml:"rel,attr"`
	Type     string `xml:"type,attr"`
	Href     string `xml:"href,attr"`
	Hreflang string `xml:"hreflang,attr"`
}

type parsedEntry struct {
	ID        []string      `xml:"http://www.w3.org/2005/Atom id"`
	Title     []string      `xml:"http://www.w3.org/2005/Atom title"`
	Updated   []string      `xml:"http://www.w3.org/2005/Atom updated"`
	Published []string      `xml:"http://www.w3.org/2005/Atom published"`
	Author    []parsedName  `xml:"http://www.w3.org/2005/Atom author"`
	Links     []parsedLink  `xml:"http://www.w3.org/2005/Atom link"`
	Rights    []string      `xml:"http://www.w3.org/2005/Atom rights"`
	Content   []parsedValue `xml:"http://www.w3.org/2005/Atom content"`
}

type parsedValue struct {
	Type string `xml:"type,attr"`
	Base string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Text string `xml:",chardata"`
}

func readFeed(t *testing.T, dir string) (string, *parsedFeed) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, atom.Filename))
	if err != nil {
		t.Fatalf("no feed.xml: %v", err)
	}
	var f parsedFeed
	if err := xml.Unmarshal(raw, &f); err != nil {
		t.Fatalf("feed.xml is not well-formed XML: %v\n%s", err, raw)
	}
	return string(raw), &f
}

func entryLink(e parsedEntry, rel, typ string) string {
	for _, l := range e.Links {
		if l.Rel == rel && (typ == "" || l.Type == typ) {
			return l.Href
		}
	}
	return ""
}

// TestV5FeedGolden pins the fixture site's feed.xml. Re-record with
// -update-v5-golden after a deliberate change.
func TestV5FeedGolden(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	got, err := os.ReadFile(filepath.Join(dir, atom.Filename))
	if err != nil {
		t.Fatalf("feed.xml was not rendered: %v", err)
	}
	golden := filepath.Join("testdata", "v5", "feed.xml")
	if *updateV5Golden {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal("no golden for feed.xml (record with -update-v5-golden)")
	}
	if string(got) != string(want) {
		t.Errorf("feed.xml differs from its golden:\n%s", got)
	}
}

// ⭐ The feed is a valid Atom document. No Atom validator is available
// offline, so this checks what RFC 4287 requires, element by element: the
// feed's id, title and updated (4.1.1), an author for the feed or every entry
// (4.1.1), a self link (4.1.1, SHOULD); each entry's id, title, updated and an
// alternate link or content (4.1.2), at most one alternate per type and
// hreflang (4.1.1/4.1.2), dates as RFC 3339 (3.3), ids as absolute IRIs
// (4.2.6), unique entry ids; and escaped HTML content (4.1.3).
func TestV5FeedMeetsAtomsRequirements(t *testing.T) {
	dir := renderV5Site(t, "daryl")
	_, f := readFeed(t, dir)
	if f.XMLName.Space != atom.Namespace || f.XMLName.Local != "feed" {
		t.Fatalf("root is %v, want Atom's feed", f.XMLName)
	}
	date := func(where, s string) {
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			t.Errorf("%s: %q is not an RFC 3339 date", where, s)
		}
	}
	iri := func(where, s string) {
		if u, err := url.Parse(s); err != nil || !u.IsAbs() {
			t.Errorf("%s: %q is not an absolute IRI", where, s)
		}
	}
	one := func(where string, v []string) string {
		if len(v) != 1 {
			t.Errorf("%s: %d elements, Atom requires exactly one", where, len(v))
			return ""
		}
		return v[0]
	}
	iri("feed id", one("feed id", f.ID))
	if one("feed title", f.Title) == "" {
		t.Error("the feed has no title text")
	}
	date("feed updated", one("feed updated", f.Updated))
	self := 0
	for _, l := range f.Links {
		iri("feed link", l.Href)
		if l.Rel == "self" {
			self++
		}
	}
	if self != 1 {
		t.Errorf("%d self links, want one", self)
	}
	if len(f.Entries) != 3 {
		t.Fatalf("%d entries, want the fixture's 3 posts", len(f.Entries))
	}
	ids := map[string]bool{}
	for i, e := range f.Entries {
		where := "entry " + e.Title[0]
		id := one(where+" id", e.ID)
		iri(where+" id", id)
		if ids[id] {
			t.Errorf("%s: id %s is used twice", where, id)
		}
		ids[id] = true
		one(where+" title", e.Title)
		date(where+" updated", one(where+" updated", e.Updated))
		for _, p := range e.Published {
			date(where+" published", p)
		}
		if len(f.Author) == 0 && len(e.Author) == 0 {
			t.Errorf("%s: no author on it or on the feed", where)
		}
		alt := map[string]int{}
		for _, l := range e.Links {
			iri(where+" link", l.Href)
			if l.Rel == "alternate" || l.Rel == "" {
				alt[l.Type+"\x00"+l.Hreflang]++
			}
		}
		for k, n := range alt {
			if n > 1 {
				t.Errorf("%s: %d alternate links with the same type and hreflang (%q)", where, n, k)
			}
		}
		if len(alt) == 0 {
			t.Errorf("%s: no alternate link", where)
		}
		c := e.Content
		if len(c) != 1 || c[0].Type != "html" || c[0].Text == "" {
			t.Errorf("%s: content %+v, want one html content", where, c)
		}
		if i > 0 && f.Entries[i-1].Published[0] < e.Published[0] {
			t.Errorf("entries are not newest first")
		}
	}
	// The title, address, date and content of a post (criterion 1).
	e := f.Entries[2]
	if e.Title[0] != "Alpha" || entryLink(e, "alternate", "text/html") != "https://example.com/posts/20260315/alpha.html" ||
		e.Published[0] != "2026-03-15T12:00:00Z" || !strings.Contains(e.Content[0].Text, `First body, with a <a href="https://example.org"`) {
		t.Errorf("the alpha entry does not carry its title, address, date and words: %+v", e)
	}
	if got := entryLink(e, "related", "text/markdown"); got != "https://example.com/content/pub.polis.core/post/20260315/alpha.md" {
		t.Errorf("the entry links its signed source as %q", got)
	}
}

// ⭐ The only markup in the feed is Atom's: a post's own HTML, script and all,
// is escaped content, so a browser that opens feed.xml meets no element of
// the post's (no script reaches the site's origin through it).
func TestV5FeedCarriesNoLiveMarkupOfAPosts(t *testing.T) {
	dir, r := incrementalSite(t, 1)
	writeStreamPost(t, dir, "20260320", "hostile", "Hostile ]]> title <script>", "<script>alert(1)</script>\n\n<svg onload=x></svg> ]]> and \x01 a control byte.")
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	raw, f := readFeed(t, dir)
	dec := xml.NewDecoder(strings.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("feed.xml does not parse: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Space != atom.Namespace {
			t.Errorf("an element outside Atom's namespace: %v", se.Name)
		}
	}
	var hostile *parsedEntry
	for i := range f.Entries {
		if strings.HasPrefix(f.Entries[i].Title[0], "Hostile") {
			hostile = &f.Entries[i]
		}
	}
	if hostile == nil || hostile.Title[0] != "Hostile ]]> title <script>" || !strings.Contains(hostile.Content[0].Text, "a control byte.") {
		t.Errorf("the hostile post's words did not survive escaping: %+v", hostile)
	}
}

// ⭐ Publishing, republishing and unpublishing are each in the feed after the
// next render (criterion 3), through the render a publish runs.
func TestV5FeedFollowsPublishRepublishAndUnpublish(t *testing.T) {
	dir, r := incrementalSite(t, 3)
	src := "content/pub.polis.core/post/20260331/new.md"
	writeStreamPost(t, dir, "20260331", "new", "A new one", "Fresh words.")
	if _, _, err := r.RenderV5Change(src); err != nil {
		t.Fatal(err)
	}
	_, f := readFeed(t, dir)
	if len(f.Entries) != 4 || f.Entries[0].Title[0] != "A new one" || !strings.Contains(f.Entries[0].Content[0].Text, "Fresh words.") {
		t.Fatalf("published: the new post is not the feed's first entry: %+v", f.Entries)
	}

	md := "---\ntitle: A new one, edited\npublished: 2026-03-31T12:00:00Z\nupdated: 2026-04-02T08:00:00Z\n---\nRewritten words.\n"
	if err := os.WriteFile(filepath.Join(dir, src), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.RenderV5Change(src); err != nil {
		t.Fatal(err)
	}
	_, f = readFeed(t, dir)
	e := f.Entries[0]
	if e.Title[0] != "A new one, edited" || e.Updated[0] != "2026-04-02T08:00:00Z" || e.Published[0] != "2026-03-31T12:00:00Z" ||
		!strings.Contains(e.Content[0].Text, "Rewritten words.") || strings.Contains(e.Content[0].Text, "Fresh words.") {
		t.Errorf("republished: the entry was not updated: %+v", e)
	}
	if f.Updated[0] != "2026-04-02T08:00:00Z" {
		t.Errorf("republished: the feed's updated is %s", f.Updated[0])
	}

	if err := metadata.RemoveIndexEntry(storage.At(dir), src); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, src))
	if _, _, err := r.RenderV5Change(src); err != nil {
		t.Fatal(err)
	}
	raw, f := readFeed(t, dir)
	if len(f.Entries) != 3 || strings.Contains(raw, "new.md") {
		t.Errorf("unpublished: the post is still in the feed:\n%s", raw)
	}
}

// The feed carries the newest fifty posts and no more.
func TestV5FeedCarriesTheNewestFifty(t *testing.T) {
	dir, _ := incrementalSite(t, atom.MaxEntries+3)
	_, f := readFeed(t, dir)
	if len(f.Entries) != atom.MaxEntries {
		t.Fatalf("%d entries, want %d", len(f.Entries), atom.MaxEntries)
	}
	newest := time.Date(2026, 3, atom.MaxEntries+3, 0, 0, 0, 0, time.UTC).Format("20060102")
	oldestKept := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC).Format("20060102")
	if f.Entries[0].Title[0] != "Post "+newest || f.Entries[atom.MaxEntries-1].Title[0] != "Post "+oldestKept {
		t.Errorf("entries run %s..%s, want the newest fifty (%s..%s)",
			f.Entries[0].Title[0], f.Entries[atom.MaxEntries-1].Title[0], newest, oldestKept)
	}
}

// ⭐ Where the site's own display website shows it, each entry's page link is
// the post's address there; its signed source stays on the polis site.
// Withdrawn, the entries fall back to the polis site's addresses.
func TestV5FeedLinksTheDisplayWebsiteWhileItIsLive(t *testing.T) {
	dir, r := incrementalSite(t, 2)
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	wkPath := filepath.Join(dir, ".well-known", "polis")
	wk := map[string]any{}
	if b, err := os.ReadFile(wkPath); err == nil {
		_ = json.Unmarshal(b, &wk)
	}
	wk["public_key"] = string(pub)
	b, _ := json.Marshal(wk)
	_ = os.WriteFile(wkPath, b, 0o644)
	s := storage.At(dir)
	id, err := attestation.Issue(s, &attestation.Record{
		Issuer: "https://example.com", Predicate: attestation.PredicateProjection,
		Subject: attestation.Subject{Type: attestation.SubjectURI, ID: "https://display.example"},
		Payload: map[string]string{attestation.ProjectionKeyScope: attestation.ProjectionScopeDomain},
	}, priv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	_, f := readFeed(t, dir)
	e := f.Entries[0]
	if got := entryLink(e, "alternate", "text/html"); got != "https://display.example/posts/20260302/p20260302.html" {
		t.Errorf("projected: the entry links %q, want the post on the display website", got)
	}
	if got := entryLink(e, "related", "text/markdown"); got != "https://example.com/content/pub.polis.core/post/20260302/p20260302.md" {
		t.Errorf("projected: the signed source is linked as %q, want the polis site's", got)
	}
	if e.ID[0] != "https://example.com/content/pub.polis.core/post/20260302/p20260302.md" {
		t.Errorf("projected: the entry's id moved to %q", e.ID[0])
	}

	if _, err := attestation.Withdraw(s, id, priv); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	_, f = readFeed(t, dir)
	if got := entryLink(f.Entries[0], "alternate", "text/html"); got != "https://example.com/posts/20260302/p20260302.html" {
		t.Errorf("withdrawn: the entry links %q, want the polis site's page", got)
	}
}

// The licence: the site's current terms in the feed's rights with a link to
// its terms page, and a work's own terms, frozen at publish, on its entry.
// With no terms stated, the feed states none.
func TestV5FeedCarriesTheTerms(t *testing.T) {
	dir, r := incrementalSite(t, 1)
	raw, f := readFeed(t, dir)
	if len(f.Rights) != 0 || strings.Contains(raw, `rel="license"`) {
		t.Errorf("a site that stated no terms has terms in its feed:\n%s", raw)
	}

	priv, _, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	if stated, err := site.StateLicense(storage.At(dir), "reserved", "https://example.com", priv); err != nil || !stated {
		t.Fatalf("StateLicense: stated=%v err=%v", stated, err)
	}
	writeStreamPost(t, dir, "20260320", "open", "Open", "Body.")
	md := "---\ntitle: Open\npublished: 2026-03-20T12:00:00Z\nlicense:\n" +
		"  v: " + license.SchemaVersion + "\n" +
		"  profile: " + license.ProfileOpen + "\n" +
		"  train-ai: y\n  search: y\n  ai-input: y\n" +
		"  terms: https://example.com/license\n" +
		"  asserted: 2026-03-20T12:00:00Z\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, "content/pub.polis.core/post/20260320/open.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	terms, _ := site.SiteTerms(storage.At(dir))
	_, f = readFeed(t, dir)
	if len(f.Rights) != 1 || f.Rights[0] != TermsSummary(terms) {
		t.Errorf("feed rights %q, want the site's terms %q", f.Rights, TermsSummary(terms))
	}
	licenseLink := ""
	for _, l := range f.Links {
		if l.Rel == "license" {
			licenseLink = l.Href
		}
	}
	if licenseLink == "" || licenseLink != terms.Terms {
		t.Errorf("feed licence link %q, want the terms page %q", licenseLink, terms.Terms)
	}
	open := f.Entries[0]
	if len(open.Rights) != 1 || !strings.Contains(open.Rights[0], "AI training on this work is permitted") {
		t.Errorf("the open post's entry does not carry its own terms: %q", open.Rights)
	}
	if old := f.Entries[1]; len(old.Rights) != 0 {
		t.Errorf("a post with no terms of its own carries %q", old.Rights)
	}
}

// ⭐ Every page of a v5 site links the feed for auto-discovery, its terms
// pages included (criterion 2).
func TestEveryV5PageLinksTheFeed(t *testing.T) {
	dir, r := incrementalSite(t, 2)
	priv, _, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	if stated, err := site.StateLicense(storage.At(dir), "reserved", "https://example.com", priv); err != nil || !stated {
		t.Fatalf("StateLicense: stated=%v err=%v", stated, err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	pages := 0
	for key, body := range published(t, dir) {
		if !strings.HasSuffix(key, ".html") {
			continue
		}
		pages++
		if !strings.Contains(body, v5FeedLink) {
			t.Errorf("%s does not link the feed", key)
		}
	}
	if pages < 5 {
		t.Errorf("only %d pages checked", pages)
	}
}

// ⛔ The unsupported shapes are unchanged: a v4 site writes no feed, and its
// pages and terms pages link none.
func TestAV4SiteHasNoFeed(t *testing.T) {
	dir := t.TempDir()
	setupStreamTestSite(t, dir)
	if err := bundle.SetActiveShapeName(storage.At(dir), "v4"); err != nil {
		t.Fatal(err)
	}
	priv, _, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	if stated, err := site.StateLicense(storage.At(dir), "reserved", "https://example.com", priv); err != nil || !stated {
		t.Fatalf("StateLicense: stated=%v err=%v", stated, err)
	}
	writeStreamPost(t, dir, "20260315", "alpha", "Alpha", "Body.")
	if _, err := newIncrementalRenderer(t, dir).RenderAll(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, atom.Filename)); err == nil {
		t.Error("a v4 site wrote feed.xml")
	}
	for key, body := range published(t, dir) {
		if strings.Contains(body, "feed.xml") {
			t.Errorf("%s on a v4 site names the feed", key)
		}
	}
}
