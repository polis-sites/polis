// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
)

const (
	forFilesPage  = `<body` + bundle.FilesAttr + `><script src="/v5.js"></script>`
	forServerPage = `<body><script src="/v5.js"></script>`

	filesDescriptor  = `{"v":"1","answersPql":false,"assumed":{"host":"plain-files","basis":"guess"}}`
	serverDescriptor = `{"v":"1","answersPql":true}`
)

// Every pairing of how the pages were drawn, what the host does, and what the
// descriptor says.
func TestValidateComparesThePagesAndTheDescriptorWithTheHost(t *testing.T) {
	const queryJSON, homePage, missing, broken = "json", "page", "404", "503"
	for _, tc := range []struct {
		name, page, query, descriptor string
		hosting, capabilities         Outcome
		tells                         string
	}{
		{"files on a file host", forFilesPage, missing, filesDescriptor, OutcomePassed, OutcomePassed, ""},
		{"server on a server", forServerPage, queryJSON, serverDescriptor, OutcomePassed, OutcomePassed, ""},
		{"server pages on a file host, no descriptor", forServerPage, missing, "", OutcomeWarning, OutcomeNotApplicable, "hosting static"},
		{"files pages on a server", forFilesPage, queryJSON, filesDescriptor, OutcomeWarning, OutcomeWarning, "hosting server"},
		{"a host that answers everything with its home page", forServerPage, homePage, homePage, OutcomeWarning, OutcomeNotApplicable, "hosting static"},
		{"a server in trouble says nothing either way", forFilesPage, broken, filesDescriptor, OutcomeNotApplicable, OutcomeNotApplicable, ""},
		{"an earlier polis's descriptor", forServerPage, queryJSON, `{"v":"1","hasPublicApi":true}`, OutcomePassed, OutcomeNotApplicable, ""},
		{"not a v5 site", `<html>`, queryJSON, serverDescriptor, OutcomeNotApplicable, OutcomePassed, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/":
					_, _ = fmt.Fprint(w, tc.page)
				case strings.HasPrefix(r.URL.Path, "/pql/") && tc.query == queryJSON:
					_, _ = fmt.Fprint(w, `{"items":[]}`)
				case strings.HasPrefix(r.URL.Path, "/pql/") && tc.query == homePage:
					_, _ = fmt.Fprint(w, tc.page)
				case strings.HasPrefix(r.URL.Path, "/pql/") && tc.query == broken:
					w.WriteHeader(http.StatusServiceUnavailable)
				case r.URL.Path == "/api/capabilities" && tc.descriptor == homePage:
					_, _ = fmt.Fprint(w, tc.page)
				case r.URL.Path == "/api/capabilities" && tc.descriptor != "":
					_, _ = fmt.Fprint(w, tc.descriptor)
				default:
					http.NotFound(w, r)
				}
			}))
			defer ts.Close()
			r := &Report{}
			NewRemote().checkRemoteHosting(r, ts.URL)
			h, c := checkByID(t, r, "bundle.hosting"), checkByID(t, r, "bundle.capabilities")
			if h.Outcome != tc.hosting || c.Outcome != tc.capabilities {
				t.Errorf("hosting %s (%s%s), capabilities %s (%s%s)", h.Outcome, h.Detail, h.Reason, c.Outcome, c.Detail, c.Reason)
			}
			if tc.tells != "" && !strings.Contains(strings.Join(h.Findings, " "), "polis site set "+tc.tells) {
				t.Errorf("the owner is not told the command: %v", h.Findings)
			}
			if !r.OK() {
				t.Error("a page drawn for another host failed the site; it is a warning at most")
			}
		})
	}
}
