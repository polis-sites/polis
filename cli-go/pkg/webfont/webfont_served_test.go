// SPDX-License-Identifier: AGPL-3.0-only

package webfont

import (
	"bytes"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/publicfile"
)

// Every file polis writes into a site's fonts/ directory is one a reader can
// fetch: the fonts, and their licences, which the SIL Open Font License asks
// to travel with them. A new font family's licence that is not added to
// publicfile.RootFiles would be written and never served.
func TestEveryShippedFontFileIsServed(t *testing.T) {
	licences := 0
	for _, name := range FilesFor(Families...) {
		key := path.Join(Dir, name)
		if !publicfile.Servable(key) {
			t.Errorf("%s is written into the site but not served", key)
		}
		if strings.HasSuffix(name, ".txt") {
			licences++
		}
	}
	if licences != len(Families) {
		t.Errorf("found %d licence files for %d families", licences, len(Families))
	}
	// The licences are served by exact name, never as an extension.
	for _, key := range []string{"fonts/notes.txt", "notes.txt", "fonts/OFL-Other.txt"} {
		if publicfile.Servable(key) {
			t.Errorf("%s is servable: .txt must never be served by extension", key)
		}
	}
}

// Every file a stylesheet names is shipped and is a WOFF2 font, every family
// has its licence, and nothing ships that no stylesheet names.
func TestEveryFontFileIsShippedNamedAndLicensed(t *testing.T) {
	all := append(append([]string{}, Families...), ApexFamilies...)
	css := StylesheetAt("/x", "", all...)
	named := map[string]bool{}
	for _, m := range regexp.MustCompile(`url\(/x/([^)]+)\)`).FindAllStringSubmatch(css, -1) {
		named[m[1]] = true
		data, err := File(m[1])
		if err != nil {
			t.Errorf("the stylesheet names %s, which is not shipped", m[1])
			continue
		}
		if !bytes.HasPrefix(data, []byte("wOF2")) {
			t.Errorf("%s is not a WOFF2 font", m[1])
		}
	}
	for _, f := range all {
		if !strings.Contains(css, "font-family: '"+f+"';") {
			t.Errorf("no rule declares %s", f)
		}
		if _, err := File(licence[f]); err != nil {
			t.Errorf("%s has no licence shipped beside it", f)
		}
		if !strings.Contains(css, licence[f]) {
			t.Errorf("the stylesheet does not name %s's licence", f)
		}
	}
	for _, name := range Files() {
		if strings.HasSuffix(name, ".woff2") && !named[name] {
			t.Errorf("%s ships but no stylesheet names it", name)
		}
	}
}

// A site is written only the families its pages draw in, JetBrains Mono
// always, and its stylesheet names nothing it was not written.
func TestASiteIsWrittenOnlyTheFamiliesItUses(t *testing.T) {
	got := SiteFamilies("Lora", "Inter", "Lora", "Comic Sans MS", "content")
	if strings.Join(got, ",") != "Inter,JetBrains Mono,Lora" {
		t.Errorf("SiteFamilies = %v", got)
	}
	files := FilesFor(got...)
	for _, f := range files {
		if strings.Contains(f, "newsreader") || strings.Contains(f, "fredoka") {
			t.Errorf("a site drawing in %v is written %s", got, f)
		}
	}
	held := map[string]bool{}
	for _, f := range files {
		held[f] = true
	}
	for _, m := range regexp.MustCompile(`url\(/fonts/([^)]+)\)`).FindAllStringSubmatch(Stylesheet(got...), -1) {
		if !held[m[1]] {
			t.Errorf("the stylesheet names %s, which the site is not written", m[1])
		}
	}
	if StylesheetVersion(Stylesheet(got...)) == StylesheetVersion(Stylesheet("Inter")) {
		t.Error("two different stylesheets share a version")
	}
}
