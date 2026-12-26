// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/feed"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// exactDS is a discovery service that matches addresses as the real one does:
// exactly, as text. It holds comments and blessing requests, and records the
// decisions it accepted.
type exactDS struct {
	mu       sync.Mutex
	comments []map[string]any // url, in_reply_to, actor
	requests []map[string]any // source_url, target_url, root_post, status, actor
	decided  []string         // "<action> <source> <target>"
	srv      *httptest.Server
}

func newExactDS(t *testing.T) *exactDS {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	d := &exactDS{}
	signed := func(w http.ResponseWriter, records []map[string]any) {
		raw, _ := json.Marshal(map[string]any{"count": len(records), "records": records})
		var body map[string]interface{}
		_ = json.Unmarshal(raw, &body)
		sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(body)), priv)
		body["ds_signature"], body["ds_key_id"] = sig, "test-ds"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	d.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/.well-known/polis":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"public_key": string(pub), "key_id": "test-ds"})
		case r.URL.Path == "/v1/content":
			out := []map[string]any{}
			for i, c := range d.comments {
				if c["in_reply_to"] == q.Get("metadata.in_reply_to") {
					out = append(out, map[string]any{"id": i + 1, "type": "pub.polis.comment", "url": c["url"], "actor": c["actor"], "version": "sha256:c",
						"created_at": fmt.Sprintf("2026-11-13T1%d:00:00Z", i), "metadata": map[string]any{"in_reply_to": c["in_reply_to"]}})
				}
			}
			signed(w, out)
		case r.URL.Path == "/v1/relationships" && r.Method == http.MethodGet:
			out := []map[string]any{}
			for i, c := range d.requests {
				if (q.Get("status") != "" && q.Get("status") != c["status"]) || (q.Get("source_url") != "" && q.Get("source_url") != c["source_url"]) ||
					(q.Get("target_url") != "" && q.Get("target_url") != c["target_url"]) {
					continue
				}
				out = append(out, map[string]any{"id": i + 1, "type": "pub.polis.comment.blessing", "source_url": c["source_url"], "target_url": c["target_url"],
					"actor": c["actor"], "status": c["status"], "created_at": "2026-11-13T10:00:00Z", "metadata": map[string]any{"root_post": c["root_post"], "comment_version": "sha256:c"}})
			}
			signed(w, out)
		case r.URL.Path == "/v1/relationships":
			var in struct {
				Source string `json:"source_url"`
				Target string `json:"target_url"`
				Action string `json:"action"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			for _, c := range d.requests {
				if c["source_url"] == in.Source && c["target_url"] == in.Target {
					d.decided = append(d.decided, in.Action+" "+in.Source+" "+in.Target)
					_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"Relationship not found"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(d.srv.Close)
	return d
}

func (d *exactDS) add(comment, inReplyTo, rootPost, status string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	actor := extractDomainFromURL(comment)
	d.comments = append(d.comments, map[string]any{"url": comment, "in_reply_to": inReplyTo, "actor": actor})
	d.requests = append(d.requests, map[string]any{"source_url": comment, "target_url": inReplyTo, "root_post": rootPost, "status": status, "actor": actor})
}

func publishAt(t *testing.T, h http.Handler, token, title, at string) {
	t.Helper()
	body := map[string]string{"markdown": "# " + title + "\n\nwords"}
	if at != "" {
		body["page_path"] = at
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/content/post", strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("publish %s: %d %s", title, w.Code, w.Body.String())
	}
}

// ⭐ A post's page, its source, the older /posts/ form and an address its author
// gave it: whichever the comments carry and whichever the page asks by, the
// owner sees the same waiting count, waiting list and thread, and a decision
// reaches the discovery service with the address the request was made with.
func TestTheOwnerDecidesACommentWhateverAddressItNamesThePostBy(t *testing.T) {
	s, h := queryRoutes(t)
	full := mint(t, s)
	publishAt(t, h, full, "Dated", "")
	publishAt(t, h, full, "Placed", "/writing/placed")
	ds := newExactDS(t)
	s.DiscoveryURL = ds.srv.URL
	base := strings.TrimRight(s.GetBaseURL(), "/")
	if err := discovery.WriteRegistrationMarker(s.Site(), s.DiscoveryURL, extractDomainFromURL(base), ""); err != nil {
		t.Fatal(err)
	}

	page := map[string]string{} // title → the address the post's item carries
	for _, p := range queryItems(t, h, "/v1/query?pql=all+posts+from+me", full) {
		page[fmt.Sprint(p["title"])] = fmt.Sprint(p["url"])
	}
	dated := strings.TrimSuffix(strings.TrimPrefix(page["Dated"], "/posts/"), ".html")
	if dated == "" || strings.Contains(dated, ".") {
		t.Fatalf("the dated post's item address = %q", page["Dated"])
	}
	source := base + "/content/pub.polis.core/post/" + dated + ".md"
	older := base + "/posts/" + dated + ".md"
	placed := base + "/content/pub.polis.core/post/writing/placed.md"
	reply := base + "/content/pub.polis.core/comment/20261113/mine.md"

	ds.add("https://a.example/content/pub.polis.core/comment/20261113/a.md", source, source, "pending")
	ds.add("https://b.example/comments/20261113/b.md", older, older, "pending")
	ds.add("https://c.example/content/pub.polis.core/comment/20261113/c.md", reply, source, "pending") // on a comment in the post's thread
	ds.add("https://d.example/content/pub.polis.core/comment/20261113/d.md", placed, placed, "pending")
	ds.add("https://e.example/comments/20261113/e.md", older, older, "granted")
	ds.add("https://f.example/content/pub.polis.core/comment/20261113/f.md", base+"/content/pub.polis.core/post/20200101/gone.md", "", "pending") // its post is gone

	waiting := map[string]any{}
	for _, p := range queryItems(t, h, "/v1/query?pql=all+posts+from+me", full) {
		waiting[fmt.Sprint(p["title"])] = p["waiting"]
	}
	if want := map[string]any{"Dated": float64(3), "Placed": float64(1)}; !reflect.DeepEqual(waiting, want) {
		t.Fatalf("waiting counts = %v, want %v (items at %v)", waiting, want, page)
	}
	for title, want := range map[string]int{"Dated": 3, "Placed": 1} {
		if n := len(queryItems(t, h, "/v1/query?pql=all+comments+on+"+base+page[title]+"+to+bless", full)); n != want {
			t.Errorf("%s: %d waiting in its thread, want %d", title, n, want)
		}
	}
	thread := map[string]any{}
	for _, c := range queryItems(t, h, "/v1/query?pql=all+comments+on+"+base+page["Dated"], full) {
		thread[fmt.Sprint(c["author_domain"])] = c["blessed"]
	}
	if want := map[string]any{"a.example": false, "b.example": false, "e.example": true}; !reflect.DeepEqual(thread, want) {
		t.Errorf("the dated post's thread = %v, want %v (both address forms, each marked)", thread, want)
	}
	// ⛔ A visitor still sees only the blessed one, under every form.
	for _, addr := range []string{base + page["Dated"], source, older} {
		got := queryItems(t, h, "/v1/query?pql=all+comments+on+"+addr, "")
		if len(got) != 1 || got[0]["author_domain"] != "e.example" {
			t.Errorf("a visitor asking by %s sees %v, want only the blessed comment", addr, got)
		}
	}

	decide := func(action, comment, post string) {
		t.Helper()
		fields := map[string]string{"comment_url": comment, "in_reply_to": post}
		if action == "bless" {
			fields["comment_version"] = "sha256:c" // a deny takes no version
		}
		raw, _ := json.Marshal(fields)
		req := httptest.NewRequest(http.MethodPost, "/v1/content/comment/actions/"+action, strings.NewReader(string(raw)))
		req.Header.Set("Authorization", "Bearer "+full)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("%s %s = %d %s", action, comment, w.Code, w.Body.String())
		}
	}
	// As the page sends them: the post by the address its item carries.
	decide("deny", "https://a.example/content/pub.polis.core/comment/20261113/a.md", base+page["Dated"])
	decide("bless", "https://b.example/comments/20261113/b.md", base+page["Dated"])
	decide("deny", "https://c.example/content/pub.polis.core/comment/20261113/c.md", base+page["Dated"])
	decide("bless", "https://d.example/content/pub.polis.core/comment/20261113/d.md", base+page["Placed"])
	want := []string{
		"deny https://a.example/content/pub.polis.core/comment/20261113/a.md " + source,
		"grant https://b.example/comments/20261113/b.md " + older,
		"deny https://c.example/content/pub.polis.core/comment/20261113/c.md " + reply,
		"grant https://d.example/content/pub.polis.core/comment/20261113/d.md " + placed,
	}
	if !reflect.DeepEqual(ds.decided, want) {
		t.Errorf("decisions reached the discovery service as\n%s\nwant\n%s", strings.Join(ds.decided, "\n"), strings.Join(want, "\n"))
	}
}

// A comment made before its post moved still belongs to the post.
func TestARequestOnAPostsEarlierAddressWaitsOnThePostWhereItIsNow(t *testing.T) {
	s, h := queryRoutes(t)
	publishAt(t, h, mint(t, s), "Moved", "/writing/now")
	ctx := context.Background()
	raw, err := s.Site().Store().Get(ctx, ownIndexKey)
	if err != nil {
		t.Fatal(err)
	}
	was := "content/pub.polis.core/post/20261113/was.md"
	moved := strings.Replace(string(raw), `"path":"content/pub.polis.core/post/writing/now.md"`, `"path":"content/pub.polis.core/post/writing/now.md","previous":["`+was+`"]`, 1)
	if moved == string(raw) {
		t.Fatalf("the index has no entry to move: %s", raw)
	}
	if err := s.Site().Store().Put(ctx, ownIndexKey, []byte(moved)); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"/" + was, "/posts/20261113/was.html", "/writing/now"} {
		if got := s.ownPostKey(addr); got != "content/pub.polis.core/post/writing/now.md" {
			t.Errorf("ownPostKey(%s) = %q, want the post's source now", addr, got)
		}
	}
}

func TestPostAddressesAreEveryFormACommentMayCarry(t *testing.T) {
	src, old := "https://a.example/content/pub.polis.core/post/20261113/café.md", "https://a.example/posts/20261113/café.md"
	placed := "https://a.example/content/pub.polis.core/post/writing/x.md"
	for in, want := range map[string][]string{
		src: {src, old},
		old: {src, old},
		"https://a.example/posts/20261113/caf%C3%A9.html": {src, old},
		"https://a.example/writing/x":                     {placed, "https://a.example/writing/x"},
		placed:                                            {placed},
		"https://a.example/content/pub.polis.core/comment/2026/c.md": {"https://a.example/content/pub.polis.core/comment/2026/c.md"},
		"https://a.example/posts/../../.polis/keys/id.md":            {"https://a.example/posts/../../.polis/keys/id.md"},
	} {
		if got := postAddresses(in); !reflect.DeepEqual(got, want) {
			t.Errorf("postAddresses(%s) = %v, want %v", in, got, want)
		}
	}
}

// An own post's total counts the comments under both address forms.
func TestAnOwnPostsCommentCountIsUnderBothItsAddresses(t *testing.T) {
	ds, _ := makeFakeDS(t, map[string]int{
		"https://test-site.polis.pub/content/pub.polis.core/post/20261113/a.md": 3,
		"https://test-site.polis.pub/posts/20261113/a.md":                       2,
	}, 0)
	defer ds.Close()
	s := newCountsTestServer(t, ds)
	for _, pass := range []string{"fetched", "cached"} {
		page := []feed.CachedFeedItem{{Type: "post", URL: "/posts/20261113/a.html", AuthorDomain: "test-site.polis.pub"}}
		s.populateCrossTenantCommentCounts(httptest.NewRequest("GET", "/v1/query", nil), page, "test-site.polis.pub")
		if page[0].CommentCount != 5 {
			t.Errorf("%s: comment count = %d, want 5", pass, page[0].CommentCount)
		}
	}
}
