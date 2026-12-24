// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/bundle"
	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/remote"
)

// Do the published pages suit the host they are on?
//
// A v5 site is drawn for a polis server or for plain files (bundle.Hosting),
// and when the owner has not said which, polis guessed. Only the published
// address can show whether the guess was right, so this asks it. ⛔ Warnings at
// most: every signature on the site is as good either way.

const onlyWhenPublished = "whether the pages suit their host can only be seen at the site's address: polis validate https://…"

// v5Mark is what every v5 page loads, whichever host it was drawn for.
const v5Mark = `/v5.js`

func (rr *Remote) checkRemoteHosting(r *Report, base string) {
	page, err := rr.fetch(base + "/")
	if err != nil {
		r.na("bundle.hosting", FamilyBundle, "the front page could not be read: "+err.Error())
		r.na("bundle.capabilities", FamilyBundle, "the front page could not be read, so there was nothing to compare")
		return
	}
	answers, known := rr.answersPQL(base)
	forFiles := bundle.DrawnForFiles([]byte(page))
	switch {
	case !strings.Contains(page, v5Mark):
		r.na("bundle.hosting", FamilyBundle, "the site's pages are not drawn by the v5 shape, the one that is drawn for its host")
	case !known:
		r.na("bundle.hosting", FamilyBundle, "the site did not say whether it answers queries (it refused, or could not be reached)")
	case forFiles && answers:
		r.warn("bundle.hosting", FamilyBundle, "the pages are drawn for plain files, and this address is a polis server that answers queries: the menu has less on it than it could", 1,
			"to draw them for a server, run `polis site set hosting server` where the site is rendered, and publish it again")
	case !forFiles && !answers:
		r.warn("bundle.hosting", FamilyBundle, "the pages are drawn for a polis server, and this address is plain files: the menu's comments and following lead to missing pages", 1,
			"to draw them for plain files, run `polis site set hosting static` where the site is rendered, and publish it again")
	case forFiles:
		r.pass("bundle.hosting", FamilyBundle, "the pages are drawn for plain files, and that is what this address is", 1)
	default:
		r.pass("bundle.hosting", FamilyBundle, "the pages are drawn for a polis server, and this address answers queries", 1)
	}
	rr.checkRemoteCapabilities(r, base, answers, known)
}

// checkRemoteCapabilities compares the site's capability descriptor with what
// the site does. ⚠️ No descriptor is unknown, never a fault: a plain-file site
// rendered by an earlier polis has none.
func (rr *Remote) checkRemoteCapabilities(r *Report, base string, answers, known bool) {
	const id = "bundle.capabilities"
	body, err := rr.fetch(base + "/api/capabilities")
	if err != nil {
		var st *remote.StatusError
		if errors.As(err, &st) && st.Code == http.StatusNotFound {
			r.na(id, FamilyBundle, "the site publishes no capability descriptor, so what it can do is unknown")
			return
		}
		r.na(id, FamilyBundle, "the capability descriptor could not be read: "+err.Error())
		return
	}
	var d struct {
		V          string              `json:"v"`
		AnswersPql *bool               `json:"answersPql"`
		Assumed    *capability.Assumed `json:"assumed"`
	}
	if json.Unmarshal([]byte(body), &d) != nil || d.V == "" {
		r.na(id, FamilyBundle, "/api/capabilities is not a capability descriptor (some hosts answer every address with a page)")
		return
	}
	if d.AnswersPql == nil {
		r.na(id, FamilyBundle, "the capability descriptor does not say whether the site answers queries: an earlier polis wrote it")
		return
	}
	says := "it answers queries"
	if !*d.AnswersPql {
		says = "it does not answer queries"
	}
	if d.Assumed != nil && d.Assumed.Host == capability.AssumedFiles {
		says += ", because polis took it to be plain files"
		if d.Assumed.Basis == capability.BasisChoice {
			says += " (the owner said so)"
		} else {
			says += " (a guess: the owner did not say)"
		}
	}
	switch {
	case !known:
		r.na(id, FamilyBundle, "the descriptor says "+says+"; the site did not say otherwise, or agree")
	case *d.AnswersPql != answers:
		r.warn(id, FamilyBundle, "the capability descriptor and the site disagree", 1, "the descriptor says "+says+", and the site does the opposite")
	default:
		r.pass(id, FamilyBundle, "the descriptor says "+says+", and that is what the site does", 1)
	}
}

// answersPQL asks the site one query, as JSON. known is false when the answer
// says nothing either way: a refusal, a server error, or no connection. ⚠️ It
// reads the body, not only the status: a host may answer every address with 200
// and a page.
func (rr *Remote) answersPQL(base string) (answers, known bool) {
	if rr.throttled != nil {
		return false, false
	}
	req, err := http.NewRequest(http.MethodGet, base+"/pql/all+posts+by+date", nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := rr.client.HTTPClient.Do(req)
	if err != nil {
		return false, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 ||
		resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return false, false
	}
	if resp.StatusCode != http.StatusOK {
		return false, true
	}
	var any map[string]json.RawMessage
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&any) == nil, true
}
