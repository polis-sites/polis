// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// widgetSite is a site as init made it, with the widget setting given ("" for
// a site made before init started one with it off).
func widgetSite(t *testing.T, widget string) storage.Site {
	t.Helper()
	s := storage.At(t.TempDir())
	if _, err := site.Init(s, site.InitOptions{Author: "A", WidgetOff: widget == "off"}); err != nil {
		t.Fatal(err)
	}
	if widget == "on" {
		if err := bundle.SetThirdParty(s, "widget", "on"); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// register offers the widget at a new site's first registration, naming the
// script the pages would load, and a yes is the only thing that turns it on.
func TestRegisterOffersTheWidgetOnceToANewSite(t *testing.T) {
	for _, tc := range []struct {
		answer string
		want   bool
	}{{"y\n", true}, {"yes\n", true}, {"n\n", false}, {"\n", false}, {"", false}} {
		var out bytes.Buffer
		got := offerWidget(widgetSite(t, "off"), true, true, strings.NewReader(tc.answer), &out)
		if got != tc.want {
			t.Errorf("answer %q: turned on = %v, want %v", tc.answer, got, tc.want)
		}
		if !strings.Contains(out.String(), "https://polis.pub/widget-") || !strings.Contains(out.String(), "integrity hash") {
			t.Errorf("the question should name the script and its integrity pin: %q", out.String())
		}
		if !tc.want && !strings.Contains(out.String(), "polis site set widget on") {
			t.Errorf("answer %q: should say how to turn it on later: %q", tc.answer, out.String())
		}
	}
}

// With nobody to ask, register asks nothing and turns nothing on; it says how.
func TestRegisterWithNobodyToAskLeavesTheWidgetOff(t *testing.T) {
	var out bytes.Buffer
	if offerWidget(widgetSite(t, "off"), true, false, strings.NewReader("y\n"), &out) {
		t.Error("turned the widget on with nobody asked")
	}
	if strings.Contains(out.String(), "?") || !strings.Contains(out.String(), "polis site set widget on") {
		t.Errorf("should say how to turn it on, and ask nothing: %q", out.String())
	}
}

// Nothing is said to a site registered before, to one that never chose (an
// existing site, widget on) or to one turned on.
func TestRegisterSaysNothingAboutTheWidgetOtherwise(t *testing.T) {
	for _, tc := range []struct {
		name   string
		widget string
		first  bool
	}{{"registered before", "off", false}, {"never chose", "", true}, {"turned on", "on", true}} {
		var out bytes.Buffer
		if offerWidget(widgetSite(t, tc.widget), tc.first, true, strings.NewReader("y\n"), &out) || out.Len() != 0 {
			t.Errorf("%s: offered the widget: %q", tc.name, out.String())
		}
	}
}
