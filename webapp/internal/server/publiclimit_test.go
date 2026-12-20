// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/mode"
	"github.com/polis-sites/polis/webapp/internal/api"
)

// budgets is every declared budget and one client's allowance in it.
var budgets = map[publicBudget]int{
	budgetReads:      publicContentRateLimit,
	budgetDescriptor: descriptorRateLimit,
	budgetSignIn:     attemptsPerAddress,
	budgetRecovery:   attemptsPerAddress,
	budgetEnrol:      attemptsPerAddress,
}

// publicPaths is one request path per public entry, with its route.
func publicPaths() map[string]publicRoute {
	paths := map[string]publicRoute{}
	for path, route := range publicAPIRoutes {
		paths[path] = route
	}
	for prefix, route := range publicAPIPrefixes {
		paths[prefix+"x"] = route
	}
	return paths
}

// through sends r through the owner gate to a handler that answers 200.
func through(s *Server, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ownerGateMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(w, r)
	return w
}

func from(addr, path string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr = addr + ":4000"
	return r
}

// ⭐⭐ NO PUBLIC ROUTE WITHOUT A LIMIT. A new entry that names no budget, or one
// nobody declared, fails here; and every entry's allowance is counted out
// request by request, so each request costs exactly one, and the next is 429
// with Retry-After.
func TestEveryPublicRouteHasALimit(t *testing.T) {
	n := 0
	for path, route := range publicPaths() {
		n++
		allowance, ok := budgets[route.budget]
		if !ok {
			t.Errorf("public route %s is charged to %q, which is not a declared budget", path, route.budget)
			continue
		}
		s := &Server{Mode: mode.RemoteServerSigned}
		addr := fmt.Sprintf("203.0.113.%d", n)
		for i := 0; i < allowance; i++ {
			if w := through(s, from(addr, path)); w.Code != http.StatusOK {
				t.Fatalf("%s: request %d of %d was answered %d", path, i+1, allowance, w.Code)
			}
		}
		w := through(s, from(addr, path))
		if w.Code != http.StatusTooManyRequests {
			t.Errorf("%s: the request past %d was answered %d, want 429", path, allowance, w.Code)
		}
		if secs, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || secs < 1 {
			t.Errorf("%s: Retry-After is %q on a 429", path, w.Header().Get("Retry-After"))
		}
		if w := through(s, from("198.51.100."+strconv.Itoa(n), path)); w.Code != http.StatusOK {
			t.Errorf("%s: another client was answered %d", path, w.Code)
		}
	}
}

// ⭐ ONE REQUEST, ONE CHARGE, through the site's real routes: no handler
// charges a budget the gate has already charged.
func TestAPublicRequestIsChargedOnce(t *testing.T) {
	s := newConfiguredServer(t)
	s.Mode = mode.RemoteServerSigned
	h := s.Handler()
	count := func(l *publicContentLimiter, client string) int {
		l.mu.Lock()
		defer l.mu.Unlock()
		if e := l.limiters[client]; e != nil {
			return e.count
		}
		return 0
	}
	for i, path := range []string{
		"/pql/all+posts", "/api/v1/stream/body?url=x", "/api/v1/stream/focus-comment?url=x",
		"/v1/query?pql=all+posts+by+date",
	} {
		addr := fmt.Sprintf("192.0.2.%d", 100+i)
		h.ServeHTTP(httptest.NewRecorder(), from(addr, path))
		if got := count(sharedPublicContentLimiter, addr); got != 1 {
			t.Errorf("one GET %s was charged %d times", path, got)
		}
		// A browser's preflight is not a read.
		pre := from(addr, path)
		pre.Method = http.MethodOptions
		h.ServeHTTP(httptest.NewRecorder(), pre)
		if got := count(sharedPublicContentLimiter, addr); got != 1 {
			t.Errorf("a preflight of %s was charged (%d)", path, got)
		}
	}
	h.ServeHTTP(httptest.NewRecorder(), from("192.0.2.110", CapabilitiesPath))
	if got := count(s.descriptorLimit, "192.0.2.110"); got != 1 {
		t.Errorf("one GET %s was charged %d times", CapabilitiesPath, got)
	}
	for path, l := range map[string]*attemptLimiter{
		SignInBeginPath: s.signInLimit, RecoveryChallengePath: s.recoveryLimit, EnrolPathPrefix + "passkey/begin": s.enrolLimit,
	} {
		h.ServeHTTP(httptest.NewRecorder(), from("192.0.2.111", path))
		if got := l.counts["192.0.2.111"]; got != 1 {
			t.Errorf("one request to %s was charged %d times", path, got)
		}
	}
}

// ⛔ The key is the deployment's trusted address. A client that sends a fresh
// value in every header it can set still spends one budget.
func TestASpoofedHeaderDoesNotChangeWhoIsCharged(t *testing.T) {
	for _, d := range []struct {
		name    string
		proxy   ProxyKind
		trusted string   // the header the platform sets, if any
		spoofed []string // headers the client controls there
	}{
		{"no proxy", ProxyNone, "", []string{"X-Forwarded-For", "X-Real-IP", "Fly-Client-IP", "CF-Connecting-IP"}},
		{"Vercel", ProxyVercel, "X-Real-IP", []string{"X-Forwarded-For", "Fly-Client-IP", "CF-Connecting-IP"}},
		{"Fly", ProxyFly, "Fly-Client-IP", []string{"X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP"}},
	} {
		s := &Server{Mode: mode.RemoteServerSigned, Proxy: d.proxy}
		send := func(i int, client string) int {
			r := from("192.0.2.50", SignInBeginPath)
			if d.trusted != "" {
				r.Header.Set(d.trusted, client)
			} else {
				r.RemoteAddr = client + ":4000"
			}
			for _, h := range d.spoofed {
				r.Header.Set(h, fmt.Sprintf("203.0.113.%d", i))
			}
			return through(s, r).Code
		}
		for i := 0; i < attemptsPerAddress; i++ {
			if code := send(i, "198.51.100.7"); code != http.StatusOK {
				t.Fatalf("%s: request %d answered %d", d.name, i+1, code)
			}
		}
		if code := send(99, "198.51.100.7"); code != http.StatusTooManyRequests {
			t.Errorf("%s: a spoofed header bought a fresh budget (%d)", d.name, code)
		}
		if code := send(99, "198.51.100.8"); code != http.StatusOK {
			t.Errorf("%s: a different client was refused (%d)", d.name, code)
		}
	}
}

// ⛔ The limiter keeps addresses in memory and nowhere else: not in the
// server's log, the process's, or any file of the site.
func TestTheLimiterRecordsNoAddress(t *testing.T) {
	const addr = "203.0.113.213"
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	s := newConfiguredServer(t)
	s.Mode = mode.RemoteServerSigned
	s.LogOutput = &out
	s.Logger = NewLogger(2, filepath.Join(s.DataDir, ".polis", "logs"))
	s.Logger.SetOutput(&out)
	h := securityHeadersMiddleware(requestLoggingMiddleware(s.Logger, s.Handler()))
	limited := 0
	for path, route := range publicPaths() {
		for i := 0; i <= budgets[route.budget]; i++ {
			if i < budgets[route.budget] && budgets[route.budget] > attemptsPerAddress {
				s.publicLimiter(route.budget).Allow(addr) // spend it without the work
				continue
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, from(addr, path))
			if w.Code == http.StatusTooManyRequests {
				limited++
			}
		}
	}
	if limited < len(publicPaths()) {
		t.Fatalf("only %d requests were limited across %d routes", limited, len(publicPaths()))
	}
	s.Logger.Close()
	if strings.Contains(out.String(), addr) {
		t.Error("a client address reached the log")
	}
	logged := false // the refusals themselves were logged, so silence is not a pass
	err := filepath.WalkDir(s.DataDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		logged = logged || bytes.Contains(data, []byte("429"))
		if bytes.Contains(data, []byte(addr)) {
			t.Errorf("a client address was written to %s", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !logged {
		t.Error("no refusal was logged, so this proves nothing about the log")
	}
}

// ⭐ An operator's readers have a process-wide 1,000 reads an hour, with IPv6
// counted by /64; and the descriptor's
// allowance, new there, is per site and no smaller than the hourly allowance
// hosted gives a client for pages across every site.
func TestAnOperatorsReadersAreNotTightened(t *testing.T) {
	if publicContentRateLimit < 1000 || descriptorRateLimit < 3000 {
		t.Errorf("reads %d, descriptor %d", publicContentRateLimit, descriptorRateLimit)
	}
	s := &Server{Mode: capability.ForHosted(), Proxy: ProxyFly}
	send := func(s *Server, client, path string) int {
		r := from("10.0.0.1", path)
		r.Header.Set("Fly-Client-IP", client)
		return through(s, r).Code
	}
	for i := 0; i < publicContentRateLimit; i++ {
		sharedPublicContentLimiter.Allow(api.AddressBucket("2001:db8:77::1"))
	}
	if code := send(s, "2001:db8:77::1", "/pql/all+posts"); code != http.StatusTooManyRequests {
		t.Errorf("an address past its reads got %d", code)
	}
	if code := send(s, "2001:db8:77::2", "/pql/all+posts"); code != http.StatusTooManyRequests {
		t.Errorf("a /64 bought a fresh budget on hosted with a new address (%d)", code)
	}
	if code := send(s, "2001:db8:77:1::1", "/pql/all+posts"); code != http.StatusOK {
		t.Errorf("another /64 was refused (%d)", code)
	}
	// The same off hosted.
	for i := 0; i < publicContentRateLimit; i++ {
		sharedPublicContentLimiter.Allow(api.AddressBucket("2001:db8:78::1"))
	}
	own := &Server{Mode: mode.RemoteServerSigned, Proxy: ProxyFly}
	if code := send(own, "2001:db8:78::2", "/pql/all+posts"); code != http.StatusTooManyRequests {
		t.Errorf("a /64 bought a fresh budget with a new address (%d)", code)
	}
}

// A self-hosted server has no Reaper, so the limiter drops expired clients
// itself once it holds enough of them.
func TestThePublicLimiterSweepsItself(t *testing.T) {
	l := newPublicContentLimiter(1, 0) // every entry has expired by the next call
	for i := 0; i < 20*limiterSweepFloor; i++ {
		l.Allow(strconv.Itoa(i))
	}
	if len(l.limiters) > 2*limiterSweepFloor {
		t.Errorf("%d clients held, all of them expired", len(l.limiters))
	}
}
