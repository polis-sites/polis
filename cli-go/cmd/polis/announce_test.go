// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// With a discovery service that accepts the connection and never answers,
// polis post and polis republish finish in seconds, the post on the site, and
// say it is not announced and what announces it. That command then does.
func TestPostSaysItIsNotAnnouncedWhenTheDiscoveryServiceNeverAnswers(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	var silent atomic.Bool
	var posts atomic.Int32
	gone := make(chan struct{})
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if silent.Load() {
			select {
			case <-gone:
			case <-r.Context().Done():
			}
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/content" {
			posts.Add(1)
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(ds.Close)
	t.Cleanup(func() { close(gone) })

	bin := filepath.Join(buildPolis(t), "polis")
	dir := t.TempDir()
	env := []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"), "POLIS_BASE_URL=https://alice.example", "DISCOVERY_SERVICE_URL=" + ds.URL}
	if r := runPolisIn(t, bin, dir, env, "init"); r.code != 0 {
		t.Fatalf("polis init: %d\n%s", r.code, r.stderr)
	}
	if err := discovery.WriteRegistrationMarker(storage.At(dir), ds.URL, "alice.example", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.md"), []byte("# Hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	silent.Store(true)
	timed := func(args ...string) dsOffRun {
		t.Helper()
		start := time.Now()
		r := runPolisIn(t, bin, dir, env, args...)
		took := time.Since(start)
		t.Logf("polis %v took %s", args, took)
		if r.code != 0 || took > 15*time.Second {
			t.Errorf("polis %v: exit %d after %s\n%s\n%s", args, r.code, took, r.stdout, r.stderr)
		}
		for _, want := range []string{"published on your site, but not announced", "run: polis register"} {
			if !strings.Contains(r.stderr, want) {
				t.Errorf("polis %v does not say %q:\n%s", args, want, r.stderr)
			}
		}
		return r
	}
	timed("post", "hello.md")
	made, _ := filepath.Glob(filepath.Join(dir, "content", "pub.polis.core", "post", "*", "hello.md"))
	if len(made) != 1 {
		t.Fatalf("the post is not on the site: %v", made)
	}
	rel, _ := filepath.Rel(dir, made[0])
	if r := timed("--json", "republish", rel); !strings.Contains(r.stdout, `"discovery":"failed: the discovery service did not answer in time"`) {
		t.Errorf("the JSON answer does not say the registration failed:\n%s", r.stdout)
	}

	silent.Store(false)
	r := runPolisIn(t, bin, dir, env, "register")
	if r.code != 0 || !strings.Contains(r.stdout, "Announced 1 post(s)") || posts.Load() != 1 {
		t.Errorf("polis register: exit %d, %d posts registered\n%s\n%s", r.code, posts.Load(), r.stdout, r.stderr)
	}
}

// With the same silent service, every other command that tells it something
// finishes in seconds too, with the change on the site, and says what sends
// the rest. polis register then does.
func TestEveryCommandGivesUpOnADiscoveryServiceThatNeverAnswers(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	dsPriv, dsPub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	var silent atomic.Bool
	var mu sync.Mutex
	told, followed := map[string]int{}, map[string]bool{}
	follows := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Sorted(maps.Keys(followed))
	}
	gone := make(chan struct{})
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if silent.Load() {
			select {
			case <-gone:
			case <-r.Context().Done():
			}
			return
		}
		answer := map[string]any{"success": true}
		switch {
		case r.URL.Path == "/.well-known/polis":
			answer = map[string]any{"public_key": string(dsPub), "key_id": "k1"}
		case r.Method == http.MethodGet:
			answer = map[string]any{"count": 0, "records": []any{}, "targets": follows(), "events": []any{}, "exists": false}
			if r.URL.Path == "/v1/stream" && r.URL.Query().Get("type") == "pub.polis.follow.announced" {
				events := []any{}
				for _, d := range follows() {
					events = append(events, map[string]any{"payload": map[string]any{"target_domain": d}})
				}
				answer["events"] = events
			}
			raw, _ := json.Marshal(answer)
			var plain map[string]any
			_ = json.Unmarshal(raw, &plain)
			sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(plain)), dsPriv)
			answer["ds_signature"], answer["ds_key_id"] = sig, "k1"
		default:
			var body struct {
				Type    string
				Payload struct {
					Target string `json:"target_domain"`
				}
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			switch body.Type {
			case "pub.polis.follow.announced":
				followed[body.Payload.Target] = true
			case "pub.polis.follow.removed":
				delete(followed, body.Payload.Target)
			}
			told[r.URL.Path+" "+body.Type]++
			mu.Unlock()
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(ds.Close)
	t.Cleanup(func() { close(gone) })
	author := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"public_key":"ssh-ed25519 AAAA","author":"Bob"}`))
	}))
	t.Cleanup(author.Close)

	bin := filepath.Join(buildPolis(t), "polis")
	dir := t.TempDir()
	env := []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"), "POLIS_BASE_URL=https://alice.example", "DISCOVERY_SERVICE_URL=" + ds.URL,
		"POLIS_ORIGIN_OVERRIDES=bob.example=" + author.URL + ",carol.example=" + author.URL}
	must := func(args ...string) dsOffRun {
		t.Helper()
		r := runPolisIn(t, bin, dir, env, args...)
		if r.code != 0 {
			t.Fatalf("polis %v: exit %d\n%s\n%s", args, r.code, r.stdout, r.stderr)
		}
		return r
	}
	must("init")
	if err := discovery.WriteRegistrationMarker(storage.At(dir), ds.URL, "alice.example", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.md"), []byte("# Hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	must("post", "hello.md")
	must("follow", "https://carol.example")
	var draft struct{ Data struct{ ID string } }
	if err := json.Unmarshal([]byte(must("--json", "comment", "draft", "https://bob.example/content/pub.polis.core/post/20260101/x.md").stdout), &draft); err != nil {
		t.Fatal(err)
	}
	draftFile := filepath.Join(dir, ".polis", "bundles", "pub.polis.core", "comments", "drafts", draft.Data.ID+".md")
	text, err := os.ReadFile(draftFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(draftFile, append(text, []byte("\nYes.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	made, _ := filepath.Glob(filepath.Join(dir, "content", "pub.polis.core", "post", "*", "hello.md"))
	if len(made) != 1 {
		t.Fatalf("setup: %v", made)
	}
	post, _ := filepath.Rel(dir, made[0])
	mu.Lock()
	clear(told)
	mu.Unlock()

	silent.Store(true)
	const later = "polis register"
	for _, c := range []struct {
		code int
		says string
		args []string
	}{
		{1, later, []string{"comment", "sign", draft.Data.ID}},
		{0, later, []string{"follow", "https://bob.example"}},
		{0, later, []string{"unfollow", "https://carol.example"}},
		{0, later, []string{"unpublish", "--yes", post}},
		{1, "did not answer in time", []string{"unpublish", "--yes", "--url", "https://alice.example/content/pub.polis.core/post/20260101/old.md"}},
		{1, "did not answer in time", []string{"register"}},
		{1, "did not answer in time", []string{"unregister", "--force"}},
	} {
		start := time.Now()
		r := runPolisIn(t, bin, dir, env, c.args...)
		took := time.Since(start)
		t.Logf("polis %v took %s", c.args, took)
		if r.code != c.code || took > 15*time.Second {
			t.Errorf("polis %v: exit %d after %s\n%s\n%s", c.args, r.code, took, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stderr, c.says) {
			t.Errorf("polis %v does not say %q:\n%s", c.args, c.says, r.stderr)
		}
	}
	if _, err := os.Stat(made[0]); !os.IsNotExist(err) {
		t.Error("the post is still on the site")
	}

	silent.Store(false)
	r := must("--json", "register")
	if !strings.Contains(strings.Join(strings.Fields(r.stdout), ""), `"announced":{"comments":1,"follows":2,"unpublished":1}`) {
		t.Errorf("polis register does not say what it sent:\n%s\n%s", r.stdout, r.stderr)
	}
	for what, n := range map[string]int{"/v1/content pub.polis.comment": 1, "/v1/stream pub.polis.follow.announced": 1,
		"/v1/stream pub.polis.follow.removed": 1, "/v1/content/unpublish pub.polis.post": 1} {
		if told[what] != n {
			t.Errorf("%s: told %d times, want %d\n%v", what, told[what], n, told)
		}
	}
}
