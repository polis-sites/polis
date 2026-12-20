// SPDX-License-Identifier: AGPL-3.0-only

package verify_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
)

// pagedDirectory is a fake DS site directory that behaves like the real one:
// it caps a page at 100 whatever limit is asked, and hands back a next_cursor
// until the last page, where next_cursor is null.
type pagedDirectory struct {
	mu       sync.Mutex
	domains  []string
	pageCap  int
	requests int
	agents   []string
	listings []string
}

func (d *pagedDirectory) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if r.URL.Path != "/v1/sites/list" {
		http.NotFound(w, r)
		return
	}
	d.requests++
	d.agents = append(d.agents, r.Header.Get("User-Agent"))
	d.listings = append(d.listings, r.URL.Query().Get("listing"))

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > d.pageCap {
		limit = d.pageCap
	}
	start := 0
	if c := r.URL.Query().Get("cursor"); c != "" {
		start, _ = strconv.Atoi(c)
	}
	end := start + limit
	if end > len(d.domains) {
		end = len(d.domains)
	}
	rows := []map[string]string{}
	for _, dom := range d.domains[start:end] {
		rows = append(rows, map[string]string{"domain": dom})
	}
	var next any // null on the last page, as the DS sends it
	if end < len(d.domains) {
		next = strconv.Itoa(end)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"rows": rows, "next_cursor": next})
}

func fakeDomains(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("site%03d.example.test", i)
	}
	return out
}

func TestFleetCanaryReadsEveryPageOfTheDirectory(t *testing.T) {
	fake := &pagedDirectory{domains: fakeDomains(250), pageCap: 100}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	dir, err := readFleetDirectory(srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("readFleetDirectory: %v", err)
	}
	if len(dir.domains) != 250 {
		t.Fatalf("read %d site(s), want all 250 across the directory's pages", len(dir.domains))
	}
	if dir.pages != 3 || fake.requests != 3 {
		t.Errorf("pages=%d requests=%d, want 3 of each (100+100+50)", dir.pages, fake.requests)
	}
	seen := map[string]bool{}
	for _, d := range dir.domains {
		if seen[d] {
			t.Errorf("%s read twice", d)
		}
		seen[d] = true
	}
	for i, l := range fake.listings {
		if l != "all" {
			t.Errorf("request %d asked listing=%q, want all (an unlisted site is checked too)", i+1, l)
		}
	}
	for i, a := range fake.agents {
		if want := discovery.UserAgent(fleetDSCaller); a != want {
			t.Errorf("request %d sent User-Agent %q, want %q", i+1, a, want)
		}
	}
}

func TestFleetCanaryReadsASinglePageDirectory(t *testing.T) {
	fake := &pagedDirectory{domains: fakeDomains(76), pageCap: 100}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	dir, err := readFleetDirectory(srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("readFleetDirectory: %v", err)
	}
	if len(dir.domains) != 76 || dir.pages != 1 {
		t.Errorf("got %d site(s) over %d page(s), want 76 over 1", len(dir.domains), dir.pages)
	}
}

func TestFleetCanaryRefusesADirectoryWhoseCursorRepeats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"rows":        []map[string]string{{"domain": "a.example.test"}},
			"next_cursor": "same",
		})
	}))
	defer srv.Close()

	if _, err := readFleetDirectory(srv.Client(), srv.URL); err == nil {
		t.Fatal("a cursor that repeats must fail the read, not loop or return a partial fleet")
	}
}

func TestFleetCanaryRefusesAFailedDirectoryPage(t *testing.T) {
	fake := &pagedDirectory{domains: fakeDomains(150), pageCap: 100}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	defer srv.Close()

	if _, err := readFleetDirectory(srv.Client(), srv.URL); err == nil {
		t.Fatal("a failed second page must fail the read; returning the first page alone is a partial fleet")
	}
}

func TestFleetCanaryReportsSitesHeldAndChecked(t *testing.T) {
	ft := &fleetTally{directory: &fleetDirectory{domains: fakeDomains(120), pages: 2}, sites: 120}
	rt := &recordingT{}
	reportFleetDirectoryTo(rt, ft)
	if rt.failed {
		t.Errorf("all held sites checked, yet the report failed: %v", rt.logs)
	}
	if len(rt.logs) != 1 || rt.logs[0] != "DIRECTORY: holds 120 site(s) (listing=all, 2 page(s)); 120 checked this run" {
		t.Errorf("report = %q", rt.logs)
	}

	ft.sites = 100
	rt = &recordingT{}
	reportFleetDirectoryTo(rt, ft)
	if !rt.failed {
		t.Error("100 checked of 120 held must fail the run")
	}
}

// recordingT captures what the report writes, so the report itself is tested.
type recordingT struct {
	logs   []string
	failed bool
}

func (r *recordingT) Helper() {}
func (r *recordingT) Logf(format string, a ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, a...))
}
func (r *recordingT) Errorf(format string, a ...any) {
	r.failed = true
	r.logs = append(r.logs, fmt.Sprintf(format, a...))
}
