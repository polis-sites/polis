// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import (
	"bytes"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Where a site's pages will be published: a plain file host, or a polis server.
//
// ⭐ polis can never be sure. A render writes files, and what the owner does
// with them comes after. So there is a guess, and one command that overrides
// it (`polis site set hosting static|server`):
//
//   - An operator that serves the site itself (polis.pub) knows, and nothing
//     in the site's own settings changes that.
//   - Otherwise the owner's choice wins.
//   - With no choice, the program that renders guesses: a server other people
//     can reach is a server; the command line and `polis serve` on a person's
//     own computer guess plain files. ⚠️ Plain files is the safe way to be
//     wrong: a site drawn for plain files works on a server, with less on it,
//     and one drawn for a server has a menu of dead links on a file host.

// Hosting settings.
const (
	HostingAuto   = "auto"   // no choice: polis guesses
	HostingStatic = "static" // plain files: GitHub Pages, any file host
	HostingServer = "server" // a polis server answers queries at /pql/
)

// Hosting is where a render draws the site for, and how it knows.
type Hosting struct {
	Static bool // drawn for plain files
	Chosen bool // the owner said so; false when polis guessed, or an operator knows
}

// ResolveHosting decides where a render draws the site for. served is the
// rendering program's guess (true: a server other people can reach); operator
// is a service serving the site itself, which does not guess.
func ResolveHosting(site storage.Site, served, operator bool) Hosting {
	if operator {
		return Hosting{}
	}
	switch HostingChoice(site) {
	case HostingStatic:
		return Hosting{Static: true, Chosen: true}
	case HostingServer:
		return Hosting{Chosen: true}
	}
	return Hosting{Static: !served}
}

// HostingChoice is the owner's recorded choice, HostingAuto when there is none.
// An unreadable registry, or a value this build does not know, is no choice.
func HostingChoice(site storage.Site) string {
	reg, err := LoadRegistry(site)
	if err != nil {
		return HostingAuto
	}
	switch reg.Hosting {
	case HostingStatic, HostingServer:
		return reg.Hosting
	}
	return HostingAuto
}

// FilesAttr is on the body of every page a v5 render drew for plain files.
const FilesAttr = ` data-host="files"`

// DrawnForFiles reports whether a page's HTML was drawn for plain files.
func DrawnForFiles(page []byte) bool { return bytes.Contains(page, []byte(FilesAttr)) }
