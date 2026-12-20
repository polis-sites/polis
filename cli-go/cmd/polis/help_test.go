// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every command the CLI dispatches, and its subcommands, answers --help with
// help (exit 0, the command named in what it prints) and does nothing else: the
// site is byte-identical afterwards. Before, validate and about ran, `comment
// draft --help` made a draft, rotate-key printed an empty usage, and `attest
// issue --help` was an error. The command list is read from the dispatcher, so
// a new command is covered without anyone remembering to add it.
func TestEveryCommandPrintsHelpAndDoesNothingElse(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "pkg", "cmd", "root.go"))
	if err != nil {
		t.Fatal(err)
	}
	dispatch := string(src)
	start := strings.Index(dispatch, "\tswitch command {")
	if start < 0 {
		t.Fatal("the dispatcher's switch is not in root.go")
	}
	dispatch = dispatch[start:]
	dispatch = dispatch[:strings.Index(dispatch, "\n\t}\n")]
	var commands []string
	for _, m := range regexp.MustCompile(`\n\tcase "([a-z-]+)":`).FindAllStringSubmatch(dispatch, -1) {
		commands = append(commands, m[1])
	}
	if len(commands) < 30 {
		t.Fatalf("read only %d commands from the dispatcher: %v", len(commands), commands)
	}
	// Subcommands that used to act or fail on --help.
	invocations := [][]string{
		{"comment", "draft"}, {"comment", "sign"}, {"blessing", "grant"}, {"dm", "send"},
		{"tag", "apply"}, {"attest", "issue"}, {"actor", "register"}, {"projection", "add"},
		{"notifications", "list"}, {"site", "set"}, {"site", "set", "avatar"}, {"recover", "sign"},
		{"branch", "deploy"},
	}
	for _, c := range commands {
		invocations = append(invocations, []string{c})
	}

	bin := filepath.Join(buildPolis(t), "polis")
	proxy := newRecordingProxy(t)
	dir := t.TempDir()
	env := []string{
		"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"),
		"POLIS_BASE_URL=https://alice.example",
		"HTTPS_PROXY=http://" + proxy.ln.Addr().String(),
		"HTTP_PROXY=http://" + proxy.ln.Addr().String(),
		"NO_PROXY=", "no_proxy=",
	}
	if r := runPolisIn(t, bin, dir, env, "init"); r.code != 0 {
		t.Fatalf("polis init: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	before := siteHashes(t, dir)
	proxy.reset()

	for _, inv := range invocations {
		for _, flag := range []string{"--help", "-h"} {
			args := append(append([]string(nil), inv...), flag)
			r := runPolisIn(t, bin, dir, env, args...)
			out := r.stdout + r.stderr
			if r.code != 0 {
				t.Errorf("polis %s: exit %d, want 0\n%s", strings.Join(args, " "), r.code, out)
			}
			if !strings.Contains(out, "polis "+inv[0]) || !strings.Contains(strings.ToLower(out), "usage") {
				t.Errorf("polis %s printed no help naming the command:\n%s", strings.Join(args, " "), out)
			}
		}
	}
	if after := siteHashes(t, dir); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("--help changed the site:\nbefore %v\nafter  %v", before, after)
	}
	if seen := proxy.requests(); len(seen) != 0 {
		t.Errorf("--help made network requests: %v", seen)
	}
}

func siteHashes(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		rel, _ := filepath.Rel(dir, p)
		out = append(out, rel+" "+hex.EncodeToString(sum[:]))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}
