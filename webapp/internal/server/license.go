// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/render"
	"github.com/polis-sites/polis/cli-go/pkg/site"
)

// licenseSettings describes the site's current terms for the settings screen.
//
// Always returns a value, never nil, and always carries `stated`. "This site
// says nothing" and "the field is missing" have to stay distinguishable in the
// UI: the first deserves a prompt to choose, the second is a bug.
func (s *Server) licenseSettings() map[string]interface{} {
	out := map[string]interface{}{"stated": false}

	terms, err := site.SiteTerms(s.Site())
	if err != nil || terms == nil {
		return out
	}
	out["stated"] = true
	out["profile"] = terms.Profile
	out["content_usage"] = license.ContentUsage(terms)
	out["summary"] = render.TermsSummary(terms)
	out["terms_url"] = terms.Terms
	out["asserted"] = terms.Asserted
	return out
}

// handleSiteLicense states or withdraws the site's terms.
//
// ⚠️ This signs with the site's key on the owner's behalf, which is why it is
// an owner-authenticated route and why the CHOICE always comes from the user.
// The server never picks a profile — it applies the one it was handed. An
// operator-chosen licence would be the operator speaking for the author, in her
// name, under her key.
//
// Stating terms is not retroactive and this endpoint does not pretend
// otherwise: already-published works keep the terms they were signed with. Only
// works published after this call carry the new ones.
func (s *Server) handleSiteLicense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Profile string `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// One implementation, the CLI's too: it refuses an empty or unknown profile
	// (withdrawal must be named), signs or withdraws, and renders the site so
	// every page that states its terms states these.
	_, err := ops.SetTerms(r.Context(), ops.TermsSite{
		Site:        s.Site(),
		BaseURL:     s.GetBaseURL(),
		PrivateKey:  s.PrivateKey,
		NewRenderer: func() (ops.SiteRenderer, error) { return s.newPageRenderer() },
		Emit:        s.LogEvent,
		Warn:        s.LogError,
	}, req.Profile)
	if errors.Is(err, ops.ErrTermsRefused) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		s.LogError("set terms: %v", err)
		http.Error(w, "Failed to change the terms of use", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "success",
		"license": s.licenseSettings(),
	})
}
