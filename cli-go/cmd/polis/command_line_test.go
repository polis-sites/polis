// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// commandLine is how a command is called: every argument it can take, given as
// an example. A command whose last argument may be several words is open; one
// that only has subcommands is a group.
type commandLine struct {
	args        []string
	open, group bool
}

// commandLines is every command the dispatcher runs and the command list
// names. ⛔ A new command is added here, or the test below fails: that is what
// makes it say how many arguments it takes.
var commandLines = map[string]commandLine{
	"about":                  {},
	"actor":                  {group: true},
	"actor announce":         {args: []string{"judge.example"}},
	"actor declare-operator": {args: []string{"operator.example"}},
	"actor list":             {},
	"actor register":         {args: []string{"judge.example"}},
	"actor verify":           {args: []string{"./record.json"}},
	"actor withdraw":         {args: []string{"judge.example"}},
	"attest":                 {group: true},
	"attest issue":           {},
	"attest list":            {},
	"attest register":        {args: []string{"some-id"}},
	"attest show":            {args: []string{"some-id"}},
	"attest verify":          {args: []string{"some-id"}},
	"attest withdraw":        {args: []string{"some-id"}},
	"blessing":               {group: true},
	"blessing beseech":       {args: []string{"sha256:abc"}},
	"blessing deny":          {args: []string{"sha256:abc"}},
	"blessing grant":         {args: []string{"sha256:abc"}},
	"blessing requests":      {},
	"blessing sync":          {},
	"branch":                 {args: []string{"export.zip"}},
	"branch announce":        {},
	"branch deploy":          {args: []string{"./alice"}},
	"clone":                  {args: []string{"https://bob.example", "./bob"}},
	"comment":                {group: true},
	"comment draft":          {args: []string{"https://bob.example/posts/hello.md"}},
	"comment list":           {args: []string{"drafts"}},
	"comment send":           {args: []string{"some-id"}},
	"comment sign":           {args: []string{"some-id"}},
	"comment sync":           {},
	"did":                    {},
	"discover":               {},
	"dm":                     {group: true},
	"dm accept-key":          {args: []string{"https://bob.example", "12345"}, open: true},
	"dm config":              {},
	"dm decrypt":             {},
	"dm key":                 {args: []string{"https://bob.example"}},
	"dm list":                {},
	"dm publish-key":         {},
	"dm read":                {args: []string{"some-id"}},
	"dm retry":               {args: []string{"some-id"}},
	"dm send":                {args: []string{"https://bob.example", "hello"}, open: true},
	"extract":                {args: []string{"a.md", "sha256:abc"}},
	"follow":                 {args: []string{"https://bob.example"}},
	"index":                  {},
	"init":                   {},
	"license":                {args: []string{"open"}},
	"mcp":                    {},
	"notifications":          {},
	"notifications clear":    {},
	"notifications list":     {},
	"post":                   {args: []string{"a.md"}},
	"preview":                {args: []string{"https://bob.example/posts/hello.md"}},
	"projection":             {group: true},
	"projection add":         {args: []string{"www.example"}},
	"projection check":       {args: []string{"www.example"}},
	"projection list":        {},
	"projection remove":      {args: []string{"www.example"}},
	"rebuild":                {},
	"recover":                {group: true},
	"recover sign":           {},
	"register":               {},
	"render":                 {},
	"republish":              {args: []string{"posts/20260101/a.md", "a.md"}},
	"rotate-key":             {},
	// The CLI-only binary has no server: every serve is the same refusal. The
	// bundled binary's is tested beside it (webapp/cmd/polis-full).
	"serve":                     {group: true},
	"site":                      {group: true},
	"site rewrite-unsigned":     {args: []string{"metadata/following.json"}},
	"site set author-name":      {args: []string{"Alice"}},
	"site set avatar":           {},
	"site set following-latest": {args: []string{"off"}},
	"site set fonts":            {args: []string{"system"}},
	"site set hosting":          {args: []string{"static"}},
	"site set language":         {args: []string{"fr"}},
	"site set theme":            {args: []string{"pub.polis.themes.vice"}},
	"site set widget":           {args: []string{"off"}},
	"tag":                       {group: true},
	"tag apply":                 {args: []string{"rust", "https://bob.example/posts/hello"}},
	"tag delete":                {args: []string{"rust"}},
	"tag list":                  {},
	"tag remove":                {args: []string{"rust", "https://bob.example/posts/hello"}},
	"tag show":                  {args: []string{"rust"}},
	"unfollow":                  {args: []string{"https://bob.example"}},
	"unpublish":                 {args: []string{"content/pub.polis.core/post/20260101/a.md"}},
	"unregister":                {},
	"validate":                  {args: []string{"."}},
	"version":                   {},
}

// commandLineSite makes a site and returns how to run the binary in it.
func commandLineSite(t *testing.T) (dir string, run func(args ...string) dsOffRun, proxy *recordingProxy) {
	t.Helper()
	bin := filepath.Join(buildPolis(t), "polis")
	proxy = newRecordingProxy(t)
	dir = t.TempDir()
	env := []string{
		"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"),
		"POLIS_BASE_URL=https://alice.example",
		"DISCOVERY_SERVICE_URL=none",
		"HTTPS_PROXY=http://" + proxy.ln.Addr().String(),
		"HTTP_PROXY=http://" + proxy.ln.Addr().String(),
		"NO_PROXY=", "no_proxy=",
	}
	run = func(args ...string) dsOffRun { return runPolisIn(t, bin, dir, env, args...) }
	if r := run("init", "--license", "reserved"); r.code != 0 {
		t.Fatalf("polis init: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	return dir, run, proxy
}

// ⛔ Nothing typed is silently ignored. In every command, an unknown flag
// (before the arguments or after them) and one argument too many are errors:
// exit 1 and, under --json, the invalid_request envelope. The site is
// untouched and nothing is asked of the network.
func TestEveryCommandReadsItsWholeCommandLine(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	names := map[string]bool{}
	for _, n := range append(dispatchedCommands(t), commandListNames(t)...) {
		names[n] = true
	}
	delete(names, "help") // TestHelpNamesACommand
	for n := range names {
		if _, ok := commandLines[n]; !ok {
			t.Errorf("polis %s is not in commandLines: say which arguments it takes", n)
		}
	}
	for n := range commandLines {
		if !names[n] {
			t.Errorf("commandLines has %q, which the CLI does not run", n)
		}
	}

	dir, run, proxy := commandLineSite(t)
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# A\n\nBody.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := siteHashes(t, dir)
	proxy.reset()

	for name, c := range commandLines {
		words := strings.Fields(name)
		line := func(parts ...[]string) []string {
			out := append([]string{}, words...)
			for _, p := range parts {
				out = append(out, p...)
			}
			return out
		}
		check := func(args []string, want string) {
			t.Helper()
			label := "polis " + strings.Join(args, " ")
			if c.group {
				want = "" // an unknown subcommand, in the group's own words
			}
			r := run(append([]string{"--json"}, args...)...)
			var env struct {
				Status string
				Error  struct{ Code, Message string }
			}
			if err := json.Unmarshal([]byte(r.stdout), &env); err != nil {
				t.Errorf("%s --json: %v\n%s%s", label, err, r.stdout, r.stderr)
			} else if r.code != 1 || env.Status != "error" || env.Error.Code != "invalid_request" || !strings.Contains(env.Error.Message, want) {
				t.Errorf("%s --json: exit %d, %+v; want exit 1, invalid_request, %q", label, r.code, env, want)
			}
			if r := run(args...); r.code != 1 || !strings.Contains(r.stderr, want) {
				t.Errorf("%s: exit %d, want 1 and %q on stderr\n%s%s", label, r.code, want, r.stdout, r.stderr)
			}
		}
		unknown := []string{"--no-such-flag"}
		check(line(c.args, unknown), "unknown flag: --no-such-flag")
		if len(c.args) > 0 {
			check(line(unknown, c.args), "unknown flag: --no-such-flag")
		}
		if !c.open {
			check(line(c.args, []string{"one-too-many"}), "unexpected argument: one-too-many")
		}
	}

	if after := siteHashes(t, dir); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("a usage error changed the site:\nbefore %v\nafter  %v", before, after)
	}
	if seen := proxy.requests(); len(seen) != 0 {
		t.Errorf("a usage error made network requests: %v", seen)
	}
}

// The case that made the rule: a licence named after the file is the licence
// the post is signed under, whichever side of the file it is written.
func TestPostPublishesUnderTheLicenceNamedAfterTheFile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	dir, run, _ := commandLineSite(t)
	for file, args := range map[string][]string{
		"after.md":  {"post", "after.md", "--license", "open"},
		"before.md": {"post", "--license", "open", "before.md"},
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("# "+file+"\n\nBody.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := run(append([]string{"--json"}, args...)...)
		var env struct{ Data struct{ Path string } }
		if err := json.Unmarshal([]byte(r.stdout), &env); err != nil || env.Data.Path == "" {
			t.Fatalf("polis %s: %v\n%s%s", strings.Join(args, " "), err, r.stdout, r.stderr)
		}
		post, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(env.Data.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(post), "profile: pub.polis.license.open/1") {
			t.Errorf("polis %s did not publish under open:\n%s", strings.Join(args, " "), post)
		}
	}
}

// After "--" nothing is a flag, the global ones included.
func TestDoubleDashEndsTheGlobalFlagsToo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	_, run, _ := commandLineSite(t)
	r := run("site", "set", "author-name", "--", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `author_name set to "--json"`) {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run("about", "--data-dir"); r.code != 1 || !strings.Contains(r.stderr, "--data-dir requires a value") {
		t.Errorf("--data-dir without a value: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// `polis help post` is `polis post --help`.
func TestHelpNamesACommand(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	_, run, _ := commandLineSite(t)
	for _, words := range [][]string{{"post"}, {"tag", "apply"}, {"clone"}, {"about"}} {
		want := run(append(append([]string{}, words...), "--help")...)
		got := run(append([]string{"help"}, words...)...)
		if got != want || got.code != 0 {
			t.Errorf("polis help %v: %+v, want what --help prints: %+v", words, got, want)
		}
	}
	for _, args := range [][]string{{"help", "nonsense"}, {"help", "--no-such-flag"}} {
		if r := run(args...); r.code != 1 {
			t.Errorf("polis %v: exit %d, want 1", args, r.code)
		}
	}
}

// Every flag set in the CLI is made by newFlagSet and read by parseArgs or
// readArgs: a command that parses for itself is where an argument gets lost.
func TestOnlyTheSharedParserReadsFlags(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "pkg", "cmd", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	own := regexp.MustCompile(`flag\.NewFlagSet\(|flag\.ExitOnError|\b(fs|flags)\.(Parse|Args|Arg|NArg)\(|range args\b|i < len\((sub)?[aA]rgs\)`)
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasSuffix(f, "_test.go") || base == "args.go" || base == "help.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(src), "\n") {
			if !own.MatchString(l) || strings.HasPrefix(strings.TrimSpace(l), "//") {
				continue
			}
			// The global flags, read before the command is known; and serve's
			// --help, before the bundled binary's own parser.
			if base == "root.go" && strings.Contains(l, "i < len(args)") || base == "serve.go" {
				continue
			}
			t.Errorf("%s:%d reads the command line itself; use parseArgs:\n%s", base, i+1, l)
		}
	}
}
