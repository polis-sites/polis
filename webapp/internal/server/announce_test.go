// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// registrationsDS is a discovery service that, while silent, accepts a
// registration and never answers it, and otherwise keeps what it was sent.
type registrationsDS struct {
	mu       sync.Mutex
	silent   bool
	versions map[string]string
	gone     chan struct{} // closed: the silent requests are dropped unanswered
}

func (d *registrationsDS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	silent := d.silent
	d.mu.Unlock()
	if silent {
		<-d.gone
		panic(http.ErrAbortHandler)
	}
	if r.Method == http.MethodPost && r.URL.Path == "/v1/content" {
		var req struct{ URL, Version string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		d.mu.Lock()
		d.versions[req.URL] = req.Version
		d.mu.Unlock()
		_, _ = w.Write([]byte(`{"success":true}`))
		return
	}
	_, _ = w.Write([]byte(`{"exists":false}`))
}

func registeredAt(t *testing.T, s *Server, ds http.Handler) {
	t.Helper()
	srv := httptest.NewServer(ds)
	t.Cleanup(srv.Close)
	s.DiscoveryURL, s.BaseURL = srv.URL, "https://test-site.polis.pub"
	if err := discovery.WriteRegistrationMarker(s.Site(), srv.URL, "test-site.polis.pub", ""); err != nil {
		t.Fatal(err)
	}
}

// With a discovery service that accepts the connection and never answers, a
// publish and an edit through /v1 (the owner app's route too) answer within
// seconds, the post saved, rendered and readable. The failure in the
// background is logged, and a later sync registers the post as it then is.
func TestPublishingAnswersWhileTheDiscoveryServiceNeverDoes(t *testing.T) {
	s := newConfiguredServer(t)
	s.Logger = NewStdoutLogger(LogLevelBasic)
	ds := &registrationsDS{silent: true, versions: map[string]string{}, gone: make(chan struct{})}
	registeredAt(t, s, ds)
	h := http.NewServeMux()
	mountV1(h, s)
	owner := mint(t, s)

	var path string
	publishing := captureEvents(t, func() {
		for _, c := range []struct{ method, at, body string }{
			{"POST", "/v1/content/post", `{"markdown":"# Saved\n\nversion one"}`},
			{"PUT", "/v1/content/post/x", `{"path":"PATH","markdown":"# Saved\n\nversion two"}`},
		} {
			start := time.Now()
			code, out := apiCall(t, h, c.method, c.at, owner, strings.Replace(c.body, "PATH", path, 1))
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("%s took %s", c.method, took)
			}
			if code >= 300 || out["discovery"] != publish.DiscoveryPending {
				t.Fatalf("%s = %d %v, want it done with discovery pending", c.method, code, out)
			}
			path, _ = out["path"].(string)
		}
		close(ds.gone)
		s.Announcing.Wait()
	})
	post, err := s.Site().Store().Get(t.Context(), path)
	if err != nil || !strings.Contains(string(post), "version two") {
		t.Fatalf("the post is not saved: %v\n%s", err, post)
	}
	if code, out := apiCall(t, h, "GET", "/v1/content/post", "", ""); code != http.StatusOK || out["count"] != float64(1) {
		t.Errorf("the post is not listed: %d %v", code, out)
	}
	failed := 0
	for _, e := range eventsNamed(publishing, "pub.polis.post.announce") {
		if e["result"] == "failed" && e["background"] == true && e["path"] == path && e["error"] != nil && e["op"] != nil {
			failed++
		}
	}
	if failed == 0 {
		t.Errorf("no failed pub.polis.post.announce event: %v", publishing)
	}

	ds.mu.Lock()
	ds.silent = false
	ds.mu.Unlock()
	s.sendOwed() // it failed a moment ago: not yet
	if len(ds.versions) != 0 {
		t.Error("tried again at once")
	}
	key := ".polis/ds/" + discovery.ExtractDomainFromURL(s.DiscoveryURL) + "/posts_owed.json"
	list, err := s.Site().Store().Get(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	owed, _ := publish.OwedPosts(s.Site(), s.DiscoveryURL)
	if len(owed) != 1 {
		t.Fatalf("owed = %v, want the one post", owed)
	}
	old := strings.ReplaceAll(string(list), owed[0].Since, time.Now().Add(-owedRetry).UTC().Format(time.RFC3339))
	if err := s.Site().Store().Put(t.Context(), key, []byte(old), storage.WithMode(0600)); err != nil {
		t.Fatal(err)
	}
	later := captureEvents(t, func() { s.runUnifiedSync() })
	want := publish.ParseFrontmatter(string(post))["current-version"]
	if got := ds.versions["https://test-site.polis.pub/"+path]; got != want {
		t.Errorf("the discovery service has %q after a sync, want %q", got, want)
	}
	if e := eventsNamed(later, "pub.polis.post.announce_owed"); len(e) != 1 || e[0]["registered"] != float64(1) || e[0]["owed"] != float64(0) {
		t.Errorf("pub.polis.post.announce_owed = %v", e)
	}
}

// With the same silent service, a comment, a follow and an unpublish through
// /v1 (the owner app's route too) answer within seconds, done on the site and
// saying the service is still to be told. A later sync tells it all three.
func TestCommentingFollowingAndUnpublishingAnswerWhileTheDiscoveryServiceNeverDoes(t *testing.T) {
	bob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"public_key":"ssh-ed25519 AAAA","author":"Bob"}`))
	}))
	t.Cleanup(bob.Close)
	t.Setenv("POLIS_ORIGIN_OVERRIDES", "bob.example="+bob.URL)
	dsPriv, dsPub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	s := newConfiguredServer(t)
	s.Logger = NewStdoutLogger(LogLevelBasic)
	var mu sync.Mutex
	silent, told := false, map[string]string{}
	gone := make(chan struct{})
	registeredAt(t, s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		quiet := silent
		mu.Unlock()
		if quiet {
			<-gone
			panic(http.ErrAbortHandler)
		}
		answer := map[string]any{"success": true}
		switch {
		case r.URL.Path == "/.well-known/polis":
			answer = map[string]any{"public_key": string(dsPub), "key_id": "k1"}
		case r.Method == http.MethodGet:
			answer = map[string]any{"count": 0, "records": []any{}, "targets": []any{}, "exists": false}
			raw, _ := json.Marshal(answer)
			var plain map[string]any
			_ = json.Unmarshal(raw, &plain)
			sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(plain)), dsPriv)
			answer["ds_signature"], answer["ds_key_id"] = sig, "k1"
		default:
			var body struct {
				Type, URL string
				Payload   struct {
					Target string `json:"target_domain"`
				}
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			told[r.URL.Path+" "+body.Type] = body.URL + body.Payload.Target
			mu.Unlock()
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	h := http.NewServeMux()
	mountV1(h, s)
	owner := mint(t, s)
	code, out := apiCall(t, h, "POST", "/v1/content/post", owner, `{"markdown":"# Going\n\nsoon"}`)
	post, _ := out["path"].(string)
	if code >= 300 || post == "" {
		t.Fatalf("setup: %d %v", code, out)
	}

	mu.Lock()
	silent = true
	clear(told)
	mu.Unlock()
	made := captureEvents(t, func() {
		for _, c := range [][2]string{
			{"/v1/content/comment", `{"in_reply_to":"https://bob.example/content/pub.polis.core/post/20260101/x.md","markdown":"Yes."}`},
			{"/v1/content/follow", `{"url":"https://bob.example"}`},
			{"/v1/content/post/actions/unpublish", `{"path":"` + post + `"}`},
		} {
			start := time.Now()
			code, out := apiCall(t, h, "POST", c[0], owner, c[1])
			took := time.Since(start)
			t.Logf("%s took %s", c[0], took)
			if took > 5*time.Second {
				t.Errorf("%s took %s", c[0], took)
			}
			if code >= 300 || out["discovery"] != announce.Pending {
				t.Errorf("%s = %d %v, want it done with discovery pending", c[0], code, out)
			}
		}
		close(gone)
		s.Announcing.Wait()
	})
	for _, name := range []string{"pub.polis.comment.announce", "pub.polis.follow.announce", "pub.polis.post.unpublish_announce"} {
		e := eventsNamed(made, name)
		if len(e) != 1 || e[0]["result"] != "failed" || e[0]["background"] != true || e[0]["op"] == nil {
			t.Errorf("%s = %v, want the one failure, with its op", name, e)
		}
	}

	mu.Lock()
	silent = false
	mu.Unlock()
	s.sendOwed() // it failed a moment ago: not yet
	if len(told) != 0 {
		t.Errorf("tried again at once: %v", told)
	}
	key := ".polis/ds/" + discovery.ExtractDomainFromURL(s.DiscoveryURL) + "/announcements_owed.json"
	list, err := s.Site().Store().Get(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	old := string(list)
	for _, it := range owedItems(t, s, 3) {
		old = strings.ReplaceAll(old, it.Since, time.Now().Add(-owedRetry).UTC().Format(time.RFC3339))
	}
	if err := s.Site().Store().Put(t.Context(), key, []byte(old), storage.WithMode(0600)); err != nil {
		t.Fatal(err)
	}
	later := captureEvents(t, func() { s.runUnifiedSync() })
	if !strings.Contains(told["/v1/content pub.polis.comment"], "/pub.polis.core/comment/") || told["/v1/stream pub.polis.follow.announced"] != "bob.example" ||
		!strings.HasSuffix(told["/v1/content/unpublish pub.polis.post"], post) {
		t.Errorf("the discovery service was told %v", told)
	}
	e := eventsNamed(later, "pub.polis.site.announce_owed")
	if len(e) != 1 || e[0]["comments"] != 1.0 || e[0]["follows"] != 1.0 || e[0]["unpublished"] != 1.0 || e[0]["owed"] != 0.0 || e[0]["result"] != "ok" {
		t.Errorf("pub.polis.site.announce_owed = %v", e)
	}
	owedItems(t, s, 0)
}

func owedItems(t *testing.T, s *Server, want int) []announce.Item {
	t.Helper()
	items, err := announce.Owed(s.Site(), s.DiscoveryURL)
	if err != nil || len(items) != want {
		t.Errorf("owed = %v, %v; want %d", items, err, want)
	}
	return items
}
