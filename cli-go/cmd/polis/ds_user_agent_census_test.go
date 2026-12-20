// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every Go request to a discovery service names its program and version in
// its User-Agent, and the name is set in one place (pkg/discovery,
// useragent.go). The behaviour is tested there; this census fails on the two
// ways a new request escapes it:
//
//   - a request to a DS built with a bare http.NewRequest (or http.Get, or a
//     client's Get) instead of discovery.NewRequest or a discovery.Client;
//   - a program whose main never names itself (discovery.SetProduct), whose
//     requests would all say "polis-go/dev".

// dsPathRE matches the paths only a discovery service serves.
var dsPathRE = regexp.MustCompile(`"/v1/(sites|projections|stream|relationships)|"/v1/content(\?|"|/check|/unpublish|/unregister|/comments/)`)

// bareRequestRE matches a request built or sent without the DS User-Agent.
var bareRequestRE = regexp.MustCompile(`http\.NewRequest(WithContext)?\(|http\.(Get|Post|Head)\(|\b[A-Za-z_.]*[cC]lient\.(Get|Post|Head)\(`)

// dsRequestWindow is how many lines after a DS path the request may be built:
// `u := ds + "/v1/…"` and then the request on the next line.
const dsRequestWindow = 3

func uaGoSources(t *testing.T, trees ...string) []string {
	t.Helper()
	var out []string
	for _, tree := range trees {
		err := filepath.Walk(filepath.Join(repoRoot, tree), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if n := info.Name(); n == "node_modules" || n == ".git" || n == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", tree, err)
		}
	}
	return out
}

func uaReadLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines
}

func uaRel(path string) string {
	r, err := filepath.Rel(repoRoot, path)
	if err != nil || strings.HasPrefix(r, "..") {
		return filepath.ToSlash(path) // outside the repository (the census's own test)
	}
	return filepath.ToSlash(r)
}

// bareDSRequests returns each "file:line" where a request to a DS path is
// built without the DS User-Agent, outside pkg/discovery.
func bareDSRequests(t *testing.T, files []string) []string {
	t.Helper()
	var hits []string
	for _, path := range files {
		r := uaRel(path)
		if strings.HasPrefix(r, "cli-go/pkg/discovery/") {
			continue // its own census below
		}
		lines := uaReadLines(t, path)
		for i, line := range lines {
			if !dsPathRE.MatchString(line) {
				continue
			}
			for j := i; j < len(lines) && j <= i+dsRequestWindow; j++ {
				if bareRequestRE.MatchString(lines[j]) {
					hits = append(hits, r+":"+strconv.Itoa(j+1))
					break
				}
			}
		}
	}
	return hits
}

func TestEveryDSRequestCarriesTheUserAgent(t *testing.T) {
	files := uaGoSources(t, "cli-go", "webapp")
	if len(files) < 100 {
		t.Fatalf("scanned only %d Go files; the walk is broken", len(files))
	}
	for _, h := range bareDSRequests(t, files) {
		t.Errorf("%s: a request to the discovery service built without its User-Agent; use discovery.NewRequest or a discovery.Client", h)
	}

	// Inside pkg/discovery every request goes out through the Client's
	// doWithTiming (client.go) or is built by NewRequestAs (useragent.go).
	for _, path := range uaGoSources(t, "cli-go/pkg/discovery") {
		r := uaRel(path)
		for i, line := range uaReadLines(t, path) {
			code := strings.TrimSpace(line)
			if strings.HasPrefix(code, "//") {
				continue
			}
			switch {
			case regexp.MustCompile(`http\.(Get|Post|Head)\(|\.(Get|Post|Head)\(c\.|client\.(Get|Post|Head)\(`).MatchString(code):
				t.Errorf("%s:%d: a DS request sent without its User-Agent", r, i+1)
			case strings.Contains(code, "http.NewRequest") && !strings.HasSuffix(r, "/useragent.go") && !strings.HasSuffix(r, "/client.go"):
				t.Errorf("%s:%d: build DS requests with NewRequestAs, which sets the User-Agent", r, i+1)
			case strings.Contains(code, ".Do(") && strings.HasSuffix(r, "/client.go") && !strings.Contains(code, "c.HTTPClient.Do(req)"):
				t.Errorf("%s:%d: a Client request sent around doWithTiming, which sets the User-Agent", r, i+1)
			}
		}
	}
}

// The census itself: a bare request beside a DS path is caught, a
// discovery.NewRequest is not.
func TestTheDSUserAgentCensusCatchesABareRequest(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.go")
	good := filepath.Join(dir, "good.go")
	_ = os.WriteFile(bad, []byte("u := ds + \"/v1/projections?all=1\"\nreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)\n"), 0o600)
	_ = os.WriteFile(good, []byte("req, err := discovery.NewRequest(ctx, http.MethodGet, ds+\"/v1/projections?all=1\", nil)\n"), 0o600)
	hits := bareDSRequests(t, []string{bad, good})
	if len(hits) != 1 || !strings.HasSuffix(hits[0], "bad.go:2") {
		t.Errorf("hits = %v, want only bad.go:2", hits)
	}
}

// mainExempt are programs that make no discovery-service request.
var mainExempt = map[string]string{
	"webapp/cmd/vercel-function/main.go": "it builds the Vercel function (go build); the function names itself (vercelentry)",
}

func TestEveryProgramNamesItselfToTheDS(t *testing.T) {
	var mains []string
	for _, path := range uaGoSources(t, "cli-go/cmd", "webapp/cmd", "webapp/vercelentry") {
		lines := uaReadLines(t, path)
		isMain := false
		for _, l := range lines {
			if l == "package main" || strings.HasPrefix(l, "func Handler(") {
				isMain = true
			}
		}
		if !isMain {
			continue
		}
		src := strings.Join(lines, "\n")
		if !strings.Contains(src, "func main()") && !strings.Contains(src, "func Handler(") {
			continue
		}
		r := uaRel(path)
		mains = append(mains, r)
		if _, ok := mainExempt[r]; ok {
			continue
		}
		// cmd.Execute names the CLI (pkg/cmd/root.go); vercelentry.Handler
		// names the Vercel function.
		if !strings.Contains(src, "discovery.SetProduct(") && !strings.Contains(src, "cmd.Execute(") && !strings.Contains(src, "vercelentry.Handler") {
			t.Errorf("%s: a program that never calls discovery.SetProduct; its DS requests would not name it", r)
		}
	}
	// Five ship in the public tree too (the CLI, polis-full, polis-server,
	// Tailor, the Vercel function); the hosted service's are private.
	if len(mains) < 5 {
		t.Fatalf("found only %d programs (%v); the walk is broken", len(mains), mains)
	}
	root := strings.Join(uaReadLines(t, filepath.Join(repoRoot, "cli-go/pkg/cmd/root.go")), "\n")
	if !strings.Contains(root, "discovery.SetProduct(Product, Version)") {
		t.Error("pkg/cmd/root.go no longer names the CLI to the DS (discovery.SetProduct(Product, Version))")
	}
}
