// SPDX-License-Identifier: AGPL-3.0-only

package csp

import (
	"strings"
	"testing"
)

// ⛔ The full policy is byte for byte the one deployments' static routing and
// polis.pub already carry.
func TestTenantContentIsUnchanged(t *testing.T) {
	const want = "default-src 'self'; script-src 'self' https://polis.pub; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; img-src 'self' data: https:; font-src 'self' data: https://fonts.gstatic.com; connect-src 'self' https://polis.pub https://*.polis.pub; frame-src 'none'; frame-ancestors 'self' https://polis.pub https://*.polis.pub; object-src 'none'; base-uri 'self'; form-action 'self'"
	if got := TenantContent(); got != want {
		t.Errorf("TenantContent changed:\n got %s\nwant %s", got, want)
	}
}

// A site that uses no third party is served a policy that names none.
func TestTenantContentForAllowsOnlyTheOriginsUsed(t *testing.T) {
	none := TenantContentFor(Origins{})
	for _, origin := range []string{"googleapis", "gstatic", "polis.pub"} {
		if strings.Contains(none, origin) {
			t.Errorf("a site using no third party is allowed %s: %s", origin, none)
		}
	}
	fonts := TenantContentFor(Origins{GoogleFonts: true})
	if !strings.Contains(fonts, "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com") ||
		!strings.Contains(fonts, "font-src 'self' data: https://fonts.gstatic.com") || strings.Contains(fonts, "polis.pub") {
		t.Errorf("Google Fonts alone: %s", fonts)
	}
	widget := TenantContentFor(Origins{Widget: true})
	if !strings.Contains(widget, "script-src 'self' https://polis.pub") || strings.Contains(widget, "googleapis") ||
		!strings.Contains(widget, "connect-src 'self' https://polis.pub https://*.polis.pub") {
		t.Errorf("the widget alone: %s", widget)
	}
	network := TenantContentFor(Origins{PolisNetwork: true})
	if strings.Contains(network, "script-src 'self' https://polis.pub") || !strings.Contains(network, "connect-src 'self' https://polis.pub https://*.polis.pub") {
		t.Errorf("the following page's fetches alone: %s", network)
	}
}
