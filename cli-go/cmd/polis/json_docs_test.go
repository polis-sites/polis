// SPDX-License-Identifier: AGPL-3.0-only

package main

// docs/cli/user/json-mode.md says the --json answers are a contract: a field is
// renamed or removed only under Breaking Changes. This test holds the page to
// what the binary prints.
//
//   - TestJSONModeExamplesAreWhatTheCLIPrints runs real commands against fixture
//     sites and compares every ```json block with the answer it documents, by
//     SHAPE and in both directions: a field shown and not printed fails, and so
//     does a field printed that the section never names (in the example or in
//     `code`). Values are examples, so only their JSON types are compared, except
//     `status`, `command` and an error's `code`.
//   - A block no step claims fails, and so does a command in the command list
//     with no section, unless noJSONAnswer names it.
//   - TestJSONModeScriptsRun runs the page's bash blocks, with a jq that reports
//     every null it prints: a script reading a field the answer lacks is how the
//     page last drifted, and jq calls that a success.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/notification"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

const jsonModePage = "../../../docs/cli/user/json-mode.md"

// noJSONAnswer is every command that prints no JSON answer, and why. Any other
// command needs a section.
var noJSONAnswer = map[string]string{
	"mcp":   "speaks MCP over stdout until its client leaves",
	"serve": "serves until it is stopped",
}

// comparedElsewhere is an example this test cannot run, and the test that
// compares it.
var comparedElsewhere = map[string]string{
	"`polis branch deploy <branch-output>`": "TestBranchDeployJSONIsTheDocumentedOne (pkg/cmd): it needs a hosting platform",
}

// describedElsewhere is a command described in another command's section.
func describedElsewhere(name string) bool {
	for _, p := range []string{"tag ", "comment ", "notifications ", "site set widget", "site set following-latest", "site set hosting"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the page

type docSection struct {
	title   string
	json    []string // ```json blocks, in order
	bash    []string // ```bash blocks, in order
	code    string   // every fenced block and `span`, where a field may be named
	claimed map[int]bool
}

func readJSONModePage(t *testing.T) (map[string]*docSection, []string) {
	t.Helper()
	raw, err := os.ReadFile(jsonModePage)
	if err != nil {
		t.Fatal(err)
	}
	heading := regexp.MustCompile(`^#{2,4} (.*)$`)
	fence := regexp.MustCompile("^( *)```([a-z]*)$")
	span := regexp.MustCompile("`([^`]+)`")
	sections := map[string]*docSection{}
	var order []string
	cur := &docSection{claimed: map[int]bool{}}
	var prose strings.Builder
	closeSection := func() {
		for _, m := range span.FindAllStringSubmatch(prose.String(), -1) {
			cur.code += "\n" + m[1]
		}
		prose.Reset()
	}
	lines := strings.Split(string(raw), "\n")
	for i := 0; i < len(lines); i++ {
		if m := heading.FindStringSubmatch(lines[i]); m != nil {
			closeSection()
			cur = &docSection{title: m[1], claimed: map[int]bool{}}
			if sections[cur.title] != nil {
				t.Fatalf("two sections are titled %q", cur.title)
			}
			sections[cur.title] = cur
			order = append(order, cur.title)
			continue
		}
		m := fence.FindStringSubmatch(lines[i])
		if m == nil {
			prose.WriteString(lines[i] + "\n")
			continue
		}
		var block []string
		for i++; strings.TrimSpace(lines[i]) != "```"; i++ {
			block = append(block, strings.TrimPrefix(lines[i], m[1]))
		}
		body := strings.Join(block, "\n")
		cur.code += "\n" + body
		switch m[2] {
		case "json":
			cur.json = append(cur.json, body)
		case "bash":
			cur.bash = append(cur.bash, body)
		default:
			t.Fatalf("%q: a fenced block of kind %q, which this test does not read", cur.title, m[2])
		}
	}
	closeSection()
	return sections, order
}

func (s *docSection) names(key string) bool {
	return regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(key) + `($|[^\w-])`).MatchString(s.code)
}

// ---------------------------------------------------------------- comparing

// shape compares a documented value with a printed one. maps names objects
// whose keys are data (a record id, a content type), not fields.
type shape struct {
	section *docSection
	maps    []string
	why     []string
}

func (c *shape) failf(format string, a ...any) { c.why = append(c.why, fmt.Sprintf(format, a...)) }

func jsonKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "bool"
	case float64:
		return "number"
	case []any:
		return "array"
	}
	return "object"
}

// merge is the union of several example objects' fields, so an array's
// elements may each show only some of them.
func merge(items []any) map[string]any {
	out := map[string]any{}
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			for k, v := range m {
				if have, seen := out[k]; !seen || have == nil {
					out[k] = v
				}
			}
		}
	}
	return out
}

func (c *shape) compare(path, key string, doc, got any) {
	if s, ok := doc.(string); ok && s == wild {
		return
	}
	if doc == nil || got == nil {
		return // null stands for "none" beside any type; the key's presence is what is compared
	}
	if a, b := jsonKind(doc), jsonKind(got); a != b {
		c.failf("%s: the page shows a %s, the CLI prints a %s", path, a, b)
		return
	}
	switch d := doc.(type) {
	case map[string]any:
		g := got.(map[string]any)
		if slices.Contains(c.maps, key) {
			return
		}
		for _, k := range sortedKeys(d) {
			if k == wild {
				continue
			}
			if _, ok := g[k]; !ok {
				c.failf("%s.%s: on the page, not printed", path, k)
				continue
			}
			c.compare(path+"."+k, k, d[k], g[k])
		}
		c.named(path, g, d)
	case []any:
		g := got.([]any)
		d = slices.DeleteFunc(slices.Clone(d), func(v any) bool { return v == wild })
		if len(d) == 0 {
			if len(g) > 0 {
				c.undocumented(path+"[]", g[0])
			}
			return
		}
		if len(g) == 0 {
			c.failf("%s: the fixture printed an empty list, so the page's entries were not checked", path)
			return
		}
		if _, ok := d[0].(map[string]any); ok {
			c.compare(path+"[]", key, merge(d), merge(g))
			return
		}
		c.compare(path+"[]", key, d[0], g[0])
	}
}

// named fails for each printed field neither the example nor the section names.
func (c *shape) named(path string, got, doc map[string]any) {
	for _, k := range sortedKeys(got) {
		if _, shown := doc[k]; shown || k == "request_id" {
			continue
		}
		if !c.section.names(k) {
			c.failf("%s.%s: printed, and this section never names it", path, k)
			continue
		}
		c.undocumented(path+"."+k, got[k])
	}
}

// undocumented walks a value with no example, whose fields must be named.
func (c *shape) undocumented(path string, got any) {
	switch g := got.(type) {
	case map[string]any:
		if !slices.Contains(c.maps, path[strings.LastIndex(path, ".")+1:]) {
			c.named(path, g, nil)
		}
	case []any:
		c.undocumented(path+"[]", any(merge(g)))
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func parseExample(s string) (map[string]any, error) {
	var out map[string]any
	if json.Unmarshal([]byte(s), &out) == nil {
		return out, nil
	}
	out = nil
	err := json.Unmarshal([]byte("{"+s+"}"), &out) // a fragment: "witness": {…}
	return out, err
}

// ---------------------------------------------------------------- the world

// docsDS is the recipes' fixture discovery service with the calls the rest of
// the page's commands make. Like it, it verifies nothing.
type docsDS struct {
	*fakeDS
	mu            sync.Mutex
	relationships []map[string]any
	events        []map[string]any
}

func (d *docsDS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	answer := func(v map[string]any) {
		// Signed as the real service signs its answers: an authenticated client
		// discards one that is not.
		raw, _ := json.Marshal(v)
		var data map[string]any
		_ = json.Unmarshal(raw, &data)
		sig, err := signing.SignContent([]byte(discovery.BuildCanonicalJSON(data)), d.priv)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		v["ds_signature"], v["ds_key_id"] = sig, "fixture-key"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/sites/check":
		answer(map[string]any{"is_registered": true, "domain": r.URL.Query().Get("domain"), "created_at": "2026-01-01T00:00:00Z"})
	case "POST /v1/sites/keys/rotate":
		answer(map[string]any{"success": true})
	case "GET /v1/relationships":
		out := []map[string]any{}
		for _, rec := range d.relationships {
			if want := r.URL.Query().Get("status"); want == "" || want == rec["status"] {
				out = append(out, rec)
			}
		}
		answer(map[string]any{"records": out, "count": len(out)})
	case "POST /v1/sites/unregister":
		answer(map[string]any{"success": true, "message": "Site unregistered"})
	case "POST /v1/sites/branched":
		answer(map[string]any{"success": true, "witness": map[string]any{"action": "branch"}})
	case "POST /v1/content/unpublish":
		answer(map[string]any{"success": true})
	case "POST /v1/relationships":
		answer(map[string]any{"success": true})
	case "GET /v1/stream":
		out := []map[string]any{}
		for _, e := range d.events {
			if want := r.URL.Query().Get("type"); want == "" || slices.Contains(strings.Split(want, ","), e["type"].(string)) {
				out = append(out, e)
			}
		}
		answer(map[string]any{"events": out, "cursor": "9", "has_more": false})
	case "POST /v1/stream":
		answer(map[string]any{"success": true, "event_id": 1, "id": 1})
	default:
		d.fakeDS.ServeHTTP(w, r)
	}
}

type docsWorld struct {
	t    *testing.T
	bin  string
	work string
	url  string
	ds   *docsDS
	// acceptDM is whether the fixture sites accept a delivered message.
	acceptDM atomic.Bool
}

func newDocsWorld(t *testing.T) *docsWorld {
	t.Helper()
	w := &docsWorld{t: t, bin: filepath.Join(buildPolis(t), "polis"), work: t.TempDir(), ds: &docsDS{fakeDS: newFakeDS(t)}}
	mux := http.NewServeMux()
	mux.Handle("/"+fakeDSDomain+"/", http.StripPrefix("/"+fakeDSDomain, w.ds))
	for _, d := range fixtureDomains {
		mux.Handle("/"+d+"/", http.StripPrefix("/"+d, staticHost(http.FileServer(http.Dir(filepath.Join(w.work, d))))))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.acceptDM.Load() && strings.HasSuffix(r.URL.Path, "/v1/content/dm/actions/deliver") {
			_, _ = rw.Write([]byte(`{"status":"success"}`))
			return
		}
		mux.ServeHTTP(rw, r)
	}))
	t.Cleanup(srv.Close)
	w.url = srv.URL
	return w
}

func (w *docsWorld) dir(domain string) string { return filepath.Join(w.work, domain) }

func (w *docsWorld) env(domain string) []string {
	var overrides []string
	for _, d := range append(append([]string{}, fixtureDomains...), fakeDSDomain) {
		overrides = append(overrides, d+"="+w.url+"/"+d)
	}
	return []string{
		"HOME=" + w.work, "PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8",
		"POLIS_BASE_URL=https://" + domain,
		"DISCOVERY_SERVICE_URL=" + w.url + "/" + fakeDSDomain,
		"POLIS_ORIGIN_OVERRIDES=" + strings.Join(overrides, ","),
	}
}

// run runs polis --json in domain's site and returns its answer.
func (w *docsWorld) run(domain string, wantExit int, args ...string) map[string]any {
	w.t.Helper()
	if err := os.MkdirAll(w.dir(domain), 0755); err != nil {
		w.t.Fatal(err)
	}
	r := runPolisIn(w.t, w.bin, w.dir(domain), w.env(domain), append([]string{"--json"}, args...)...)
	var out map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || r.code != wantExit {
		w.t.Fatalf("%s: polis %s: exit %d, want %d (%v)\n%s\n%s", domain, strings.Join(args, " "), r.code, wantExit, err, r.stdout, r.stderr)
	}
	return out
}

func (w *docsWorld) ok(domain string, args ...string) map[string]any {
	w.t.Helper()
	return w.run(domain, 0, args...)
}

func (w *docsWorld) write(domain, name, body string) string {
	w.t.Helper()
	p := filepath.Join(w.dir(domain), name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		w.t.Fatal(err)
	}
	return name
}

func field(v map[string]any, path ...string) any {
	var cur any = v
	for _, p := range path {
		m, _ := cur.(map[string]any)
		cur = m[p]
	}
	return cur
}

func str(v map[string]any, path ...string) string { s, _ := field(v, path...).(string); return s }

// replyPending gives bob a signed reply to alice's post, waiting for her
// blessing at the discovery service, and returns its draft and sign answers.
func (w *docsWorld) replyPending(postPath string) (draft, sign map[string]any) {
	w.t.Helper()
	target := "https://alice.example/" + postPath
	draft = w.ok("bob.example", "comment", "draft", target)
	id := str(draft, "data", "id")
	p := filepath.Join(w.dir("bob.example"), ".polis/bundles/pub.polis.core/comments/drafts", id+".md")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		w.t.Fatal(err)
	}
	_, _ = f.WriteString("\nI agree.\n")
	_ = f.Close()
	sign = w.ok("bob.example", "comment", "sign", id)
	source := "https://bob.example/content/pub.polis.core/comment/" + time.Now().UTC().Format("20060102") + "/" + id + ".md"
	w.ds.mu.Lock()
	w.ds.relationships = append(w.ds.relationships, map[string]any{
		"id": 42, "type": "pub.polis.comment.blessing", "source_url": source, "target_url": target,
		"actor": "bob.example", "status": "pending", "created_at": "2026-01-05T12:00:00Z",
		"metadata": map[string]any{"comment_version": str(sign, "data", "version"), "root_post": target, "author": "bob.example"},
	})
	w.ds.mu.Unlock()
	return draft, sign
}

// site makes a registered site at domain, returning init's answer.
func (w *docsWorld) site(domain string) map[string]any {
	w.t.Helper()
	out := w.ok(domain, "init")
	w.ok(domain, "register")
	return out
}

func (w *docsWorld) post(domain, name, title string) map[string]any {
	w.t.Helper()
	return w.ok(domain, "post", w.write(domain, name, "# "+title+"\n\nThis is a post.\n"))
}

// ---------------------------------------------------------------- the tests

func TestJSONModeExamplesAreWhatTheCLIPrints(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	sections, order := readJSONModePage(t)
	section := func(title string) *docSection {
		t.Helper()
		s := sections[title]
		if s == nil {
			t.Fatalf("the page has no section %q", title)
		}
		return s
	}
	// example compares the nth JSON block of a section with part of an answer.
	example := func(title string, n int, got any, maps ...string) {
		t.Helper()
		s := section(title)
		if n >= len(s.json) {
			t.Errorf("%q has no JSON example %d", title, n)
			return
		}
		s.claimed[n] = true
		doc, err := parseExample(s.json[n])
		if err != nil {
			t.Errorf("%q, example %d is not JSON: %v", title, n, err)
			return
		}
		c := &shape{section: s, maps: maps}
		c.compare("", "", doc, got)
		if g, ok := got.(map[string]any); ok {
			for _, k := range []string{"status", "command"} {
				if _, envelope := g["command"]; envelope && doc[k] != g[k] {
					c.failf(".%s: the page shows %v, the CLI prints %v", k, doc[k], g[k])
				}
			}
			if a, b := str(doc, "error", "code"), str(g, "error", "code"); a != b {
				c.failf(".error.code: the page shows %q, the CLI prints %q", a, b)
			}
		}
		for _, why := range c.why {
			t.Errorf("%q, example %d: %s", title, n, why)
		}
	}
	// fields checks an answer the section describes in words: every field named.
	fields := func(title string, got map[string]any, maps ...string) {
		t.Helper()
		c := &shape{section: section(title), maps: maps}
		c.undocumented(str(got, "command")+" data", got["data"])
		for _, why := range c.why {
			t.Errorf("%q: %s", title, why)
		}
	}

	w := newDocsWorld(t)
	const alice, bob, operator, judge = "alice.example", "bob.example", "operator.example", "judge.example"

	// A new site.
	example("`polis init`", 0, w.ok(alice, "init"))
	example("`polis about`", 0, w.ok(alice, "about"))
	example("Response Shapes", 1, w.run(alice, 1, "post", "hello.md"))
	example("`polis register`", 0, w.ok(alice, "register"))
	post := w.post(alice, "hello-world.md", "Hello World")
	example("`polis post <file>`", 0, post)
	postPath := str(post, "data", "path")
	example("`polis index`", 0, w.ok(alice, "index"))
	example("`polis render`", 0, field(w.ok(alice, "render", "--force"), "data"))
	undated := w.write(alice, "content/pub.polis.core/post/20260101/undated.md", "---\ntitle: Undated\n---\nNo published date.\n")
	example("`polis rebuild`", 0, w.ok(alice, "rebuild", "--posts"), "rebuilt", "preserved", "skipped")
	if err := os.Remove(filepath.Join(w.dir(alice), undated)); err != nil {
		t.Fatal(err)
	}
	example("`polis did`", 0, w.ok(alice, "did"), "document")

	// Terms.
	fields("`polis license`", w.ok(alice, "license"))
	example("`polis license`", 1, w.ok(alice, "license", "open"))
	w.ok(alice, "license", "reserved")
	example("`polis license`", 0, w.ok(alice, "license"))
	fields("`polis license`", w.ok(alice, "license", "none"))

	// Comments and blessings.
	w.site(bob)
	w.post(bob, "bobs.md", "Bob's post")
	draft, sign := w.replyPending(postPath)
	example("`polis comment`", 0, draft)
	example("`polis comment`", 1, sign)
	fields("`polis comment`", w.ok(bob, "comment", "list", "all"))
	fields("`polis comment`", w.ok(bob, "comment", "send", str(sign, "data", "id")))
	fields("`polis comment`", w.ok(bob, "comment", "sync"))
	for _, status := range []string{"drafts", "pending"} {
		if status == "drafts" {
			w.ok(bob, "comment", "draft", "https://alice.example/"+postPath)
		}
		fields("`polis comment`", w.ok(bob, "comment", "list", status))
	}
	fields("`polis blessing beseech <version>`", w.ok(bob, "blessing", "beseech", str(sign, "data", "version")))
	example("`polis blessing beseech <version>`", 0, w.run(bob, 1, "blessing", "beseech", "sha256:0000"))
	w.write(bob, notification.StateFileKey(strings.TrimPrefix(w.url, "http://")), `{"id":"n1","rule_id":"new-follower","actor":"alice.example","icon":"x","message":"alice followed you","link":"https://alice.example","payload":{"a":"b"},"event_ids":[101],"created_at":"2026-09-15T12:00:00Z"}`+"\n")
	example("`polis notifications`", 0, w.ok(bob, "notifications"), "payload")
	fields("`polis notifications`", w.ok(bob, "notifications", "clear"))
	version := str(sign, "data", "version")
	example("`polis blessing requests`", 0, w.ok(alice, "blessing", "requests"))
	example("`polis blessing deny <version>`", 0, field(w.ok(alice, "blessing", "deny", version), "data"))
	example("`polis blessing grant <version>`", 0, field(w.ok(alice, "blessing", "grant", version), "data"))
	example("`polis blessing sync`", 0, w.ok(alice, "blessing", "sync"))
	w.write(alice, ".polis/policies/private.policy", "bless pub.polis.comment from *\n")
	example("`polis follow <url>`", 0, w.ok(alice, "follow", "https://bob.example"))
	w.ds.mu.Lock()
	w.ds.events = []map[string]any{{"id": 7, "type": "pub.polis.post.published", "created_at": "2026-09-16T17:13:16Z", "actor": bob,
		"payload": map[string]any{"url": "https://bob.example/content/pub.polis.core/post/20260916/bobs-post.md", "title": "Bob's post",
			"metadata": map[string]any{"title": "Bob's post", "published_at": "2026-09-16T17:13:16Z"}}}}
	w.ds.mu.Unlock()
	example("`polis discover`", 0, w.ok(alice, "discover"))
	w.ds.mu.Lock()
	w.ds.events = nil
	w.ds.mu.Unlock()
	if items, ok := field(w.ok(alice, "discover"), "data", "items").([]any); !ok || len(items) != 0 {
		t.Errorf("polis discover with nothing new: items = %v, want []", items)
	}
	fields("`polis unfollow <url>`", w.ok(alice, "unfollow", "https://bob.example"))

	// Edits.
	w.write(alice, "new.md", "# Hello World\n\nEdited.\n")
	fields("`polis republish <file> [new-content.md]`", w.ok(alice, "republish", postPath, "new.md"))
	example("`polis extract <file> <hash>`", 0, w.ok(alice, "extract", postPath, str(post, "data", "version")))
	if code := str(w.run(alice, 1, "extract", postPath, "sha256:0000"), "error", "code"); code != "not_found" {
		t.Errorf("polis extract of an unknown version: code %q, want not_found", code)
	}
	second := w.post(alice, "second.md", "Second")
	example("`polis unpublish <path>`", 0, w.ok(alice, "unpublish", "-y", str(second, "data", "path")))
	if code := str(w.run(alice, 1, "unpublish", "-y", str(second, "data", "path")), "error", "code"); code != "not_found" {
		t.Errorf("polis unpublish of a post that is gone: code %q, want not_found", code)
	}
	example("`polis unpublish <path>`", 1, w.ok(alice, "unpublish", "-y", "--url", "https://alice.example/posts/old.md"))
	comments, _ := filepath.Glob(filepath.Join(w.dir(bob), "content/pub.polis.core/comment/*/*.md"))
	if len(comments) == 0 {
		t.Fatal("bob's signed comment is not in his content tree")
	}
	rel, _ := filepath.Rel(w.dir(bob), comments[0])
	w.write(bob, "new.md", "I agree, on reflection.\n")
	fields("`polis republish <file> [new-content.md]`", w.ok(bob, "republish", rel, "new.md"))

	// Tags.
	const tags = "Tags — `polis tag list | show | apply | remove | delete`"
	applied := w.ok(alice, "tag", "apply", "Fav&orite", "https://bob.example/posts/1.html")
	fields(tags, applied)
	s := section("Response Shapes")
	s.claimed[0] = true // the envelope alone: its data is every other example
	if c := (&shape{section: s, maps: []string{"data"}}); true {
		doc, err := parseExample(s.json[0])
		if err != nil {
			t.Fatal(err)
		}
		c.compare("", "", doc, applied)
		for _, why := range c.why {
			t.Errorf("the success envelope: %s", why)
		}
	}
	example(tags, 0, w.ok(alice, "tag", "list"))
	fields(tags, w.ok(alice, "tag", "show", "favorite"))
	fields(tags, w.ok(alice, "tag", "remove", "favorite", "https://bob.example/posts/1.html"))
	w.ok(alice, "tag", "apply", "favorite", "https://bob.example/posts/1.html")
	fields(tags, w.ok(alice, "tag", "delete", "favorite"))

	// Attestations.
	issued := w.ok(alice, "attest", "issue", "--predicate", "pub.polis.attestation.correction",
		"--subject", "https://bob.example/posts/1.html", "--payload", "note=the figure cited was revised")
	id := str(issued, "data", "id")
	example("`polis attest issue`", 0, issued)
	example("`polis attest list`", 0, w.ok(alice, "attest", "list"))
	example("`polis attest show <id>`", 0, w.ok(alice, "attest", "show", id), "payload")
	example("`polis attest verify`", 0, w.ok(alice, "attest", "verify"), "records", "counts")
	example("`polis attest register <id>`", 0, w.ok(alice, "attest", "register", id))

	// Reading another site.
	postURL := "https://alice.example/" + postPath
	example("`polis validate`", 1, field(w.ok(bob, "validate", postURL), "data"))
	w.ok("old.example", "init") // publishes no witnesses, so the witness check does not apply
	unwitnessed := w.ok("old.example", "attest", "issue", "--predicate", "pub.polis.attestation.correction", "--subject", "https://bob.example/posts/1.html")
	example("`polis validate`", 2, field(w.ok(bob, "validate", str(unwitnessed, "data", "url")), "data"))
	preview := w.ok(bob, "preview", postURL)
	example("`polis preview <url>`", 0, preview)
	example("`polis preview <url>`", 2, map[string]any{"witness": field(preview, "data", "witness")})
	example("`polis clone <url> [target-dir]`", 0, w.ok(bob, "clone", "https://alice.example", "./alice"))
	example("`polis validate`", 0, field(w.ok(bob, "validate", "./alice"), "data"))

	example("`polis attest withdraw <id>`", 0, w.ok(alice, "attest", "withdraw", id))

	// A rotation, after which the post verifies against a retired key.
	example("`polis rotate-key`", 0, w.ok(alice, "rotate-key"))
	example("`polis preview <url>`", 1, map[string]any{"signature": field(w.ok(bob, "preview", postURL), "data", "signature")})
	fields("`polis attest show <id>`", w.ok(alice, "attest", "show", id), "payload")
	fields("`polis attest verify`", w.ok(alice, "attest", "verify"), "records", "counts", "retired")

	// An operator and its actor.
	w.site(judge)
	w.site(operator)
	example("`polis actor register`", 1, w.ok(operator, "actor", "register", judge, "--authority", "operator"))
	opSite := storage.At(w.dir(operator))
	if err := site.SetActorRegistryPointer(opSite, "/content/pub.polis.core/actor/registry.json"); err != nil {
		t.Fatal(err)
	}
	example("`polis actor register`", 0, w.ok(operator, "actor", "register", judge, "--authority", "operator",
		"--expects", "pub.polis.attestation.integrity", "--countersign-with", w.dir(judge)))
	example("`polis actor announce <domain>`", 0, w.ok(operator, "actor", "announce", judge))
	example("`polis actor list`", 0, w.ok(operator, "actor", "list"))
	example("`polis actor verify`", 0, w.ok(operator, "actor", "verify"))
	action := w.ok(judge, "attest", "issue", "--predicate", "pub.polis.attestation.integrity", "--subject", "https://alice.example", "--subject-type", "identity",
		"--payload", "result=verified", "--payload", "vantage=operator", "--payload", "observed=2026-09-14T12:00:00Z")
	example("`polis actor verify <action>`", 0, w.ok(bob, "actor", "verify", str(action, "data", "url")))

	key, err := os.ReadFile(filepath.Join(w.dir(operator), ".polis/keys/id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := attestation.Issue(opSite, &attestation.Record{
		Issuer: "https://" + operator, Predicate: attestation.PredicateCustody,
		Subject:  attestation.Subject{Type: attestation.SubjectIdentity, ID: "https://" + alice},
		Payload:  map[string]string{attestation.CustodyKeyAttribution: attestation.CustodyAttributionAsTenant, attestation.CustodyKeyHolds: "identity-key"},
		Asserted: time.Now().UTC().Format(time.RFC3339),
	}, key); err != nil {
		t.Fatal(err)
	}
	event := func(id int, by, authority string, payload map[string]any) map[string]any {
		return map[string]any{"id": id, "type": "pub.polis.comment.blessing.granted", "created_at": "2026-09-14T12:00:00Z",
			"actor": alice, "signed_by": by, "principal": alice, "authority": authority, "payload": payload}
	}
	w.ds.mu.Lock()
	w.ds.events = []map[string]any{
		event(1, alice, "self", map[string]any{"agent": "rosie", "grant": "https://alice.example/content/pub.polis.core/attestation/g.json", "grant_state": "active"}),
		event(2, bob, "none", map[string]any{}),
	}
	w.ds.mu.Unlock()
	example("`polis actor verify --custody <domain>`", 0,
		w.ok(bob, "actor", "verify", "--custody", alice, "--operator", operator), "payload", "authority")
	example("`polis actor withdraw <domain>`", 0, w.ok(operator, "actor", "withdraw", judge))

	example("`polis actor declare-operator <domain>`", 0, w.ok(judge, "actor", "declare-operator", operator))

	// Direct messages. Nobody answers at bob's address, so the first is kept
	// unsent; then his site accepts them.
	bobURL := w.url + "/" + bob
	unsent := w.ok(alice, "dm", "send", bobURL, "Hello Bob")
	fields("`polis dm send <url> <message>`", unsent)
	if str(unsent, "data", "status") != "unsent" {
		t.Errorf("a message nobody accepted: status %q, want unsent", str(unsent, "data", "status"))
	}
	example("`polis dm retry [conversation_id]`", 0, w.ok(alice, "dm", "retry"))
	w.acceptDM.Store(true)
	example("`polis dm send <url> <message>`", 0, w.ok(alice, "dm", "send", bobURL, "Hello again"))
	conversations := w.ok(alice, "dm", "list")
	example("`polis dm list`", 0, conversations)
	conv := str(merge(field(conversations, "data", "conversations").([]any)), "id")
	example("`polis dm read <conversation_id>`", 0, w.ok(alice, "dm", "read", conv))
	example("`polis dm decrypt`", 0, w.ok(alice, "dm", "decrypt"))
	keys := w.ok(alice, "dm", "key", bobURL)
	example("`polis dm key <url>`", 0, keys)
	example("`polis dm accept-key <url> <fingerprint>`", 0, w.ok(alice, "dm", "accept-key", bobURL, str(keys, "data", "fingerprint")))
	example("`polis dm config`", 0, w.ok(alice, "dm", "config"))
	example("`polis dm publish-key`", 0, w.ok(alice, "dm", "publish-key"))

	// A display website.
	const website = "lookalike.example"
	fields("`polis projection check <domain>`", w.ok(alice, "projection", "check", website))
	if code := str(w.run(alice, 1, "projection", "add", website), "error", "code"); code != "not_ready" {
		t.Errorf("polis projection add before the website names the site: code %q, want not_ready", code)
	}
	if l, ok := field(w.ok(alice, "projection", "list"), "data", "projections").([]any); !ok || len(l) != 0 {
		t.Errorf("polis projection list with none: %v, want []", l)
	}
	w.write(website, ".well-known/polis-projection", `{"v": "pub.polis.projection.v1", "sources": ["https://alice.example"]}`)
	example("`polis projection check <domain>`", 0, w.ok(alice, "projection", "check", website))
	page := filepath.Join(w.dir(alice), "index.html")
	if err := os.Remove(page); err != nil {
		t.Fatal(err)
	}
	example("`polis projection add <domain>`", 0, w.ok(alice, "projection", "add", website))
	if _, err := os.Stat(page); err != nil {
		t.Errorf("polis --json projection add did not render the site again, as it does without --json: %v", err)
	}
	example("`polis projection list`", 0, w.ok(alice, "projection", "list"))
	example("`polis projection remove <domain>`", 0, w.ok(alice, "projection", "remove", website))

	// A branch, announced, and its owner's first sign-in.
	const branched = "new.example"
	example("`polis branch <export> --to <url>`", 0, w.ok(alice, "branch", ".", "--to", "https://"+branched, "--out", w.dir(branched)))
	w.ok(branched, "register")
	example("`polis branch announce`", 0, w.ok(branched, "branch", "announce"))
	w.write(branched, "challenge.txt", "pub.polis.recovery.challenge.v1\n"+branched+"\n"+strings.Repeat("a", 43)+"\n")
	example("`polis recover sign --domain <host>`", 0, w.ok(branched, "recover", "sign", "--domain", branched, "--challenge", "challenge.txt"))

	// Settings.
	example("`polis site set author-name <name>`", 0, w.ok(alice, "site", "set", "author-name", "Alice Example"))
	example("`polis site set language <tag>`", 0, w.ok(alice, "site", "set", "language", "pt-BR"))
	example("`polis site set avatar`", 0, w.ok(alice, "site", "set", "avatar", "--bg", "#8766aa", "--fg", "#ffffff", "--pattern", "rings"))
	example("`polis site set theme <name>`", 0, w.ok(alice, "site", "set", "theme", "vice"))
	const thirdParty = "`polis site set fonts | widget | following-latest | hosting <value>`"
	example(thirdParty, 0, w.ok(alice, "site", "set", "fonts", "system"))
	fields(thirdParty, w.ok(alice, "site", "set", "widget", "off"))
	fields(thirdParty, w.ok(alice, "site", "set", "following-latest", "off"))
	fields(thirdParty, w.ok(alice, "site", "set", "hosting", "static"))
	const following = "content/pub.polis.core/follow/following.json"
	raw, err := os.ReadFile(filepath.Join(w.dir(alice), following))
	if err != nil {
		t.Fatal(err)
	}
	w.write(alice, following, strings.Replace(string(raw), "{", `{"from_a_newer_polis": true,`, 1))
	example("`polis site rewrite-unsigned <path>`", 0, w.ok(alice, "site", "rewrite-unsigned", following))
	example("`polis version`", 0, w.ok(alice, "version"))

	example("`polis unregister --force`", 0, w.ok(judge, "unregister", "--force"))

	for _, title := range order {
		s := sections[title]
		for n := range s.json {
			if _, elsewhere := comparedElsewhere[title]; !s.claimed[n] && !elsewhere {
				t.Errorf("%q, example %d: nothing compares it with a real answer; add a step to this test", title, n)
			}
		}
	}

	// Every command has a section, or is named in noJSONAnswer.
	var titles strings.Builder
	for _, title := range order {
		titles.WriteString(title + "\n")
	}
	for _, name := range commandListNames(t) {
		documented := regexp.MustCompile("`polis "+regexp.QuoteMeta(name)+"[` ]").MatchString(titles.String()) ||
			strings.Contains(titles.String(), "`polis "+name+" |") ||
			describedElsewhere(name)
		_, listed := noJSONAnswer[name]
		if !documented && !listed {
			t.Errorf("`polis %s` has no section on the page: describe its data there", name)
		}
		if documented && listed {
			t.Errorf("noJSONAnswer names `polis %s`, which the page describes", name)
		}
	}
}

// ⛔ Nothing under pkg/ but pkg/cmd writes to stdout. Under --json stdout is one
// JSON document, and a shared package cannot know the flag: for nine months a
// "Registered with discovery service" line from pkg/publish came before the
// JSON of every `polis --json post` on a registered site. A note for a person
// goes to stderr.
func TestNoSharedPackageWritesToStdout(t *testing.T) {
	toStdout := regexp.MustCompile(`\bfmt\.Print(f|ln)?\(|\bos\.Stdout\b`)
	root := filepath.Join("..", "..", "pkg")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p == filepath.Join(root, "cmd") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(src), "\n") {
			if code, _, _ := strings.Cut(line, "//"); toStdout.MatchString(code) {
				t.Errorf("%s:%d writes to stdout; a note for a person goes to os.Stderr", p, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

const nullCatchingJQ = `#!/usr/bin/env bash
out=$("$REAL_JQ" "$@"); rc=$?
if [ -n "$out" ]; then printf '%s\n' "$out"; fi
if grep -qE '(^|[[:space:]:])null,?$' <<<"$out"; then echo "jq $*" >> "$NULL_LOG"; fi
exit $rc
`

// scriptsNotRun is every section whose bash blocks are not run, and why.
var scriptsNotRun = map[string]string{
	"Feature Description": "two spellings of one command; the second would post a file the first moved",
}

func TestJSONModeScriptsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	realJQ, err := exec.LookPath("jq")
	if err != nil {
		t.Fatal("the page's scripts use jq, and it is not installed")
	}
	sections, order := readJSONModePage(t)
	for _, title := range order {
		s := sections[title]
		if len(s.bash) == 0 {
			continue
		}
		if _, skip := scriptsNotRun[title]; skip {
			continue
		}
		t.Run(title, func(t *testing.T) {
			w := newDocsWorld(t)
			w.t = t
			w.site("alice.example")
			w.site("bob.example")
			post := w.post("alice.example", "hello.md", "Hello")
			w.replyPending(str(post, "data", "path"))
			for _, f := range []string{"article.md", "test.md", "drafts/one.md", "drafts/two.md"} {
				w.write("alice.example", f, "# "+strings.TrimSuffix(filepath.Base(f), ".md")+"\n\nText.\n")
			}
			dir := w.dir("alice.example")
			script := strings.Join(s.bash, "\n")
			if strings.Contains(script, " init") { // it makes the site itself
				dir = w.dir("new.example")
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			tools := t.TempDir()
			nulls := filepath.Join(tools, "nulls")
			for name, body := range map[string]string{"jq": nullCatchingJQ, "editor": "#!/bin/sh\necho 'A reply.' >> \"$1\"\n"} {
				if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", "-eo", "pipefail", "-c", script)
			cmd.Dir = dir
			cmd.Env = append(w.env(filepath.Base(dir)), "PATH="+tools+":"+filepath.Dir(w.bin)+":"+os.Getenv("PATH"),
				"REAL_JQ="+realJQ, "NULL_LOG="+nulls, "EDITOR="+filepath.Join(tools, "editor"), "GITHUB_OUTPUT="+filepath.Join(tools, "output"))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("the script failed: %v\n--- script\n%s\n--- output\n%s", err, script, out)
			}
			if log, err := os.ReadFile(nulls); err == nil {
				t.Errorf("the script reads a field the answer does not have:\n%s", log)
			}
		})
	}
}
