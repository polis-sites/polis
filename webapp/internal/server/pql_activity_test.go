// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/notification"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

func seedNotifications(t *testing.T, s *Server, lines ...string) {
	t.Helper()
	key := notification.StateFileKey(s.GetDiscoveryDomain())
	if err := s.Site().Store().Put(context.Background(), key, []byte(strings.Join(lines, "\n")+"\n")); err != nil {
		t.Fatal(err)
	}
}

// activityDS is a discovery service whose unified stream answers events,
// signed as the real one signs.
func activityDS(t *testing.T, events []map[string]interface{}) *httptest.Server {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/polis":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"public_key": string(pub), "key_id": "test-ds"})
		case "/v1/stream/unified":
			var body map[string]interface{}
			raw, _ := json.Marshal(map[string]interface{}{"events": events, "cursor": fmt.Sprint(len(events)), "has_more": false})
			_ = json.Unmarshal(raw, &body)
			sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(body)), priv)
			body["ds_signature"] = sig
			body["ds_key_id"] = "test-ds"
			_ = json.NewEncoder(w).Encode(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ds.Close)
	return ds
}

// ⭐ "all activity about me" is what the site's own sync recorded from the
// discovery service's events: comments on the owner's posts, blessing
// requests and decisions, new and lost followers, newest first, each once.
// Nothing is seeded: a site whose sync records nothing answers nothing.
func TestActivityAboutMeComesFromWhatTheSyncRecords(t *testing.T) {
	s, h := queryRoutes(t)
	me := extractDomainFromURL(s.GetBaseURL())
	post := "https://" + me + "/posts/20261201/hello.md"
	bobComment := "https://bob.example/comments/20261202/re-hello.md"
	myComment := "https://" + me + "/comments/20261203/mine.md"
	at := func(day int) string { return fmt.Sprintf("2026-12-%02dT10:00:00Z", day) }
	ev := func(id int, typ, actor string, payload map[string]interface{}) map[string]interface{} {
		return map[string]interface{}{"id": fmt.Sprint(id), "type": typ, "actor": actor, "created_at": at(id), "signature": "", "payload": payload}
	}
	events := []map[string]interface{}{
		// as the discovery service emits them (core/handlers/content.ts, relationships.ts)
		ev(1, "pub.polis.comment.published", "bob.example", map[string]interface{}{"url": bobComment, "in_reply_to": post, "root_post": post, "target_domain": me, "source_domain": "bob.example"}),
		ev(2, "pub.polis.comment.blessing.requested", "bob.example", map[string]interface{}{"comment_url": bobComment, "in_reply_to": post, "root_post": post, "target_domain": me, "source_domain": "bob.example"}),
		ev(3, "pub.polis.follow.announced", "alice.example", map[string]interface{}{"target_domain": me}),
		ev(4, "pub.polis.follow.announced", "alice.example", map[string]interface{}{"target_domain": me}),                                                                    // a re-announce
		ev(5, "pub.polis.comment.published", me, map[string]interface{}{"url": myComment, "in_reply_to": post, "root_post": post, "target_domain": me, "source_domain": me}), // the owner's own
		ev(6, "pub.polis.post.published", "carol.example", map[string]interface{}{"url": "https://carol.example/posts/20261206/x.md"}),                                       // not about the owner
		ev(7, "pub.polis.comment.blessing.granted", "erin.example", map[string]interface{}{"source_url": myComment, "target_url": "https://erin.example/posts/20261101/y.md", "target_domain": "erin.example", "source_domain": me}),
		ev(8, "pub.polis.follow.removed", "dan.example", map[string]interface{}{"target_domain": me}),
		ev(9, "pub.polis.comment.published", "zed.example", map[string]interface{}{"url": "https://zed.example/comments/20261209/z.md", "root_post": "https://other.example/posts/1/p.md", "target_domain": "other.example", "source_domain": "zed.example"}), // on someone else's post
	}
	s.DiscoveryURL = activityDS(t, events).URL
	notify := mint(t, s, "notify")
	const q = "/v1/query?pql=all+activity+about+me"

	if w := get(t, h, q, notify); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"event"`) {
		t.Fatalf("before any sync: %d %s, want no activity", w.Code, w.Body.String())
	}

	s.registerSyncHandlers()
	if r := s.runUnifiedSync(); r.NewNotifications != 5 {
		t.Errorf("first sync recorded %d, want 5", r.NewNotifications)
	}
	if r := s.runUnifiedSync(); r.NewNotifications != 0 { // the same events again
		t.Errorf("second sync of the same events recorded %d, want 0", r.NewNotifications)
	}

	w := get(t, h, q+"&counts=activity", notify)
	if w.Code != http.StatusOK {
		t.Fatalf("notify: %d %s", w.Code, w.Body.String())
	}
	var env struct {
		Items  []map[string]any `json:"items"`
		Counts map[string]int   `json:"counts"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	var got []string
	for _, it := range env.Items {
		got = append(got, fmt.Sprintf("%v/%v", it["event"], it["actor"]))
	}
	want := []string{"lost-follower/dan.example", "blessing-granted/erin.example", "new-follower/alice.example", "blessing-requested/bob.example", "new-comment/bob.example"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("activity = %v\nwant       %v", got, want)
	}
	if env.Counts["activity"] != 5 {
		t.Errorf("counts = %v", env.Counts)
	}
	byEvent := map[string]map[string]any{}
	for _, it := range env.Items {
		byEvent[fmt.Sprint(it["event"])] = it
	}
	if m := byEvent["new-comment"]["message"]; m != "bob.example commented on hello" {
		t.Errorf("new-comment message = %v", m)
	}
	if l := byEvent["new-comment"]["link"]; l != "/_/write#/posts/20261201/hello.html" {
		t.Errorf("new-comment link = %v, want the post in write", l)
	}
	if l := byEvent["blessing-requested"]["link"]; l != "/_/write/pql/all+comments+on+"+strings.ReplaceAll(post, "/", "%2F")+"+to+bless" {
		t.Errorf("blessing-requested link = %v, want the post's comments to bless", l)
	}
	if p := byEvent["blessing-granted"]["published"]; p != at(7) {
		t.Errorf("blessing-granted published = %v, want %s", p, at(7))
	}

	read := mint(t, s, "read")
	both := mint(t, s, "notify", "read")
	if w := get(t, h, q, read); w.Code != http.StatusForbidden {
		t.Errorf("read scope: %d, want 403 (activity is notify)", w.Code)
	}
	if w := get(t, h, q, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", w.Code)
	}
	// new_for needs read as well as notify: neither alone is enough.
	if w := get(t, h, q+"&new_for=gather", notify); w.Code != http.StatusForbidden {
		t.Errorf("notify alone with new_for: %d, want 403", w.Code)
	}
	if w := get(t, h, q+"&new_for=gather", both); w.Code != http.StatusOK {
		t.Errorf("notify+read with new_for: %d %s", w.Code, w.Body.String())
	}
	// Anyone else's activity is the discovery service's.
	if w := get(t, h, "/v1/query?pql=all+activity+about+alice.example", ""); w.Code != http.StatusBadRequest {
		t.Errorf("about another site: %d, want 400", w.Code)
	}
}

// A followed author's new post recorded by an older writer is not about the
// owner, and is left out of "all activity about me".
func TestActivityAboutMeLeavesOutAFollowedAuthorsPost(t *testing.T) {
	s, h := queryRoutes(t)
	seedNotifications(t, s,
		`{"id":"n1","rule_id":"new-follower","actor":"alice.example","message":"alice.example started following you","created_at":"2026-11-10T10:00:00Z","event_ids":[1]}`,
		`{"id":"n2","rule_id":"new-post","actor":"bob.example","message":"bob.example published a new post","created_at":"2026-11-11T10:00:00Z","event_ids":[2]}`,
	)
	w := get(t, h, "/v1/query?pql=all+activity+about+me", mint(t, s, "notify"))
	var env struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if len(env.Items) != 1 || env.Items[0]["event"] != "new-follower" {
		t.Fatalf("items = %v, want only new-follower", env.Items)
	}
}

// An entry stored in the JavaScript era carries a Date.toString as its time
// (seen on a live site, on a blessing). Every item's published comes back as
// RFC 3339, and one that cannot be read at all is left out, not passed on.
func TestActivityAboutMeTimesAreRFC3339EvenFromOldEntries(t *testing.T) {
	s, h := queryRoutes(t)
	seedNotifications(t, s,
		`{"id":"n1","rule_id":"blessing-granted","actor":"carol.example","message":"carol.example blessed your comment","created_at":"Wed Mar 04 2026 20:22:19 GMT+0000 (Coordinated Universal Time)","event_ids":[1]}`,
		`{"id":"n2","rule_id":"new-follower","actor":"alice.example","message":"alice.example started following you","created_at":"2026-11-10T10:00:00Z","event_ids":[2]}`,
		`{"id":"n3","rule_id":"new-follower","actor":"dan.example","message":"dan.example started following you","created_at":"sometime","event_ids":[3]}`,
	)
	w := get(t, h, "/v1/query?pql=all+activity+about+me", mint(t, s, "notify"))
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var env struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	got := map[string]any{}
	for _, it := range env.Items {
		got[it["id"].(string)] = it["published"]
	}
	if got["n1"] != "2026-03-04T20:22:19Z" || got["n2"] != "2026-11-10T10:00:00Z" {
		t.Errorf("published = %v, want RFC 3339 for n1 and n2", got)
	}
	if v, ok := got["n3"]; !ok || v != nil {
		t.Errorf("n3 (an unreadable time) published = %v, want it left out", v)
	}
}

// ⭐ Every event links to its place in v5 (spec 3.9), worked out from what it
// is about, never the v4 address an older writer stored with it.
func TestActivityAboutMeEventsLinkToTheirV5Places(t *testing.T) {
	s, h := queryRoutes(t)
	me := strings.TrimRight(s.GetBaseURL(), "/")
	post := me + "/posts/20261110/hello.md"
	mine := me + "/comments/20260304/david-hello-world-20260304.md"
	seedNotifications(t, s,
		`{"id":"f1","rule_id":"new-follower","actor":"dana.polis.pub","link":"/_/social/followers","created_at":"2026-11-01T10:00:00Z","event_ids":[1]}`,
		`{"id":"f2","rule_id":"lost-follower","actor":"gone.example","link":"/_/social/followers","created_at":"2026-11-02T10:00:00Z","event_ids":[2]}`,
		// The form seen on a live site: no payload, the comment only in the id.
		`{"id":"blessing-granted:`+mine+`","rule_id":"blessing-granted","actor":"david.polis.pub","link":"/_/comments?filter=blessed","created_at":"2026-11-03T10:00:00Z","event_ids":[3]}`,
		`{"id":"b2","rule_id":"blessing-denied","actor":"erin.example","link":"/_/comments?filter=denied","payload":{"source_url":"https://`+extractDomainFromURL(me)+`/content/pub.polis.core/comment/20261104/mine.md","target_url":"https://erin.example/posts/20261101/x.md"},"created_at":"2026-11-04T10:00:00Z","event_ids":[4]}`,
		`{"id":"c1","rule_id":"new-comment","actor":"bob.example","link":"/_/blessings","payload":{"source_url":"https://bob.example/comments/20261105/c.md","target_url":"`+post+`"},"created_at":"2026-11-05T10:00:00Z","event_ids":[5]}`,
		`{"id":"r1","rule_id":"blessing-requested","actor":"carol.example","link":"/_/blessings","payload":{"source_url":"https://carol.example/comments/20261106/r.md","target_url":"`+post+`"},"created_at":"2026-11-06T10:00:00Z","event_ids":[6]}`,
		`{"id":"r2","rule_id":"blessing-requested","actor":"dan.example","link":"/_/blessings","created_at":"2026-11-07T10:00:00Z","event_ids":[7]}`,
	)
	w := get(t, h, "/v1/query?pql=all+activity+about+me", mint(t, s, "notify"))
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var env struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	got := map[string]any{}
	for _, it := range env.Items {
		got[fmt.Sprint(it["id"])] = it["link"]
	}
	for id, want := range map[string]string{
		"f1":                       "https://dana.polis.pub",
		"f2":                       "https://gone.example",
		"blessing-granted:" + mine: me + "/comments/20260304/david-hello-world-20260304.html",
		"b2":                       "https://" + extractDomainFromURL(me) + "/comments/20261104/mine.html",
		"c1":                       "/_/write#/posts/20261110/hello.html",
		"r1":                       "/_/write/pql/all+comments+on+" + strings.ReplaceAll(post, "/", "%2F") + "+to+bless",
		"r2":                       "/_/write/pql/all+comments+from+all+polis+to+bless",
	} {
		if got[id] != want {
			t.Errorf("%s links to %v, want %s", id, got[id], want)
		}
	}
	for id, link := range got {
		l := fmt.Sprint(link)
		for _, v4 := range []string{"/_/social/", "/_/comments", "/_/blessings", "/_/#"} {
			if strings.HasPrefix(l, v4) {
				t.Errorf("%s still links to a v4 place: %s", id, l)
			}
		}
	}
}
