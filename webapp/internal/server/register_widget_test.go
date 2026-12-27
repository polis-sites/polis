// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// The register answer says whether the pages carry polis.pub's widget: off for
// a site polis init made, on for one that never chose.
func TestTheRegisterAnswerSaysWhetherTheWidgetIsOn(t *testing.T) {
	for _, tc := range []struct {
		name      string
		widgetOff bool
		dsOff     bool
		want      string
	}{{"new site", true, false, "off"}, {"never chose", false, false, "on"}, {"never chose, no discovery service", false, true, "off"}} {
		s := storage.At(t.TempDir())
		if _, err := site.Init(s, site.InitOptions{Author: "A", WidgetOff: tc.widgetOff}); err != nil {
			t.Fatal(err)
		}
		if got := widgetState(s, tc.dsOff); got != tc.want {
			t.Errorf("%s: widget = %q, want %q", tc.name, got, tc.want)
		}
	}
}
