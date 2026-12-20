// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"strconv"

	"github.com/polis-sites/polis/webapp/internal/api"
)

// The per-client limit on every public API route.
//
// ⭐ ONE PLACE: the owner gate charges a request the moment it decides the
// route is public, so a route cannot be public and unlimited. What a route
// costs is its budget, declared with it in ownergate.go. ⛔ No handler behind
// the gate charges one of these budgets again. (/v1/query is the one caller
// that reaches a public read without passing the gate as one; it charges the
// reads budget itself, see apiQuery.)
//
// ⛔ The client is clientKey's answer: the address the deployment's own proxy
// reports, else the connection's. Never a header a client can choose. IPv6 is
// counted by /64 (api.AddressBucket).
//
// ⛔ COUNTERS LIVE IN MEMORY ONLY, and a refusal logs no address: which
// addresses read a site, and when, is not something a limiter may record.

// clientLimiter counts one request from client, and reports whether it is
// allowed and otherwise how many seconds until it would be.
type clientLimiter interface {
	Allow(client string) (allowed bool, retryAfter int)
}

// publicLimiter is the limiter behind a budget. ⛔ An undeclared budget gets
// the reads one rather than none.
func (s *Server) publicLimiter(b publicBudget) clientLimiter {
	s.ownerAuth()
	switch b {
	case budgetDescriptor:
		return s.descriptorLimit
	case budgetSignIn:
		return s.signInLimit
	case budgetRecovery:
		return s.recoveryLimit
	case budgetEnrol:
		return s.enrolLimit
	default:
		return sharedPublicContentLimiter
	}
}

// admitPublic charges r to its route's budget. When the budget is spent it
// answers 429 with Retry-After and returns false.
func (s *Server) admitPublic(w http.ResponseWriter, r *http.Request, b publicBudget) bool {
	// Reads are cross-origin. Their preflight is the browser's, not a read,
	// and a page must be able to see the refusal.
	crossOrigin := b != budgetSignIn && b != budgetRecovery && b != budgetEnrol
	if crossOrigin && r.Method == http.MethodOptions {
		return true
	}
	allowed, retry := s.publicLimiter(b).Allow(api.AddressBucket(s.clientKey(r)))
	if allowed {
		return true
	}
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	if crossOrigin {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return false
	}
	writeRecoveryError(w, http.StatusTooManyRequests, "too many attempts", "wait a minute and try again")
	return false
}
