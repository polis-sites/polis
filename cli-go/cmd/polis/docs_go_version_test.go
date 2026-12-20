// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestStatedGoVersionsMatchGoMod: a page that tells a builder which Go to
// install names the version the module's go.mod requires. A lower one fails
// the build under GOTOOLCHAIN=local, which is the first thing a careful
// reader tries.
func TestStatedGoVersionsMatchGoMod(t *testing.T) {
	goLine := regexp.MustCompile(`(?m)^go (\d+\.\d+)`)
	required := func(mod string) string {
		data, err := os.ReadFile(filepath.Join(repoRoot, mod, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		m := goLine.FindSubmatch(data)
		if m == nil {
			t.Fatalf("%s/go.mod has no go line", mod)
		}
		return string(m[1])
	}
	stated := regexp.MustCompile(`Go (\d+\.\d+)\+`)
	// Each page's statements, in the order they appear, and the module each is about.
	for _, c := range []struct {
		page string
		mods []string
	}{
		{"cli-go/README.md", []string{"cli-go"}},
		{"webapp/README.md", []string{"webapp"}},
		{"docs/general/contributing.md", []string{"cli-go", "webapp"}},
	} {
		data, err := os.ReadFile(filepath.Join(repoRoot, c.page))
		if err != nil {
			t.Fatal(err)
		}
		ms := stated.FindAllSubmatch(data, -1)
		if len(ms) != len(c.mods) {
			t.Errorf("%s states %d Go versions, want %d (one per module it covers)", c.page, len(ms), len(c.mods))
			continue
		}
		for i, m := range ms {
			if want := required(c.mods[i]); string(m[1]) != want {
				t.Errorf("%s says Go %s+, but %s/go.mod requires go %s", c.page, m[1], c.mods[i], want)
			}
		}
	}
}
