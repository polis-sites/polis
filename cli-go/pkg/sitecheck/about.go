// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/polis-sites/polis/cli-go/pkg/postpath"
)

// About is what the one item an artifact run checked is, so a reader can see
// that it is the one they meant.
type About struct {
	// Kind is "post", "comment", "attestation", "licence", "tag file",
	// "follow file" or "blessing list".
	Kind string `json:"kind"`
	// Site is the site whose key the item was checked against.
	Site  string `json:"site"`
	Title string `json:"title,omitempty"`
	// Published is the item's own claim of when, as it wrote it.
	Published string `json:"published,omitempty"`
	// Opening is the item's first words, as plain text.
	Opening string `json:"opening,omitempty"`
	// Page is where a post is read, when its source says.
	Page string `json:"page,omitempty"`
}

// The most of an item's own text a report repeats, in characters.
const (
	maxAboutTitle   = 200
	maxAboutOpening = 420
	// maxAboutRead is how much of the item is read to find them, in bytes: the
	// text is a stranger's, and can be megabytes on one line.
	maxAboutRead = 16 << 10
)

func aboutMarkdown(contentURL, baseURL string, fm *Frontmatter, text string) *About {
	base := strings.TrimRight(baseURL, "/")
	a := &About{Kind: "post", Site: base, Published: clip(fm.Published, 40)}
	if fm.InReplyTo || strings.Contains(fm.Type, "comment") {
		a.Kind = "comment"
	}
	title := head(fm.Title)
	a.Title = clip(plainText(title), maxAboutTitle)
	a.Opening = opening(text, title)
	if a.Kind == "post" {
		if addr := postpath.PageAddress(urlPath(contentURL)); addr != "" {
			a.Page = base + addr
		}
	}
	return a
}

// unquoteTitle is a frontmatter title without the YAML quotes some writers put
// round it.
func unquoteTitle(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if s, err := strconv.Unquote(v); err == nil {
			return s
		}
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	return v
}

var (
	mdImage   = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdLink    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdTag     = regexp.MustCompile(`</?[a-zA-Z][^>]*>|<!--.*?-->`)
	mdStrong  = regexp.MustCompile(`(\*\*|__)(\S(?:.*?\S)?)(\*\*|__)`)
	mdEmph    = regexp.MustCompile(`\*(\S(?:[^*]*?\S)?)\*`)
	bareURL   = regexp.MustCompile(`\s*<?https?://[^\s,;)>]+>?`)
	mdLead    = regexp.MustCompile(`^(?:>\s?|#{1,6}\s+|[-*+]\s+|\d+\.\s+)+`)
	mdRule    = regexp.MustCompile(`^(?:[-*_]\s*){3,}$`)
	manySpace = regexp.MustCompile(`\s+`)
)

// opening is the first words of a markdown body as plain text: no headings
// that repeat the title, code, images, markup or bare web addresses. It is for recognising the
// item, so what it cannot read it leaves out.
func opening(body, title string) string {
	var out []string
	n, fenced := 0, false
	for _, line := range strings.Split(head(body), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || line == "" || mdRule.MatchString(line) {
			continue
		}
		heading := strings.HasPrefix(line, "#")
		text := mdLink.ReplaceAllString(mdImage.ReplaceAllString(mdLead.ReplaceAllString(line, ""), ""), "$1")
		text = plainText(bareURL.ReplaceAllString(text, ""))
		if text == "" || (heading && len(out) == 0) || (len(out) == 0 && text == plainText(title)) {
			continue
		}
		out = append(out, text)
		if n += len(text); n > maxAboutOpening*2 {
			break
		}
	}
	return clip(strings.Join(out, " "), maxAboutOpening)
}

func plainText(s string) string {
	s = mdImage.ReplaceAllString(s, "")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdTag.ReplaceAllString(s, "")
	s = mdStrong.ReplaceAllString(s, "$2")
	s = mdEmph.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "`", "")
	// Control and formatting characters (a right-to-left override among them)
	// could make the page around the words read differently.
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == '\u200d' || r == '\ufe0f': // joined emoji
			return r
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(manySpace.ReplaceAllString(s, " "))
}

// head is the first maxAboutRead bytes of s.
func head(s string) string {
	if len(s) > maxAboutRead {
		s = strings.ToValidUTF8(s[:maxAboutRead], "")
	}
	return s
}

// clip shortens s to at most n characters, at a word where it can.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n-1])
	if i := strings.LastIndex(cut, " "); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.") + "…"
}
