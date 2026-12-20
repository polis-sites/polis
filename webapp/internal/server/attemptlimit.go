// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"math"
	"sync"
	"time"

	"github.com/polis-sites/polis/webapp/internal/api"
)

// The limiter for getting signed in: sign-in, recovery and enrolment.
//
// ⭐⭐ PER PROCESS, AND THAT IS THE DECISION, NOT A GAP. A limit shared exactly
// across instances needs a shared counter, and the only shared thing a remote
// instance has is its store. On Vercel Hobby a Blob store allows 2,000 advanced
// operations a month and exceeding that locks the store for 30 days — so a
// counter written per attempt would let a flood of sign-in attempts take the
// whole site down for a month without ever threatening the owner's key. The
// rule this follows instead: a request that has proved nothing costs no store
// operation. The limit across instances is the platform's edge rate limit,
// which stops a flood before any function runs.
//
// ⭐ And an exact shared limit protects little here. Recovery needs a signature
// from the recovery key and sign-in needs a passkey assertion; neither can be
// guessed, so the limit protects CPU and logs, not the credential.
//
// ⛔⛔ EACH ADDRESS GETS A SHARE WELL BELOW THE PROCESS CAP, so a few addresses
// cannot exhaust it and lock the owner out: an address that has used its share
// is refused WITHOUT spending any of the cap, so k flooding addresses consume
// at most k shares. Exhausting the cap takes perProcess/perAddress distinct
// addresses in one window. ⚠️ IPv6 addresses are counted by their /64, which is
// what one subscriber is routinely given: per full address, one host could
// mint as many "addresses" as it liked.
//
// The numbers are beside the routes they protect, in ownergate.go.

// attemptLimiter is a fixed-window limiter with a per-address share and a
// process-wide cap.
type attemptLimiter struct {
	mu         sync.Mutex
	window     time.Time
	counts     map[string]int
	total      int
	perAddress int
	perProcess int
	now        func() time.Time
}

func newAttemptLimiter() *attemptLimiter {
	return &attemptLimiter{
		counts:     map[string]int{},
		perAddress: attemptsPerAddress,
		perProcess: attemptsPerProcess,
		now:        time.Now,
	}
}

// allow reports whether one more attempt from client is within its share and
// the process cap, and counts it if so.
func (l *attemptLimiter) allow(client string) bool {
	ok, _ := l.Allow(client)
	return ok
}

// Allow is allow, with the seconds until the window ends when it refuses.
func (l *attemptLimiter) Allow(client string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.window) >= attemptWindow {
		l.window = now
		l.counts = map[string]int{}
		l.total = 0
	}
	retry := max(1, int(math.Ceil((attemptWindow - now.Sub(l.window)).Seconds())))
	who := api.AddressBucket(client)
	// ⛔ An address over its share is refused BEFORE the cap is touched, so it
	// cannot spend anyone else's budget by continuing to knock.
	if l.counts[who] >= l.perAddress {
		return false, retry
	}
	if l.total >= l.perProcess {
		return false, retry
	}
	l.counts[who]++
	l.total++
	return true, 0
}

// exhausted reports whether client has used its share this window, without
// counting anything: for a limiter that counts only failures (/mcp), checked
// before the request costs anything, with allow called after one fails.
func (l *attemptLimiter) exhausted(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now().Sub(l.window) >= attemptWindow {
		return false
	}
	return l.counts[api.AddressBucket(client)] >= l.perAddress
}
