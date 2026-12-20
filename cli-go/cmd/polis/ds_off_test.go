// SPDX-License-Identifier: AGPL-3.0-only

package main

// DISCOVERY_SERVICE_URL=none switches the discovery service off.
//
// ⭐ The discovery service is optional: with it off, every command does its
// local part, sends nothing to any discovery service, and says in one line on
// stderr what it skipped; a command that is nothing but a discovery-service
// call refuses, saying so. These tests run the real binary with every request
// it makes routed through a recording proxy that answers none of them, so a
// request to ANY host, the default discovery service included, is seen and
// never reaches the network.

import (
	"bufio"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// recordingProxy accepts connections, records the request line of each (a
// CONNECT host:port for https, an absolute URL for http), and closes it.
type recordingProxy struct {
	ln   net.Listener
	mu   sync.Mutex
	seen []string
}

func newRecordingProxy(t *testing.T) *recordingProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &recordingProxy{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			p.mu.Lock()
			p.seen = append(p.seen, strings.TrimSpace(line))
			p.mu.Unlock()
			_ = c.Close() // never forwarded: nothing reaches the network
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return p
}

func (p *recordingProxy) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

func (p *recordingProxy) reset() {
	p.mu.Lock()
	p.seen = nil
	p.mu.Unlock()
}

type dsOffRun struct {
	stdout, stderr string
	code           int
}

func runPolisIn(t *testing.T, bin, dir string, env []string, args ...string) dsOffRun {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("polis %v: %v", args, err)
	}
	return dsOffRun{out.String(), errb.String(), code}
}

func TestWithTheDiscoveryServiceOffNothingIsSentToOne(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	bin := filepath.Join(buildPolis(t), "polis")
	proxy := newRecordingProxy(t)
	home := t.TempDir()
	dir := t.TempDir()
	envWith := func(ds string) []string {
		return []string{
			"HOME=" + home, "PATH=" + os.Getenv("PATH"),
			"POLIS_BASE_URL=https://alice.example",
			"DISCOVERY_SERVICE_URL=" + ds,
			"HTTPS_PROXY=http://" + proxy.ln.Addr().String(),
			"HTTP_PROXY=http://" + proxy.ln.Addr().String(),
			"NO_PROXY=", "no_proxy=",
		}
	}
	off := envWith("none")

	if r := runPolisIn(t, bin, dir, off, "init"); r.code != 0 {
		t.Fatalf("polis init: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.md"), []byte("# Hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Commands with local work: they succeed, do it, and say what they skipped.
	local := []struct {
		args  []string
		check func(dir string) error
	}{
		{args: []string{"post", "hello.md"}},
		{args: []string{"about"}},
		{args: []string{"validate"}},
		{args: []string{"tag", "apply", "notes", "https://alice.example/posts/hello.html"}},
		{args: []string{"notifications"}},
		// Reads the followed sites themselves (none are followed here, so it
		// sends nothing).
		{args: []string{"discover"}},
	}
	for _, c := range local {
		r := runPolisIn(t, bin, dir, off, c.args...)
		if r.code != 0 {
			t.Errorf("polis %v with the DS off: exit %d, want 0\n%s\n%s", c.args, r.code, r.stdout, r.stderr)
			continue
		}
		if c.args[0] != "about" && !strings.Contains(r.stderr, "Discovery service is off (DISCOVERY_SERVICE_URL=none): skipped ") {
			t.Errorf("polis %v with the DS off did not say what it skipped; stderr:\n%s", c.args, r.stderr)
		}
	}
	posts, _ := filepath.Glob(filepath.Join(dir, "content", "pub.polis.core", "post", "*", "hello.md"))
	if len(posts) != 1 {
		t.Fatalf("polis post with the DS off did not publish here: %v", posts)
	}
	rel, _ := filepath.Rel(dir, posts[0])
	for _, args := range [][]string{{"republish", rel}, {"unpublish", "--yes", rel}} {
		r := runPolisIn(t, bin, dir, off, args...)
		if r.code != 0 || !strings.Contains(r.stderr, "Discovery service is off (DISCOVERY_SERVICE_URL=none): skipped ") {
			t.Errorf("polis %v with the DS off: exit %d, want 0 and a line saying what it skipped\n%s\n%s", args, r.code, r.stdout, r.stderr)
		}
	}
	if r := runPolisIn(t, bin, dir, off, "about"); !strings.Contains(r.stdout, "URL: none (DISCOVERY_SERVICE_URL=none)") {
		t.Errorf("polis about does not say the DS is off:\n%s", r.stdout)
	}

	// Commands that are nothing but a discovery-service call refuse, saying why.
	for _, args := range [][]string{
		{"register", "--allow-display-website"},
		{"blessing", "requests"},
		{"blessing", "sync"},
		{"comment", "sync"},
	} {
		r := runPolisIn(t, bin, dir, off, args...)
		if r.code == 0 {
			t.Errorf("polis %v with the DS off: exit 0, want a refusal", args)
		}
		if !strings.Contains(r.stderr, "discovery service is off (DISCOVERY_SERVICE_URL=none)") {
			t.Errorf("polis %v with the DS off did not say the DS is off; stderr:\n%s", args, r.stderr)
		}
	}

	if got := proxy.requests(); len(got) != 0 {
		t.Errorf("with DISCOVERY_SERVICE_URL=none the CLI made %d request(s), want none:\n%s", len(got), strings.Join(got, "\n"))
	}

	// ⭐ The control: the proxy does see a discovery-service request when there
	// is a discovery service, so the empty list above is evidence, not a proxy
	// that was never used. (A .invalid host: the proxy answers nothing anyway.)
	proxy.reset()
	runPolisIn(t, bin, dir, envWith("https://ds.invalid"), "about")
	if got := proxy.requests(); len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "ds.invalid") {
		t.Fatalf("control: with a discovery service set, the proxy saw %v; want a request to ds.invalid", got)
	}
}
