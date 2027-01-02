// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import "testing"

func TestVersionLaterComparesNumbersNotText(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.24", "0.3.23", true}, {"0.3.10", "0.3.9", true}, {"1.0", "0.9.9", true}, {"0.3.1", "0.3", true},
		{"0.3.23", "0.3.23", false}, {"0.3.9", "0.3.10", false}, {"0.3", "0.3.0", false},
		{"", "0.3.23", false}, {"custom", "0.3.23", false}, {"0.4.x", "0.3.23", false},
	} {
		if got := versionLater(c.a, c.b); got != c.want {
			t.Errorf("versionLater(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
