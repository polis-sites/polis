// SPDX-License-Identifier: AGPL-3.0-only

package webfont

import (
	"path"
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
	for _, name := range Files() {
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
