// SPDX-License-Identifier: AGPL-3.0-only

package main

// The published-source notes check.
//
// ⛔ NO PUBLISHED SOURCE FILE CITES AN INTERNAL AUDIT NUMBER. The private
// trackers number their findings (a round and an item, a round and a hash
// number, the messages tracker's own), and a comment that cites one points a public reader at a list they
// cannot see. State the fact the number stood for instead: what the code
// guards against, and why.
//
// ⛔ AND A DECISION'S SOURCE IS NAMED BY HANDLE. A comment that records who made
// a decision says "vdibart, 2026-11-24", not the maintainer's first name.
//
// "Published" is the release mapping's answer (the one definition of the public
// tree, kept with the release tooling in the private repository), so a file the
// release never copies is not held to this. In the public repository, where every file is published, the
// whole of each tree is read.

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// auditNumberRE matches the trackers' finding numbers in each form they take:
// a round and an item (R, the round, a hyphen, the item: three-part ones too),
// the messages tracker's (DM, a hyphen, a number), and a round's numbered item
// (the round, then "#" and a number, or "final-review"). The planted test spells
// each out.
var auditNumberRE = regexp.MustCompile(`\bR[0-9]+-[A-Z0-9]+\b|\bDM-[0-9]+\b|\bR[0-9]+ (?:#[0-9]+|final-review)`)

// firstNameAttributionRE matches a decision attributed to the maintainer by first
// name, followed by a comma or a date. A name used as test data (a first name
// and a surname, an author field) is not an attribution.
var firstNameAttributionRE = regexp.MustCompile(`\bVincent(?:,| [0-9]{4}-[0-9]{2}-[0-9]{2})`)

// publishedSet is every file the release copies, as repo-relative paths, or nil
// when the whole tree is published (the public repository).
func publishedSet(t *testing.T, root string) map[string]bool {
	t.Helper()
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "scripts", "release", "mapping.sh")
	if _, err := os.Stat(script); os.IsNotExist(err) {
		return nil
	}
	cmd := exec.Command("bash", script, "resolve", "--worktree")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("resolving the public tree: %v", err)
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) >= 2 && f[0] == "copy" {
			set[f[1]] = true
		}
	}
	if len(set) == 0 {
		t.Fatal("the mapping resolved no published file")
	}
	return set
}

// noteHits walks trees under root and returns every line, keyed "file:line",
// that matches one of the patterns, in a file that is published (every file
// when published is nil). scanned counts the files read per tree.
func noteHits(t *testing.T, root string, trees []string, published map[string]bool, patterns ...*regexp.Regexp) (hits []string, scanned map[string]int) {
	t.Helper()
	scanned = map[string]int{}
	for _, tree := range trees {
		err := filepath.Walk(filepath.Join(root, tree), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if n := info.Name(); n == "node_modules" || n == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !isSourceFile(path, info) {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if published != nil && !published[rel] {
				return nil
			}
			scanned[tree]++
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sc := bufio.NewScanner(bytes.NewReader(data))
			sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
			for n := 1; sc.Scan(); n++ {
				line := sc.Text()
				for _, re := range patterns {
					if re.MatchString(line) {
						hits = append(hits, rel+":"+strconv.Itoa(n)+": "+strings.TrimSpace(line))
						break
					}
				}
			}
			return sc.Err()
		})
		if err != nil {
			t.Fatalf("walking %s: %v", tree, err)
		}
	}
	return hits, scanned
}

// publishedTrees are the trees the check reads: the source trees and the SDK.
func publishedTrees() []string {
	var trees []string
	for _, tree := range append(append([]string(nil), sourceTrees...), "sdk") {
		if _, err := os.Stat(filepath.Join(repoRoot, tree)); err == nil {
			trees = append(trees, tree)
		}
	}
	return trees
}

func TestNoPublishedSourceCitesAnAuditNumber(t *testing.T) {
	trees := publishedTrees()
	hits, scanned := noteHits(t, repoRoot, trees, publishedSet(t, repoRoot), auditNumberRE)
	for _, tree := range unscanned(trees, scanned) {
		if tree != "discovery-service" { // not published: the mapping keeps none of it
			t.Errorf("%s: scanned no published file — the check would pass on an empty tree", tree)
		}
	}
	for _, h := range hits {
		t.Errorf("cites an internal audit number; state the fact it stood for instead:\n  %s", h)
	}
}

func TestPublishedSourceNamesADecisionsSourceByHandle(t *testing.T) {
	hits, _ := noteHits(t, repoRoot, publishedTrees(), publishedSet(t, repoRoot), firstNameAttributionRE)
	for _, h := range hits {
		t.Errorf("attributes a decision by first name; write the handle, vdibart:\n  %s", h)
	}
}

// The check must catch each form of number and attribution it claims to, leave
// alone what only looks like one, and skip a file the release does not copy.
// The planted text spells the maintainer's first name FIRSTNAME and writes each
// number with an underscore after its letters, so that this file cites and
// attributes nothing.
func TestTheNotesCheckCatchesPlantedNotes(t *testing.T) {
	root := t.TempDir()
	plant := map[string]string{
		"a/x.go":       "// R_20-C-F1 (2026-05-18): timestamp added\n// guards it (DM_14)\n// R_23 #9: ship it\n// R_17 final-review item #4\n// (FIRSTNAME, 2026-11-24)\n// FIRSTNAME 2026-11-20\n",
		"a/ok.go":      "// ruling R4 and R2.1 and DM-tree and sha256-R2\nvar name = \"FIRSTNAME Test\"\n// author: 'FIRSTNAME'\n// (vdibart, 2026-11-24)\n",
		"a/private.go": "// R_18-3\n",
	}
	for p, body := range plant {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(strings.NewReplacer("FIRSTNAME", "Vin"+"cent", "R_", "R", "DM_", "DM-").Replace(body)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	published := map[string]bool{"a/x.go": true, "a/ok.go": true}
	hits, scanned := noteHits(t, root, []string{"a"}, published, auditNumberRE, firstNameAttributionRE)
	want := map[string]bool{"a/x.go:1": false, "a/x.go:2": false, "a/x.go:3": false, "a/x.go:4": false, "a/x.go:5": false, "a/x.go:6": false}
	for _, h := range hits {
		key := h[:strings.Index(h, ": ")]
		if _, ok := want[key]; !ok {
			t.Errorf("unexpected hit %s", h)
		}
		want[key] = true
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("planted note at %s not caught", k)
		}
	}
	if scanned["a"] != 2 {
		t.Errorf("scanned %d files, want 2 (the unpublished one is out)", scanned["a"])
	}
}
