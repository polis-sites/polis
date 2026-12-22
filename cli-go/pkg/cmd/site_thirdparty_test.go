// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// `polis site set fonts|widget|following-latest` records the choice and
// renders the site with it.
func TestSiteSetThirdPartyRecordsTheChoiceAndRenders(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://alice.example", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	prevDataDir, prevJSON := dataDir, jsonOutput
	t.Cleanup(func() { dataDir, jsonOutput = prevDataDir, prevJSON })
	dataDir, jsonOutput = dir, false
	t.Setenv("POLIS_BASE_URL", "https://alice.example")

	handleSite([]string{"set", "fonts", "site"})
	handleSite([]string{"set", "widget", "off"})
	handleSite([]string{"set", "following-latest", "off"})

	tp := bundle.LoadThirdParty(storage.At(dir))
	if tp.Fonts != bundle.FontsSite || tp.Widget || tp.FollowingLatest {
		t.Fatalf("choices = %+v", tp)
	}
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatalf("the site was not rendered: %v", err)
	}
	for _, not := range []string{"polis.pub/widget-", "fonts.googleapis.com", "fonts.gstatic.com"} {
		if strings.Contains(string(page), not) {
			t.Errorf("the page still names %s", not)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "fonts", "fonts.css")); err != nil {
		t.Errorf("the site's fonts were not written: %v", err)
	}
	if err := bundle.SetThirdParty(storage.At(dir), "widget", "maybe"); err == nil {
		t.Error("a value the setting does not take was accepted")
	}
}

// With DISCOVERY_SERVICE_URL=none the command's render leaves polis.pub's
// widget off the pages, and `polis site set widget on` puts it back: the
// owner's explicit choice is honoured.
func TestARenderWithNoDiscoveryServiceLeavesTheWidgetOut(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://alice.example", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	prevDataDir, prevJSON := dataDir, jsonOutput
	t.Cleanup(func() { dataDir, jsonOutput = prevDataDir, prevJSON })
	dataDir, jsonOutput = dir, false
	t.Setenv("POLIS_BASE_URL", "https://alice.example")
	t.Setenv("DISCOVERY_SERVICE_URL", "none")

	page := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			t.Fatalf("the site was not rendered: %v", err)
		}
		return string(data)
	}
	handleSite([]string{"set", "following-latest", "on"})
	if strings.Contains(page(), "polis.pub/widget-") {
		t.Error("with the discovery service off, the page still loads polis.pub's widget")
	}
	handleSite([]string{"set", "widget", "on"})
	if !strings.Contains(page(), "polis.pub/widget-") {
		t.Error("the owner set the widget on explicitly, and the page has none")
	}
}
