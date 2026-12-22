// SPDX-License-Identifier: AGPL-3.0-only

// Package webfont is polis's own copy of the web fonts its pages draw in, so
// a reader's browser fetches them from the site it is reading and from no one
// else (Google Fonts used to serve them, and so learned of every page view).
//
// ⭐ The files are Google Fonts' own latin and latin-ext subsets of each
// family's variable font (a static instance where the page needs only one),
// so a page drawn from them looks the same as one drawn from Google. Every
// family is under the SIL Open Font License 1.1, which allows redistribution
// with the licence: each family's OFL text ships beside its files
// (files/OFL-*.txt), is written into the site beside them, and is named at
// the top of the stylesheet.
//
// ⭐ Two sets. Families is the v5 font catalog (theme.V5Fonts): what a site's
// pages may be served, and a site is written only the families its theme
// names (SiteFamilies), so a site does not carry a megabyte and a half of
// fonts it never draws in. ApexFamilies are drawn only on polis.pub's own
// pages and are never written into a site.
//
// ⚠️ Not in the bundle's reference payload, deliberately: that payload is
// installed into every site's .polis/bundles/; these files are written into a
// site's public fonts/ directory by a render.
package webfont

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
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

// Version moves when a file here changes, so an address naming it changes
// with it.
const Version = "2"

// Families are the families a site may be served: the v5 font catalog,
// in the order a stylesheet declares them.
var Families = []string{"Inter", "Newsreader", "JetBrains Mono", "Space Grotesk", "Playfair Display", "Lora", "IBM Plex Sans", "Source Serif 4"}

// ApexFamilies are drawn only on polis.pub's own pages.
var ApexFamilies = []string{"Fredoka", "Archivo"}

// licence is each family's OFL text, beside its files.
var licence = map[string]string{
	"Inter":            "OFL-Inter.txt",
	"Newsreader":       "OFL-Newsreader.txt",
	"JetBrains Mono":   "OFL-JetBrainsMono.txt",
	"Space Grotesk":    "OFL-SpaceGrotesk.txt",
	"Playfair Display": "OFL-PlayfairDisplay.txt",
	"Lora":             "OFL-Lora.txt",
	"IBM Plex Sans":    "OFL-IBMPlexSans.txt",
	"Source Serif 4":   "OFL-SourceSerif4.txt",
	"Fredoka":          "OFL-Fredoka.txt",
	"Archivo":          "OFL-Archivo.txt",
}

// face is one @font-face rule. weight is the range the file draws (its
// weight axis, or its one weight), so no weight a page asks for is
// synthesised; stretch is set only for a file drawn at one width.
type face struct {
	family, style, weight, stretch, file, subset string
}

// The unicode ranges are Google Fonts' own for each subset.
const (
	latinRange    = "U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+0304, U+0308, U+0329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD"
	latinExtRange = "U+0100-02BA, U+02BD-02C5, U+02C7-02CC, U+02CE-02D7, U+02DD-02FF, U+0304, U+0308, U+0329, U+1D00-1DBF, U+1E00-1E9F, U+1EF2-1EFF, U+2020, U+20A0-20AB, U+20AD-20C4, U+2113, U+2C60-2C7F, U+A720-A7FF"
)

// faces is every file, latin-ext before latin as Google orders them.
var faces = func() []face {
	type file struct{ family, style, weight, stretch, stem string }
	var out []face
	for _, f := range []file{
		{"Inter", "normal", "100 900", "", "inter"},
		{"Newsreader", "normal", "200 800", "", "newsreader"},
		{"Newsreader", "italic", "200 800", "", "newsreader-italic"},
		{"JetBrains Mono", "normal", "400 800", "", "jetbrains-mono"},
		{"Space Grotesk", "normal", "300 700", "", "space-grotesk"},
		{"Playfair Display", "normal", "400 900", "", "playfair-display"},
		{"Playfair Display", "italic", "400 900", "", "playfair-display-italic"},
		{"Lora", "normal", "400 700", "", "lora"},
		{"Lora", "italic", "400 700", "", "lora-italic"},
		{"IBM Plex Sans", "normal", "100 700", "", "ibm-plex-sans"},
		{"Source Serif 4", "normal", "200 900", "", "source-serif-4"},
		{"Source Serif 4", "italic", "200 900", "", "source-serif-4-italic"},
		{"Fredoka", "normal", "300 700", "", "fredoka"},
		{"Archivo", "normal", "900", "125%", "archivo"},
	} {
		for _, subset := range []string{"latin-ext", "latin"} {
			out = append(out, face{f.family, f.style, f.weight, f.stretch, f.stem + "-" + subset + ".woff2", subset})
		}
	}
	return out
}()

// SiteFamilies is the families a site's pages draw in, from the names its
// theme gives (a font token's value, say): each family of the catalog named,
// once, in catalog order, and JetBrains Mono always (dates and code). A name
// the catalog does not have is not a family here.
func SiteFamilies(names ...string) []string {
	want := map[string]bool{"JetBrains Mono": true}
	for _, n := range names {
		want[n] = true
	}
	var out []string
	for _, f := range Families {
		if want[f] {
			out = append(out, f)
		}
	}
	return out
}

// Stylesheet is a site's fonts.css for the families named: an @font-face
// rule per file, each pointing at the file beside it under /fonts/.
func Stylesheet(families ...string) string { return StylesheetAt("/"+Dir, "", families...) }

// StylesheetAt is the stylesheet with each file addressed under base (with
// "?v=<version>" when version is set), for the families named, or every site
// family (Families) when none is. ⭐ The owner app and polis.pub's own pages
// serve the fonts from the binary's files with this; a site's fonts.css is
// Stylesheet.
func StylesheetAt(base, version string, families ...string) string {
	if len(families) == 0 {
		families = Families
	}
	want := map[string]bool{}
	for _, f := range families {
		want[f] = true
	}
	query := ""
	if version != "" {
		query = "?v=" + version
	}
	var named, licences []string
	for _, f := range append(append([]string{}, Families...), ApexFamilies...) {
		if want[f] {
			named = append(named, f)
			licences = append(licences, licence[f])
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "/* polis's own copy of these fonts: %s,\n"+
		"   each under the SIL Open Font License 1.1 (%s in this directory).\n"+
		"   Written by polis; rendering rewrites it. */\n", strings.Join(named, ", "), strings.Join(licences, ", "))
	for _, f := range faces {
		if !want[f.family] {
			continue
		}
		rng := latinRange
		if f.subset == "latin-ext" {
			rng = latinExtRange
		}
		stretch := ""
		if f.stretch != "" {
			stretch = "  font-stretch: " + f.stretch + ";\n"
		}
		fmt.Fprintf(&b, "/* %s */\n@font-face {\n  font-family: '%s';\n  font-style: %s;\n  font-weight: %s;\n%s  font-display: swap;\n  src: url(%s/%s%s) format('woff2');\n  unicode-range: %s;\n}\n",
			f.subset, f.family, f.style, f.weight, stretch, base, f.file, query, rng)
	}
	return b.String()
}

// StylesheetVersion is a short hash of a stylesheet's bytes: the version its
// address carries, so an address changes whenever what it names does.
func StylesheetVersion(css string) string {
	sum := sha256.Sum256([]byte(css))
	return hex.EncodeToString(sum[:])[:16]
}

// Files lists every shipped file's name (fonts and licences), sorted.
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

// FilesFor lists the files of the families named (fonts and licences), sorted.
func FilesFor(families ...string) []string {
	want := map[string]bool{}
	for _, f := range families {
		want[f] = true
	}
	var names []string
	for _, f := range faces {
		if want[f.family] {
			names = append(names, f.file)
		}
	}
	for f, l := range licence {
		if want[f] {
			names = append(names, l)
		}
	}
	sort.Strings(names)
	return names
}

// File returns a shipped file's bytes.
func File(name string) ([]byte, error) {
	return files.ReadFile("files/" + name)
}

// Install writes the families' fonts, their licences and the stylesheet
// declaring them into the site's fonts/ directory (every site family when
// none is named). A file already holding
// the same bytes is left alone, so a render does not rewrite each font every
// time. ⚠️ A family the site stopped using keeps its files (nothing names
// them); only the stylesheet decides what a page loads.
func Install(site storage.Site, families ...string) error {
	if len(families) == 0 {
		families = Families
	}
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
	for _, name := range FilesFor(families...) {
		data, err := File(name)
		if err != nil {
			return err
		}
		if err := put(Dir+"/"+name, data); err != nil {
			return err
		}
	}
	return put(StylesheetKey, []byte(Stylesheet(families...)))
}
