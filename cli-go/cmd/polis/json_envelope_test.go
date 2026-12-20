// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/cmd"
)

// ⭐ EVERY --json ANSWER IS ONE ENVELOPE, ON STDOUT, AND NOTHING ELSE.
//
//	{"status": "success", "command": …, "data": …}
//	{"status": "error", "command": …, "error": {"code": …, "message": …}}
//
// Every command the dispatcher runs, and every command the command list names
// (subcommands included), is run with --json twice: as typed with no further
// arguments, and with a flag nobody defines. Each run must print exactly one
// JSON document on stdout, in one of the two shapes; `command` is the command
// as typed (its subcommand included); an error's code is one of the documented
// set and it exits non-zero. The lists are read from the source, so a new
// command is covered without anyone remembering to add it.
func TestEveryJSONAnswerIsTheEnvelope(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	commands, names := dispatchedCommands(t), commandListNames(t)
	invocations := map[string][]string{}
	for _, c := range commands {
		invocations[c] = []string{c}
	}
	for _, n := range names {
		invocations[n] = strings.Fields(n)
	}
	delete(invocations, "help") // the command list itself, which is text

	bin := filepath.Join(buildPolis(t), "polis")
	proxy := newRecordingProxy(t)
	dir := t.TempDir()
	env := []string{
		"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"),
		"POLIS_BASE_URL=https://alice.example",
		"DISCOVERY_SERVICE_URL=none",
		"HTTPS_PROXY=http://" + proxy.ln.Addr().String(),
		"HTTP_PROXY=http://" + proxy.ln.Addr().String(),
		"NO_PROXY=", "no_proxy=",
	}
	if r := runPolisIn(t, bin, dir, env, "--json", "init", "--license", "none"); r.code != 0 {
		t.Fatalf("polis --json init: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}

	keys := make([]string, 0, len(invocations))
	for k := range invocations {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	seen := map[string]bool{}
	for _, k := range keys {
		inv := invocations[k]
		want := expectedCommand(inv, names)
		for _, extra := range [][]string{nil, {"--no-such-flag"}} {
			args := append(append([]string{"--json"}, inv...), extra...)
			r := runPolisIn(t, bin, dir, env, args...)
			label := "polis " + strings.Join(args, " ")
			status := checkEnvelope(t, label, r.stdout, want)
			if status == "error" && r.code == 0 {
				t.Errorf("%s: an error answer exited 0", label)
			}
			if status != "" {
				seen[status] = true
			}
		}
	}
	if !seen["success"] || !seen["error"] {
		t.Errorf("the runs should include both a success and an error, saw %v", seen)
	}
}

// checkEnvelope fails unless out is exactly one envelope naming want, and
// returns its status ("" when it is not one).
func checkEnvelope(t *testing.T, label, out, want string) string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	var env map[string]json.RawMessage
	if err := dec.Decode(&env); err != nil {
		t.Errorf("%s: stdout is not a JSON document: %v\n%s", label, err, out)
		return ""
	}
	if _, err := dec.Token(); err != io.EOF {
		t.Errorf("%s: stdout holds more than one JSON document:\n%s", label, out)
	}
	var status, command string
	_ = json.Unmarshal(env["status"], &status)
	_ = json.Unmarshal(env["command"], &command)
	if command != want {
		t.Errorf("%s: command = %q, want %q", label, command, want)
	}
	for k := range env {
		if !slices.Contains([]string{"status", "command", "data", "error", "request_id"}, k) {
			t.Errorf("%s: a member outside the envelope: %q\n%s", label, k, out)
		}
	}
	switch status {
	case "success":
		if _, ok := env["data"]; !ok {
			t.Errorf("%s: a success with no data:\n%s", label, out)
		}
		if _, ok := env["error"]; ok {
			t.Errorf("%s: a success carrying an error:\n%s", label, out)
		}
	case "error":
		var e struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(env["error"], &e); err != nil || e.Message == "" {
			t.Errorf("%s: an error without {code, message}:\n%s", label, out)
		}
		if !slices.Contains(cmd.ErrorCodes, e.Code) {
			t.Errorf("%s: error code %q is not one of the documented set %v", label, e.Code, cmd.ErrorCodes)
		}
		if _, ok := env["data"]; ok {
			t.Errorf("%s: an error carrying data:\n%s", label, out)
		}
	default:
		t.Errorf("%s: status = %q, want success or error\n%s", label, status, out)
		return ""
	}
	return status
}

// expectedCommand is the longest prefix of inv the command list names, else
// its first word.
func expectedCommand(inv, names []string) string {
	for n := len(inv); n > 1; n-- {
		if name := strings.Join(inv[:n], " "); slices.Contains(names, name) {
			return name
		}
	}
	return inv[0]
}

// dispatchedCommands is every command the dispatcher's switch runs.
func dispatchedCommands(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "pkg", "cmd", "root.go"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, "\tswitch command {")
	if start < 0 {
		t.Fatal("the dispatcher's switch is not in root.go")
	}
	s = s[start:]
	s = s[:strings.Index(s, "\n\t}\n")]
	var out []string
	for _, m := range regexp.MustCompile(`\n\tcase "([a-z-]+)"`).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	if len(out) < 30 {
		t.Fatalf("read only %d commands from the dispatcher: %v", len(out), out)
	}
	return out
}

// commandListNames is every command the command list (usageText) names: the
// words after "polis" up to the first placeholder or flag.
func commandListNames(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "pkg", "cmd", "root.go"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, "const usageText = `")
	if start < 0 {
		t.Fatal("usageText is not in root.go")
	}
	s = s[start:]
	s = s[:strings.Index(s, "Examples:")]
	set := map[string]bool{}
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "  polis ") {
			continue
		}
		var words []string
		for _, w := range strings.Fields(line)[1:] {
			if strings.ContainsAny(w[:1], "<[-") || strings.Contains(w, "|") {
				break
			}
			if w != strings.ToLower(w) || !regexp.MustCompile(`^[a-z-]+$`).MatchString(w) {
				break
			}
			words = append(words, w)
			// The description follows two or more spaces; stop at the first word
			// that is not a command word by position (a capitalised description
			// is caught above).
		}
		if len(words) > 0 {
			set[strings.Join(words, " ")] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ⛔ No handler writes anything to stdout under --json but the envelope.
// outputJSON is given only an envelope literal ({"status": "success", …,
// "data": …} or {"status": "error", …, "error": …}) or a call to
// outputSuccess's helpers; nothing else in the package encodes JSON onto
// stdout. TestEveryJSONAnswerIsTheEnvelope runs the commands; this catches the
// branch a run does not reach.
func TestEveryJSONWriteIsTheEnvelope(t *testing.T) {
	dir := filepath.Join("..", "..", "pkg", "cmd")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	// Functions that return an envelope literal, allowed as outputJSON's argument.
	envelopeBuilders := map[string]bool{"blessingRequestsPayload": true}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			// json.NewEncoder(os.Stdout) only in outputJSON.
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewEncoder" && len(call.Args) == 1 {
				if a, ok := call.Args[0].(*ast.SelectorExpr); ok && a.Sel.Name == "Stdout" {
					if !insideFunc(file, call.Pos(), "outputJSON") {
						t.Errorf("%s: JSON encoded onto stdout outside outputJSON", fset.Position(call.Pos()))
					}
				}
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "outputJSON" || len(call.Args) != 1 {
				return true
			}
			switch arg := call.Args[0].(type) {
			case *ast.CompositeLit:
				if !isEnvelopeLiteral(arg) {
					t.Errorf("%s: outputJSON given a map that is not the envelope (status success with data, or error)", fset.Position(call.Pos()))
				}
			case *ast.CallExpr:
				if fn, ok := arg.Fun.(*ast.Ident); !ok || !envelopeBuilders[fn.Name] {
					t.Errorf("%s: outputJSON given the result of a call that is not known to build the envelope; use outputSuccess", fset.Position(call.Pos()))
				}
			default:
				t.Errorf("%s: outputJSON given a value that is not an envelope literal; use outputSuccess", fset.Position(call.Pos()))
			}
			return true
		})
	}
}

func isEnvelopeLiteral(lit *ast.CompositeLit) bool {
	keys := map[string]string{}
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		k, ok := kv.Key.(*ast.BasicLit)
		if !ok {
			return false
		}
		key, _ := strconv.Unquote(k.Value)
		val := ""
		if v, ok := kv.Value.(*ast.BasicLit); ok {
			val, _ = strconv.Unquote(v.Value)
		}
		keys[key] = val
	}
	_, hasData := keys["data"]
	_, hasError := keys["error"]
	switch keys["status"] {
	case "success":
		return hasData && !hasError
	case "error":
		return hasError && !hasData
	}
	return false
}

func insideFunc(file *ast.File, pos token.Pos, name string) bool {
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Pos() <= pos && pos <= fn.End() {
			return true
		}
	}
	return false
}
