// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// datedRemoteSite is signedRemoteSite with post i published on day i+1, so
// "the newest" is well defined.
func datedRemoteSite(t *testing.T, posts int) *remoteSite {
	t.Helper()
	s, _ := signedRemoteSite(t, posts)
	lines := strings.Split(strings.TrimSpace(s.files["/content/pub.polis.core/index.jsonl"]), "\n")
	for i := range lines {
		lines[i] = strings.Replace(lines[i], "2026-01-01T00:00:00Z", fmt.Sprintf("2026-01-%02dT00:00:00Z", i+1), 1)
	}
	s.files["/content/pub.polis.core/index.jsonl"] = strings.Join(lines, "\n") + "\n"
	return s
}

func postHits(s *remoteSite) map[int]int {
	got := map[int]int{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for p, n := range s.hits {
		var i int
		if _, err := fmt.Sscanf(p, "/content/pub.polis.core/post/20260101/p%d.md", &i); err == nil {
			got[i] = n
		}
	}
	return got
}

// ⛔ A rate limit is not evidence about the site. A 429 (or a 503) for the
// identity document ends the run as REFUSED, names when to try again, and
// never says the address is not a polis site.
func TestRunSite_ARefusedIdentityFetchSaysWhenToRetryAndNothingAboutTheSite(t *testing.T) {
	for _, tc := range []struct {
		code       int
		retryAfter string
		wantWhy    string
		wantWhen   string
	}{
		{http.StatusTooManyRequests, "3439", "rate-limited this check (429)", "about 58 minutes (Retry-After: 3439 seconds)"},
		{http.StatusTooManyRequests, "", "rate-limited this check (429)", "sent no Retry-After"},
		{http.StatusServiceUnavailable, "30", "is unavailable (503)", "in 30 seconds"},
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tc.retryAfter != "" {
				w.Header().Set("Retry-After", tc.retryAfter)
			}
			http.Error(w, "no", tc.code)
		}))
		r := NewRemote().RunSite(ts.URL)
		ts.Close()
		if !r.Refused || r.RetryAfter != tc.retryAfter {
			t.Errorf("%d: refused=%v retry_after=%q, want true and %q", tc.code, r.Refused, r.RetryAfter, tc.retryAfter)
		}
		for _, want := range []string{tc.wantWhy, tc.wantWhen, "says nothing about whether it is a polis site"} {
			if !strings.Contains(r.FatalError, want) {
				t.Errorf("%d: fatal error %q lacks %q", tc.code, r.FatalError, want)
			}
		}
		if strings.Contains(r.FatalError, "not a polis") || r.OK() {
			t.Errorf("%d: a refusal read as a finding about the site: %q", tc.code, r.FatalError)
		}
	}
}

// A 404 is still a finding about the site, not a refusal.
func TestRunSite_AMissingIdentityDocumentIsNotARefusal(t *testing.T) {
	ts := (&remoteSite{files: map[string]string{}}).serve(t)
	if r := NewRemote().RunSite(ts.URL); r.Refused || r.FatalError == "" {
		t.Errorf("404: refused=%v fatal=%q, want not refused and fatal", r.Refused, r.FatalError)
	}
}

// ⭐ The cap: a whole-site run fetches the newest MaxItems items, and the report
// says, in its note and in Items, how many it left out.
func TestRunSite_MaxItemsFetchesTheNewestAndSaysWhatItLeftOut(t *testing.T) {
	s := datedRemoteSite(t, 10)
	ts := s.serve(t)

	rr := NewRemote()
	rr.MaxItems = 4
	r := rr.RunSite(ts.URL)

	hits := postHits(s)
	if len(hits) != 4 {
		t.Fatalf("fetched %d posts, want 4: %v", len(hits), hits)
	}
	for i := 6; i < 10; i++ {
		if hits[i] == 0 {
			t.Errorf("post %d (one of the 4 newest) was not fetched: %v", i, hits)
		}
	}
	if r.Items == nil || r.Items.Checked != 4 || r.Items.Listed != 10 {
		t.Fatalf("items = %+v, want 4 of 10", r.Items)
	}
	if !strings.Contains(r.Note, "newest 4 of the 10 items") || !strings.Contains(r.Note, "the other 6") || !strings.Contains(r.Note, "--all") {
		t.Errorf("note does not say what was left out: %q", r.Note)
	}
	if idx := checkByID(t, r, "index.consistency"); !strings.Contains(idx.Detail, "newest 4 of the 10") {
		t.Errorf("index.consistency = %q, want the sample named", idx.Detail)
	}
	if c := checkByID(t, r, "content.posts"); c.Outcome != OutcomePassed {
		t.Errorf("content.posts = %s %q, want passed over the 4 fetched", c.Outcome, c.Detail)
	}
	if !r.OK() {
		t.Errorf("a clean, capped run must still be OK: %+v", r.Totals)
	}
}

// Under the cap, and with MaxItems 0, every item is fetched and nothing is said.
func TestRunSite_UnderTheCapNothingIsLeftOut(t *testing.T) {
	for _, max := range []int{0, 10, 300} {
		s := datedRemoteSite(t, 10)
		ts := s.serve(t)
		rr := NewRemote()
		rr.MaxItems = max
		r := rr.RunSite(ts.URL)
		if n := len(postHits(s)); n != 10 || r.Items != nil || strings.Contains(r.Note, "NOT checked") {
			t.Errorf("MaxItems %d: fetched %d of 10, items %+v, note %q", max, n, r.Items, r.Note)
		}
	}
}

// ⛔ A 429 in the middle of a run makes the items it covers NOT CHECKED, never
// "does not serve" (a failure), and the run stops asking: every further
// request would be refused too.
func TestRunSite_AMidRunRateLimitLeavesItemsUncheckedAndStopsAsking(t *testing.T) {
	s := datedRemoteSite(t, 10)
	var mu sync.Mutex
	served := 0
	refused := 0
	inner := s.serve(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/post/") {
			mu.Lock()
			served++
			over := served > 3
			if over {
				refused++
			}
			mu.Unlock()
			if over {
				w.Header().Set("Retry-After", "600")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}
		resp, err := http.Get(inner.URL + r.URL.Path)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(ts.Close)

	r := NewRemote().RunSite(ts.URL)
	if refused != 1 {
		t.Errorf("the run asked again after a 429: %d refused requests, want 1", refused)
	}
	c := checkByID(t, r, "content.posts")
	if c.Outcome == OutcomeFailed || strings.Contains(strings.Join(c.Findings, " "), "does not serve") {
		t.Errorf("content.posts = %s %q %v: a refusal counted against the site", c.Outcome, c.Detail, c.Findings)
	}
	idx := checkByID(t, r, "index.consistency")
	if idx.Outcome != OutcomeNotApplicable || !strings.Contains(idx.Reason, "429") {
		t.Errorf("index.consistency = %s %q, want not checked for the 429", idx.Outcome, idx.Reason)
	}
}
