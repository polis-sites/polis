// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/branch"
)

// stdoutOf runs f and returns what it printed.
func stdoutOf(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	f()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	return buf.String()
}

// A site at localhost can't be reached from anywhere else (get started, "On this
// computer only"), so init's next steps don't send it to register: they say how
// to see it here and how to publish it later.
func TestInitOnLocalhostDoesNotSuggestRegister(t *testing.T) {
	oldDataDir, oldJSON, oldBase := dataDir, jsonOutput, baseURL
	defer func() { dataDir, jsonOutput, baseURL = oldDataDir, oldJSON, oldBase }()
	dataDir = t.TempDir()
	jsonOutput = false
	baseURL = "http://localhost:8765"
	t.Setenv("DISCOVERY_SERVICE_URL", "none")

	out := stdoutOf(t, func() { handleInit([]string{}) })
	if strings.Contains(out, "polis register") {
		t.Errorf("init on localhost suggests polis register:\n%s", out)
	}
	for _, want := range []string{"polis serve --port 8765", "only this computer can reach it", "To publish it later", "polis render"} {
		if !strings.Contains(out, want) {
			t.Errorf("init on localhost does not say %q:\n%s", want, out)
		}
	}
}

func TestLocalAddress(t *testing.T) {
	for _, c := range []struct {
		url, port string
		local     bool
	}{
		{"http://localhost:8765", "8765", true},
		{"http://LOCALHOST", "", true},
		{"http://blog.localhost:3000", "3000", true},
		{"http://127.0.0.1:8080", "8080", true},
		{"http://[::1]:9000", "9000", true},
		{"https://alice.polis.pub", "", false},
		{"https://localhost.example.com", "", false},
		{"", "", false},
	} {
		port, local := localAddress(c.url)
		if port != c.port || local != c.local {
			t.Errorf("localAddress(%q) = %q, %v; want %q, %v", c.url, port, local, c.port, c.local)
		}
	}
}

// branch ends with both next steps, a static host and a remote instance, and
// says the recovery key is for the second.
func TestBranchNamesBothNextSteps(t *testing.T) {
	out := stdoutOf(t, func() {
		printBranchResult(&branch.Result{
			Output: "alice.example", FromDomain: "alice.polis.pub", BaseURL: "https://alice.example",
			RecoveryKeyPath: "/home/alice/.polis/recovery/alice.example",
		})
	})
	for _, want := range []string{
		"A static host", "leaving\n    .polis/ and .env out", "moving a hosted site",
		"A remote instance of your own (experimental): polis branch deploy",
		"You need it only on a remote instance", "On a static host, keep it or delete it",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("branch's output does not say %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "how you sign in to the new site the first time") {
		t.Errorf("branch still says the recovery key is how you sign in to the new site, as if every host needed it:\n%s", out)
	}
}
