// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The published Claude skill (skills/polis/SKILL.md) is installed by people
// who never read its frontmatter. Whatever it lists under allowed-tools runs
// without a prompt, so a broad git grant would let an agent push the owner's
// site on its own. The skill only ever needs to look at the checkout and make
// a local commit the owner agreed to.
func TestTheSkillGrantsNoGitCommandThatReachesARemote(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "skills", "polis", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	tools := skillAllowedTools(t, string(raw))
	if len(tools) == 0 {
		t.Fatal("SKILL.md lists no allowed-tools; the parser no longer matches the file")
	}
	// Subcommands that only read or change the local checkout.
	local := map[string]bool{"status": true, "diff": true, "add": true, "commit": true}
	for _, tool := range tools {
		if !strings.HasPrefix(tool, "Bash(git") {
			continue
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(tool, "Bash("), ")")
		inner = strings.TrimSuffix(inner, ":*")
		fields := strings.Fields(inner)
		if len(fields) != 2 || fields[0] != "git" {
			t.Errorf("allowed tool %q grants git without naming one subcommand", tool)
			continue
		}
		if !local[fields[1]] {
			t.Errorf("allowed tool %q grants git %s, which is not a local-only subcommand (status, diff, add, commit)", tool, fields[1])
		}
	}
}

// skillAllowedTools reads the allowed-tools list from a skill's frontmatter.
func skillAllowedTools(t *testing.T, doc string) []string {
	t.Helper()
	if !strings.HasPrefix(doc, "---\n") {
		t.Fatal("SKILL.md has no frontmatter")
	}
	end := strings.Index(doc[4:], "\n---\n")
	if end < 0 {
		t.Fatal("SKILL.md frontmatter is not closed")
	}
	var tools []string
	in := false
	for _, line := range strings.Split(doc[4:4+end], "\n") {
		switch {
		case line == "allowed-tools:":
			in = true
		case in && strings.HasPrefix(line, "  - "):
			tools = append(tools, strings.TrimSpace(strings.TrimPrefix(line, "  - ")))
		case in && line != "" && !strings.HasPrefix(line, " "):
			in = false
		}
	}
	return tools
}
