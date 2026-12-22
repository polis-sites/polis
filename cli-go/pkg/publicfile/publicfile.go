// SPDX-License-Identifier: AGPL-3.0-only

// Package publicfile is the one rule for which files of a site a reader may
// fetch: what the self-hosted serve handler answers, and what a remote
// instance's static deploy publishes.
//
// ⛔ THEY MUST AGREE, AND THAT IS WHY THIS IS A PACKAGE. The deploy once
// applied only the private-name denial, so anything else in the site
// directory (notes.txt, backup.tar.gz, site.sqlite, README, an old export zip)
// became public on Vercel although serve would never have answered it. A
// deploy is a publication, so it must not be wider than serving.
package publicfile

import (
	"path"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/privatepath"
)

// ServedExtensions are the extensions a site's files are served with.
//
// `.js` is here because the v4 shape installs `/stream.js` at the site root;
// without it the stream controller never loads. `.woff2` is here for a site
// that serves its own fonts (/fonts/, pkg/webfont) rather than Google's: a
// font file is not script.
var ServedExtensions = map[string]bool{
	".html": true, ".css": true, ".js": true, ".json": true,
	".jsonl": true, ".md": true, ".svg": true, ".xml": true,
	".woff2": true,
}

// ScriptCapableExtensions are the members of ServedExtensions a browser may
// execute as script from a site's own origin. ⚠️ `.svg` counts: it is served as
// image/svg+xml and can carry script. ⚠️ So does `.xml`: a browser runs script
// in an XML document through an XHTML or SVG element, or a stylesheet it names;
// polis's own (the sitemap, the feed, the licence terms) carry neither. On polis.pub no tenant may hold one that
// polis did not ship (serve.ScriptCapableExtensions explains why; Patrol
// reports one).
var ScriptCapableExtensions = map[string]bool{".js": true, ".svg": true, ".xml": true}

// RootFiles are files served by EXACT NAME, whatever their extension, with
// their type: robots.txt because a protocol names it, and the font licences
// (one per family a site may be served, pkg/webfont) because the SIL Open Font License asks that the licence travel with
// the fonts, and a site serving its own fonts (/fonts/, pkg/webfont) serves
// them. ⛔ Never `.txt` as an extension: a stray notes.txt in a site directory
// must not become public.
var RootFiles = map[string]string{
	"robots.txt":                    "text/plain; charset=utf-8",
	"fonts/OFL-Inter.txt":           "text/plain; charset=utf-8",
	"fonts/OFL-Newsreader.txt":      "text/plain; charset=utf-8",
	"fonts/OFL-JetBrainsMono.txt":   "text/plain; charset=utf-8",
	"fonts/OFL-SpaceGrotesk.txt":    "text/plain; charset=utf-8",
	"fonts/OFL-PlayfairDisplay.txt": "text/plain; charset=utf-8",
	"fonts/OFL-Lora.txt":            "text/plain; charset=utf-8",
	"fonts/OFL-IBMPlexSans.txt":     "text/plain; charset=utf-8",
	"fonts/OFL-SourceSerif4.txt":    "text/plain; charset=utf-8",
	// The v5 link preview image (render.ShareCardKey). By exact name, so no
	// other PNG in a site directory becomes public. Not script-capable.
	"og.png": "image/png",
}

// ExtensionlessServed reports whether an extensionless file may be served at
// key. ⭐ Only under .well-known/ (.well-known/polis): anywhere else an
// extensionless file is a key, a git internal or a dotfile far more often
// than it is content.
func ExtensionlessServed(key string) bool { return strings.HasPrefix(key, ".well-known/") }

// Servable reports whether the file at the site-relative key may be fetched
// by a reader. A private name in any segment is never servable.
func Servable(key string) bool {
	if key == "" || privatepath.Denied(key) {
		return false
	}
	if _, ok := RootFiles[key]; ok {
		return true
	}
	ext := path.Ext(key)
	if ext == "" {
		return ExtensionlessServed(key)
	}
	return ServedExtensions[ext]
}
