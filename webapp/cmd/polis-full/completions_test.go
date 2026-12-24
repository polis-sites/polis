// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const completionsDir = "../../../completions"

// zshFlagRe is a flag zsh offers, as _arguments declares it: '--all[…]'.
var zshFlagRe = regexp.MustCompile(`'\*?(--?[a-z][a-z-]*)\[`)

// longFlagRe is any long flag named in the file, descriptions included.
var longFlagRe = regexp.MustCompile(`(--[a-z][a-z-]*)`)

// usageLineRe is a command in the CLI's command list: the fixed words after
// polis, up to its first argument, flag or description.
var usageLineRe = regexp.MustCompile(`(?m)^  polis ([a-z][a-z-]*(?: [a-z][a-z-]*)*)(?:  | [<\[|-]|$)`)

// helpFlagRe is a flag a command's help lists on a line of its own, as the
// flag package (-name) or the page (--name) writes it. Short aliases are left
// out: completing one saves nothing.
var helpFlagRe = regexp.MustCompile(`(?m)^ +(?:-[a-z], +)?--?([a-z][a-z-]+)`)

// unofferedFlags are taken by the CLI and deliberately not offered.
var unofferedFlags = map[string]bool{
	"rebuild --notifications": true, // deprecated: polis notifications clear
	"render --base-url":       true, // overrides for a build script
	"render --cli-themes-dir": true,
}

// fixedWordsAfter are the places a command takes one of a few words.
var fixedWordsAfter = [][]string{
	{"actor"}, {"attest"}, {"blessing"}, {"branch"}, {"comment"}, {"comment", "list"}, {"dm"}, {"license"},
	{"notifications"}, {"projection"}, {"recover"}, {"site"}, {"site", "set"}, {"site", "set", "fonts"},
	{"site", "set", "widget"}, {"tag"},
}

func contains(list []string, w string) bool {
	for _, l := range list {
		if l == w {
			return true
		}
	}
	return false
}

func flagsIn(re *regexp.Regexp, text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

// TestCompletionCLI is not a test of its own: it is the CLI itself, run as a
// child by the test below.
func TestCompletionCLI(t *testing.T) {
	args := os.Getenv("COMPLETION_ARGS_UNDER_TEST")
	if args == "" {
		t.Skip("run by TestCompletionsOfferOnlyFlagsTheCLITakes")
	}
	os.Args = append([]string{"polis"}, strings.Split(args, "|")...)
	main()
}

// ⛔ The shell completions offer no flag the CLI refuses. bash's completion is
// run, word by word, for every command and subcommand it offers, and the CLI
// (this binary, so its own flag declarations) is asked about every flag that
// comes back. zsh's offers the same flags for each command. ⛔ And they leave
// out nothing the CLI's own help names, so a new command, setting or flag
// cannot ship without its completion.
func TestCompletionsOfferOnlyFlagsTheCLITakes(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	script, err := filepath.Abs(filepath.Join(completionsDir, "polis.bash"))
	if err != nil {
		t.Fatal(err)
	}
	dir, home := t.TempDir(), t.TempDir()

	// What completing cur after words offers.
	complete := func(words []string, cur string) []string {
		line := append(append([]string{"polis"}, words...), cur)
		c := exec.Command(bash, append([]string{"--norc", "-c", //nolint:gosec // G204: the repository's own completion script
			`source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$(($# - 1)); _polis_completion; printf '%s\n' "${COMPREPLY[@]}"`,
			"bash", script}, line...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("completing %q: %v\n%s", line, err, out)
		}
		return strings.Fields(string(out))
	}

	polis := func(args ...string) (string, int) {
		c := exec.Command(os.Args[0], "-test.run=^TestCompletionCLI$") //nolint:gosec // G204: this test binary
		c.Dir = dir
		c.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "DISCOVERY_SERVICE_URL=none",
			"COMPLETION_ARGS_UNDER_TEST=" + strings.Join(args, "|")}
		out, _ := c.CombinedOutput() // the exit status says whether it worked
		return string(out), c.ProcessState.ExitCode()
	}
	if out, code := polis("init", "--license", "none"); code != 0 {
		t.Fatalf("polis init: exit %d\n%s", code, out)
	}

	// Why the CLI refuses the flag, "" when it takes it. ⛔ An unknown flag
	// after it ends the run, so nothing is ever done; "=" keeps a flag that
	// wants a value from taking that one as its value.
	refusal := func(words []string, flag string) string {
		text, code := polis(append(append([]string{}, words...), flag+"=x", "--no-such-flag")...)
		if code != 1 || strings.Contains(text, "unknown flag: "+flag+"=x") {
			return text
		}
		// The flag was read: the run ended at the next one, or at its value.
		if strings.Contains(text, "unknown flag: --no-such-flag") || strings.Contains(text, "invalid boolean value") ||
			strings.Contains(text, "invalid value") || strings.Contains(text, "not a port") {
			return ""
		}
		return text
	}

	offered := map[string]map[string]bool{} // by top-level command
	asked := 0
	var walk func(words []string)
	walk = func(words []string) {
		for _, f := range complete(words, "-") {
			if !strings.HasPrefix(f, "-") {
				continue
			}
			offered[words[0]][f] = true
			if f == "--json" || f == "--help" {
				continue // read for every command, before its own flags
			}
			asked++
			if why := refusal(words, f); why != "" {
				t.Errorf("polis.bash offers %s after polis %s, which refuses it:\n%s", f, strings.Join(words, " "), why)
			}
		}
		if len(words) == 3 {
			return
		}
		for _, w := range complete(words, "") {
			if !strings.HasPrefix(w, "-") {
				walk(append(append([]string{}, words...), w))
			}
		}
	}
	for _, c := range complete(nil, "") {
		if !strings.HasPrefix(c, "-") {
			offered[c] = map[string]bool{}
			walk([]string{c})
		}
	}
	if len(offered) < 30 || asked < 30 {
		t.Fatalf("only %d commands and %d flags were completed: the walk is broken", len(offered), asked)
	}
	if refusal([]string{"discover"}, "--since") == "" {
		t.Error("the check does not see a flag the CLI refuses")
	}

	// ⛔ And they miss nothing the CLI's help names: each command, subcommand
	// and setting in the command list, and each flag in a command's own help.
	usage, code := polis("--help")
	if code != 0 {
		t.Fatalf("polis --help: exit %d\n%s", code, usage)
	}
	list, _, _ := strings.Cut(usage, "\nExamples:")
	named := 0
	flags := map[string]map[string]bool{}
	for _, m := range usageLineRe.FindAllStringSubmatch(list, -1) {
		var words []string
		for _, w := range strings.Fields(m[1]) {
			if !contains(complete(words, ""), w) {
				t.Errorf("polis.bash does not offer %q after polis %s", w, strings.Join(words, " "))
			}
			words = append(words, w)
			named++
		}
		if len(words) > 0 && flags[words[0]] == nil {
			flags[words[0]] = map[string]bool{}
		}
	}
	if named < 60 || len(flags) < 30 {
		t.Fatalf("only %d words of %d commands were read from the command list", named, len(flags))
	}
	flagsRead := 0
	for name := range flags {
		help, _ := polis(name, "--help")
		if name == "branch" {
			sub, _ := polis("branch", "deploy", "--help")
			help += "\n" + sub
		}
		for _, m := range helpFlagRe.FindAllStringSubmatch(help, -1) {
			f := "--" + m[1]
			if unofferedFlags[name+" "+f] {
				continue
			}
			flagsRead++
			if !offered[name][f] && f != "--json" && f != "--help" {
				t.Errorf("polis %s takes %s, which polis.bash never offers", name, f)
			}
		}
	}
	if flagsRead < 60 {
		t.Fatalf("only %d flags were read from the commands' help", flagsRead)
	}

	// zsh: its top-level commands are bash's, what it offers in each command's block is what bash offers there,
	// and no description names another flag.
	zsh, err := os.ReadFile(filepath.Join(completionsDir, "polis.zsh"))
	if err != nil {
		t.Fatal(err)
	}
	any := map[string]bool{"--json": true, "--help": true}
	for _, flags := range offered {
		for f := range flags {
			any[f] = true
		}
	}
	body := string(zsh)
	for f := range flagsIn(longFlagRe, body) {
		if !any[f] {
			t.Errorf("polis.zsh names %s, which no command takes", f)
		}
	}
	for name := range offered {
		if !strings.Contains(body, "\n        '"+name+":") {
			t.Errorf("polis.zsh does not offer the command %s", name)
		}
	}
	// The fixed words bash offers after a command, zsh offers too.
	for _, words := range fixedWordsAfter {
		for _, w := range complete(words, "") {
			if !regexp.MustCompile(`[\n ('` + "`" + `]` + regexp.QuoteMeta(w) + `[ :)\\]`).MatchString(body) {
				t.Errorf("polis.zsh does not offer %q after polis %s", w, strings.Join(words, " "))
			}
		}
	}
	blocks := regexp.MustCompile(`(?ms)^ {8}([a-z|-]+)\)\n(.*?)^ {12};;`).FindAllStringSubmatch(body, -1)
	seen := map[string]bool{}
	for _, b := range blocks {
		for _, name := range strings.Split(b[1], "|") {
			seen[name] = true
			got, want := flagsIn(zshFlagRe, b[2]), offered[name]
			if g, w := flagList(got), flagList(want); g != w {
				t.Errorf("polis %s: polis.zsh offers %s, polis.bash %s", name, g, w)
			}
		}
	}
	for name := range offered {
		if !seen[name] {
			t.Errorf("polis.zsh has no block for %s", name)
		}
	}
}

// flagList is a set of flags in order, less the two every command takes.
func flagList(flags map[string]bool) string {
	var out []string
	for f := range flags {
		if f != "--json" && f != "--help" {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return fmt.Sprint(out)
}
