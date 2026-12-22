// SPDX-License-Identifier: AGPL-3.0-only

package main

// The internal-label check.
//
// ⛔ A MESSAGE A SITE OWNER READS NEVER NAMES AN INTERNAL WORK LABEL. The work
// that built polis was numbered in private ("step-01", "cleanup C1+C4"), and a
// reason that cites one tells the reader nothing they can look up. A message
// says what was found and why, in plain words.
//
// It reads every string literal in the non-test Go files of the packages whose
// strings reach an owner: the CLI's commands and the background actors.
// Comments are not checked.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// labelPackages are the packages whose string literals reach a site owner,
// relative to the cli-go module root.
var labelPackages = []string{
	"cmd/polis",
	"pkg/cmd",
	"pkg/tailor",
	"pkg/medic",
	"pkg/patrol",
	"pkg/judge",
	"pkg/clerk",
	"pkg/chaplain",
}

// internalLabelRE matches a numbered work step ("step-01", "step-06/6.f.1")
// or a numbered cleanup item ("C1", "C1+C4").
var internalLabelRE = regexp.MustCompile(`(?i)\bstep-\d+|\bC\d+(\+C\d+)*\b`)

func TestNoOwnerMessageNamesAnInternalLabel(t *testing.T) {
	root := filepath.Join("..", "..")
	var found []string
	for _, pkg := range labelPackages {
		// The operator actors are closed source: the public tree does not carry them.
		if absentClosedSource("cli-go/" + pkg) {
			continue
		}
		dir := filepath.Join(root, pkg)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", pkg, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				val, err := strconv.Unquote(lit.Value)
				if err != nil {
					val = lit.Value
				}
				if m := internalLabelRE.FindString(val); m != "" {
					found = append(found, fset.Position(lit.Pos()).String()+": "+m)
				}
				return true
			})
		}
	}
	for _, f := range found {
		t.Errorf("%s: a string an owner may read names an internal work label; say what was found in plain words", f)
	}
}

func TestInternalLabelPatternMatches(t *testing.T) {
	for _, s := range []string{"step-01 (refactor)", "step-06/6.f.1 moved", "cleanup C1+C4 removed", "item C3"} {
		if !internalLabelRE.MatchString(s) {
			t.Errorf("pattern misses %q", s)
		}
	}
	for _, s := range []string{"next step: publish", "#C1C1C1", "CSS", "UTC10"} {
		if internalLabelRE.MatchString(s) {
			t.Errorf("pattern matches %q", s)
		}
	}
}
