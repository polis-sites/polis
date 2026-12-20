// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/polis-sites/polis/webapp/internal/server"
)

// Every documented way to start it still does.
func TestServerReadsItsOptions(t *testing.T) {
	for args, want := range map[string]server.CommandLine{
		"":                 {DataDir: "."},
		"--data-dir /path": {DataDir: "/path"},
		"-d /path":         {DataDir: "/path"},
		"--port 8080":      {DataDir: ".", Options: server.RunOptions{Port: 8080}},
		"-p 8080 --dev":    {DataDir: ".", Options: server.RunOptions{Port: 8080, DevMode: true}},
		"--mirror":         {DataDir: ".", Options: server.RunOptions{DataMode: server.DataModeMirror}},
		"--owner --reader": {DataDir: ".", Options: server.RunOptions{DataMode: server.DataModeOwner, Surface: server.SurfaceReader}},
		"--editor":         {DataDir: ".", Options: server.RunOptions{Surface: server.SurfaceEditor}},
	} {
		if got := parseArgs(strings.Fields(args)); got != want {
			t.Errorf("polis-server %s: got %+v, want %+v", args, got, want)
		}
	}
}

// A mistyped option or a stray argument ends the run before a server starts,
// under --json in the error envelope. The test runs itself to see the exit.
func TestServerRefusesWhatItDoesNotKnow(t *testing.T) {
	if args := os.Getenv("SERVER_ARGS_UNDER_TEST"); args != "" {
		parseArgs(strings.Split(args, "|"))
		return
	}
	run := func(args string) (string, string, int) {
		c := exec.Command(os.Args[0], "-test.run=^TestServerRefusesWhatItDoesNotKnow$") //nolint:gosec // G204: this test binary
		c.Env = append(os.Environ(), "SERVER_ARGS_UNDER_TEST="+args)
		var out, errb strings.Builder
		c.Stdout, c.Stderr = &out, &errb
		_ = c.Run() // the exit status is read below
		return out.String(), errb.String(), c.ProcessState.ExitCode()
	}
	for args, want := range map[string]string{
		"--prot|4100":       "unknown flag: --prot",
		"./site":            "unexpected argument: ./site",
		"--data-dir":        "--data-dir requires a value",
		"--port|99999":      "not a port",
		"--editor|--reader": "conflicts with --editor",
	} {
		if _, stderr, code := run(args); code != 1 || !strings.Contains(stderr, want) || !strings.Contains(stderr, "Usage: polis-server [") {
			t.Errorf("polis-server %s: exit %d, %q; want exit 1, %q and its usage line", args, code, stderr, want)
		}
		out, _, code := run(args + "|--json")
		var env struct {
			Command string
			Error   struct{ Code, Message string }
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil || code != 1 ||
			env.Command != "polis-server" || env.Error.Code != "invalid_request" || !strings.Contains(env.Error.Message, want) {
			t.Errorf("polis-server %s --json: exit %d, %v, %s", args, code, err, out)
		}
	}
	if out, _, code := run("--help"); code != 0 || !strings.Contains(out, "polis-server [options]") {
		t.Errorf("--help: exit %d\n%s", code, out)
	}
}
