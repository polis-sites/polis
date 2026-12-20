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

func TestServeReadsItsOptions(t *testing.T) {
	got := parseServeArgs([]string{"--mirror", "-d", "./site", "--port=4100", "--reader", "--dev"})
	want := server.CommandLine{DataDir: "./site", Options: server.RunOptions{
		Port: 4100, DataMode: server.DataModeMirror, Surface: server.SurfaceReader, DevMode: true}}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := parseServeArgs(nil); got != (server.CommandLine{DataDir: "."}) {
		t.Errorf("no options: %+v", got)
	}
}

// A mistyped option ends the run before a server starts, under --json in the
// error envelope. The test runs itself to see the exit.
func TestServeRefusesWhatItDoesNotKnow(t *testing.T) {
	if args := os.Getenv("SERVE_ARGS_UNDER_TEST"); args != "" {
		parseServeArgs(strings.Split(args, "|"))
		return
	}
	for args, want := range map[string]string{
		"--prot|4100":      "unknown flag: --prot",
		"./site":           "unexpected argument: ./site",
		"--data-dir":       "--data-dir requires a value",
		"--port|99999":     "not a port",
		"--owner|--mirror": "conflicts with --owner",
	} {
		run := func(args string) (string, string, int) {
			c := exec.Command(os.Args[0], "-test.run=^TestServeRefusesWhatItDoesNotKnow$") //nolint:gosec // G204: this test binary
			c.Env = append(os.Environ(), "SERVE_ARGS_UNDER_TEST="+args)
			var out, errb strings.Builder
			c.Stdout, c.Stderr = &out, &errb
			_ = c.Run() // the exit status is read below
			return out.String(), errb.String(), c.ProcessState.ExitCode()
		}
		if _, stderr, code := run(args); code != 1 || !strings.Contains(stderr, want) {
			t.Errorf("serve %s: exit %d, %q; want exit 1 and %q", args, code, stderr, want)
		}
		out, _, code := run(args + "|--json")
		var env struct {
			Status, Command string
			Error           struct{ Code, Message string }
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil || code != 1 ||
			env.Command != "serve" || env.Error.Code != "invalid_request" || !strings.Contains(env.Error.Message, want) {
			t.Errorf("serve %s --json: exit %d, %v, %s", args, code, err, out)
		}
	}
}
