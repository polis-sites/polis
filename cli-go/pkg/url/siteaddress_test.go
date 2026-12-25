// SPDX-License-Identifier: AGPL-3.0-only

package url

import (
	"strings"
	"testing"
)

func TestCheckSiteAddress(t *testing.T) {
	for _, ok := range []string{"https://a.example", "https://a.example/", "http://localhost:8080", "https://a.example:8443//"} {
		if err := CheckSiteAddress(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "a.example", "ftp://a.example", "https://", "https://a.example/blog", "https://a.example/blog/",
		"https://a.example?x=1", "https://a.example?", "https://a.example/#top", "https://me:hunter2@a.example",
		" https://a.example", "HTTPS://a.example",
	} {
		err := CheckSiteAddress(bad)
		if err == nil {
			t.Errorf("%q accepted", bad)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("the refusal repeats a password: %v", err)
		}
	}
}
