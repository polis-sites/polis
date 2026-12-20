// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A first `polis post` on a fresh site prints no raw JSON log line to the
// terminal, with no address set or with the discovery service switched off;
// it says in words what it did with the user's file and what it skipped. A
// skipped emit is a log record, and goes to POLIS_LOG_FILE with a reason that
// says the discovery service is off.
func TestAFirstPostPrintsNoLogLineAndSaysWhatItDid(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := filepath.Join(buildPolis(t), "polis")
	proxy := newRecordingProxy(t)
	home := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "cli.log")
	base := []string{
		"HOME=" + home, "PATH=" + os.Getenv("PATH"),
		"HTTPS_PROXY=http://" + proxy.ln.Addr().String(),
		"HTTP_PROXY=http://" + proxy.ln.Addr().String(),
		"NO_PROXY=", "no_proxy=",
	}
	for _, c := range []struct {
		name string
		env  []string
		says string
	}{
		{"no address yet", nil, "POLIS_BASE_URL is not set"},
		{"discovery service off", []string{"POLIS_BASE_URL=https://alice.example", "DISCOVERY_SERVICE_URL=none", "POLIS_LOG_FILE=" + logFile}, "Discovery service is off"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			env := append(append([]string(nil), base...), c.env...)
			if r := runPolisIn(t, bin, dir, env, "init"); r.code != 0 {
				t.Fatalf("polis init: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
			}
			if err := os.WriteFile(filepath.Join(dir, "hello.md"), []byte("# Hello\n\nworld\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			r := runPolisIn(t, bin, dir, env, "post", "hello.md")
			if r.code != 0 {
				t.Fatalf("polis post: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
			}
			for _, line := range strings.Split(r.stdout+"\n"+r.stderr, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "{") {
					t.Errorf("polis post printed a raw log line: %s", line)
				}
			}
			if !strings.Contains(r.stdout, "Moved hello.md into the site") || !strings.Contains(r.stdout, "it is no longer at hello.md") {
				t.Errorf("polis post did not say what it did with hello.md:\n%s", r.stdout)
			}
			if !strings.Contains(r.stderr, c.says) {
				t.Errorf("polis post did not say %q:\n%s", c.says, r.stderr)
			}
		})
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"action":"pub.polis.emit.suppressed"`) || !strings.Contains(string(data), `"reason":"ds_off"`) {
		t.Errorf("the log file has no ds_off suppression record:\n%s", data)
	}
	if strings.Contains(string(data), "config_missing") {
		t.Errorf("the DS was switched off, but the log says config_missing:\n%s", data)
	}
}
