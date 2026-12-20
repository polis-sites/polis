// SPDX-License-Identifier: AGPL-3.0-only

// Package webfont is the v5 shape's own copy of its default fonts (Inter,
// Newsreader and JetBrains Mono), for a site that serves its fonts itself
// rather than from Google Fonts.
//
// ⭐ The files are Google Fonts' own latin and latin-ext subsets of each
// family's variable font, so a page drawn from them looks the same as one
// drawn from Google. All three families are under the SIL Open Font License
// 1.1, which allows redistribution with the licence: each family's OFL text
// ships beside its files (files/OFL-*.txt), is written into the site beside
// them, and is named at the top of the stylesheet.
//
// ⚠️ Only these three. A theme that names another catalog family (Lora,
// Space Grotesk, …) draws it in the family's fallback stack when the site
// serves its own fonts: shipping every catalog family would put megabytes
// into every binary for a choice few sites make.
//
// ⚠️ Not in the bundle's reference payload, deliberately: that payload is
// installed into every site's .polis/bundles/, and these files are written
// only into a site that asks for them.
package webfont

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

//go:embed files
var files embed.FS

// Dir is where the fonts are written in a site, and served from: /fonts/.
const Dir = "fonts"

// StylesheetKey is the stylesheet that declares them, site-relative.
const StylesheetKey = Dir + "/fonts.css"

// Version moves when a file here changes, so a page's address for the
// stylesheet changes with it.
const Version = "1"

// Families are the families this package serves.
var Families = []string{"Inter", "Newsreader", "JetBrains Mono"}

// face is one @font-face rule.
type face struct {
	family, style, weight, file, subset string
}

// The unicode ranges are Google Fonts' own for each subset.
const (
	latinRange    = "U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+0304, U+0308, U+0329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD"
	latinExtRange = "U+0100-02BA, U+02BD-02C5, U+02C7-02CC, U+02CE-02D7, U+02DD-02FF, U+0304, U+0308, U+0329, U+1D00-1DBF, U+1E00-1E9F, U+1EF2-1EFF, U+2020, U+20A0-20AB, U+20AD-20C4, U+2113, U+2C60-2C7F, U+A720-A7FF"
)

var faces = []face{
	{"Inter", "normal", "400 700", "inter-latin-ext.woff2", "latin-ext"},
	{"Inter", "normal", "400 700", "inter-latin.woff2", "latin"},
	{"Newsreader", "normal", "400 700", "newsreader-latin-ext.woff2", "latin-ext"},
	{"Newsreader", "normal", "400 700", "newsreader-latin.woff2", "latin"},
	{"Newsreader", "italic", "400 500", "newsreader-italic-latin-ext.woff2", "latin-ext"},
	{"Newsreader", "italic", "400 500", "newsreader-italic-latin.woff2", "latin"},
	{"JetBrains Mono", "normal", "400 500", "jetbrains-mono-latin-ext.woff2", "latin-ext"},
	{"JetBrains Mono", "normal", "400 500", "jetbrains-mono-latin.woff2", "latin"},
}

// Stylesheet is fonts.css: an @font-face rule per file, each pointing at the
// file beside it.
func Stylesheet() string { return StylesheetAt("/"+Dir, "") }

// StylesheetAt is the stylesheet with each file addressed under base (with
// "?v=<version>" when version is set), for the families named, or every
// family when none is. ⭐ The owner app serves the fonts from its own files
// (/_/v5/fonts/) with this; a site's fonts.css is Stylesheet.
func StylesheetAt(base, version string, families ...string) string {
	want := func(family string) bool {
		if len(families) == 0 {
			return true
		}
		for _, f := range families {
			if f == family {
				return true
			}
		}
		return false
	}
	query := ""
	if version != "" {
		query = "?v=" + version
	}
	var b strings.Builder
	b.WriteString("/* The site's own copy of its fonts: Inter, Newsreader and JetBrains Mono,\n" +
		"   each under the SIL Open Font License 1.1 (OFL-Inter.txt, OFL-Newsreader.txt and\n" +
		"   OFL-JetBrainsMono.txt in this directory). Written by polis; rendering rewrites it. */\n")
	for _, f := range faces {
		if !want(f.family) {
			continue
		}
		rng := latinRange
		if f.subset == "latin-ext" {
			rng = latinExtRange
		}
		fmt.Fprintf(&b, "/* %s */\n@font-face {\n  font-family: '%s';\n  font-style: %s;\n  font-weight: %s;\n  font-display: swap;\n  src: url(%s/%s%s) format('woff2');\n  unicode-range: %s;\n}\n",
			f.subset, f.family, f.style, f.weight, base, f.file, query, rng)
	}
	return b.String()
}

// Has reports whether family is one this package serves.
func Has(family string) bool {
	for _, f := range Families {
		if f == family {
			return true
		}
	}
	return false
}

// Files lists the shipped files' names (fonts and licences), sorted.
func Files() []string {
	entries, _ := fs.ReadDir(files, "files")
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// File returns a shipped file's bytes.
func File(name string) ([]byte, error) {
	return files.ReadFile("files/" + name)
}

// Install writes the fonts, their licences and the stylesheet into the site's
// fonts/ directory. A file already holding the same bytes is left alone, so a
// render does not rewrite 600 KB each time.
func Install(site storage.Site) error {
	ctx := context.Background()
	put := func(key string, data []byte) error {
		if old, err := site.Store().Get(ctx, key); err == nil && bytes.Equal(old, data) {
			return nil
		}
		if err := site.Store().Put(ctx, key, data, storage.Rebuildable()); err != nil {
			return fmt.Errorf("write %s: %w", key, err)
		}
		return nil
	}
	for _, name := range Files() {
		data, err := File(name)
		if err != nil {
			return err
		}
		if err := put(Dir+"/"+name, data); err != nil {
			return err
		}
	}
	return put(StylesheetKey, []byte(Stylesheet()))
}
