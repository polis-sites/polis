// SPDX-License-Identifier: AGPL-3.0-only

package main

// The default discovery service is defined once.
//
// ⛔ The Go code names the default discovery service in ONE place,
// discovery.DefaultURL (cli-go/pkg/discovery/config.go); every command, the
// webapp and the hosted service read that constant. A second copy of the
// literal is how "the DS is optional" stopped being true: each copy was a
// fallback that a site could not switch off. The bash CLI cannot import Go, so
// it holds its own single definition (DEFAULT_DISCOVERY_SERVICE_URL).
//
// Tests are exempt (they may name the production service as data), and so is
// anything that is not code (docs, fixtures, polis.pub's llms.txt, which
// describe the service rather than default to it).

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
)

const defaultDSLiteral = "https://ds.polis.pub"

// defaultDSHome is the one Go file allowed to hold the literal.
const defaultDSHome = "cli-go/pkg/discovery/config.go"

// defaultDSBash is the bash CLI script (the bash tree's bin/polis), which
// holds exactly one definition. Absent from a checkout without the bash tree.
var defaultDSBash = filepath.Join("cli-bash", "bin", "polis")

func literalLines(t *testing.T, path string) []int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var lines []int
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for n := 1; sc.Scan(); n++ {
		if strings.Contains(sc.Text(), defaultDSLiteral) {
			lines = append(lines, n)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return lines
}

func TestTheDefaultDiscoveryServiceIsDefinedOnce(t *testing.T) {
	var hits []string
	scanned := 0
	homeSeen := false
	for _, tree := range []string{"cli-go", "webapp"} {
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
			if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			scanned++
			rel, _ := filepath.Rel(repoRoot, path)
			rel = filepath.ToSlash(rel)
			lines := literalLines(t, path)
			if rel == defaultDSHome {
				homeSeen = true
				if len(lines) != 1 {
					t.Errorf("%s names %s %d times; want exactly once, in DefaultURL", rel, defaultDSLiteral, len(lines))
				}
				return nil
			}
			for _, n := range lines {
				hits = append(hits, rel+":"+strconv.Itoa(n))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", tree, err)
		}
	}
	if scanned == 0 {
		t.Fatal("scanned no Go files: the walk is broken, so it proves nothing")
	}
	if !homeSeen {
		t.Fatalf("%s was not found; if the default moved, move this test's pointer with it", defaultDSHome)
	}
	for _, h := range hits {
		t.Errorf("%s: names %s; use discovery.DefaultURL (the one definition) instead", h, defaultDSLiteral)
	}

	bash := filepath.Join(repoRoot, defaultDSBash)
	if _, err := os.Stat(bash); err == nil {
		if lines := literalLines(t, bash); len(lines) != 1 {
			t.Errorf("%s names %s on lines %v; want exactly one, its DEFAULT_DISCOVERY_SERVICE_URL definition", defaultDSBash, defaultDSLiteral, lines)
		}
	}
}

// The JS SDK cannot import Go, so it holds its own single definition of the
// default discovery service; it must be discovery.DefaultURL. (Its first
// version named a polis site instead, and every network read failed.)
func TestTheSDKsDefaultDiscoveryServiceIsGos(t *testing.T) {
	src := filepath.Join(repoRoot, "sdk", "packages", "sdk", "src", "index.js")
	if _, err := os.Stat(src); err != nil {
		t.Skip("the SDK is not in this tree")
	}
	if lines := literalLines(t, src); len(lines) != 1 {
		t.Errorf("%s names %s on lines %v; want exactly one, its DEFAULT_DISCOVERY definition", src, defaultDSLiteral, lines)
	}
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	want := "const DEFAULT_DISCOVERY = '" + discovery.DefaultURL + "';"
	if !strings.Contains(string(b), want) {
		t.Errorf("%s does not define %s; the SDK's default must be discovery.DefaultURL", src, want)
	}
}
