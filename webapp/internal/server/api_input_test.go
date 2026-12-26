// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/apidesc"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/webapp/internal/api"
)

// ⭐ EVERY /v1 BODY IS CHECKED AGAINST ITS OPERATION'S DECLARED INPUT, before
// the handler runs: a content operation at the action layer's dispatch, a host
// route in the API's wrapper, by the one check (apidesc.CheckInput). A missing
// field, a wrong type or a field the operation does not take is answered 400
// invalid_request naming the field, and nothing is written.

// hostTakesNoBody are the host operations that change something and take no
// body, each with why. ⛔ One with no Input is refused any field, so one added
// here must truly read none.
var hostTakesNoBody = map[string]string{
	"site.rebuild":      "it renders the whole site; the route sends its own fixed body",
	"site.register":     "it registers the site as it is; the handler reads no field",
	"site.unregister":   "it unregisters the site; the handler reads no field",
	"site.rotate_key":   "it makes the new key itself; the handler reads no field",
	"site.reset_policy": "it restores both rule files to the defaults; the handler reads no field",
	"dm.retry":          "it lists the undelivered messages; the handler reads no field",
}

// everyOperation is every operation this server's /v1 serves: the host's
// routes, the host actions on content paths, and the engine's.
func everyOperation(s *Server) []apidesc.Operation {
	var all []apidesc.Operation
	for _, hr := range s.hostRoutes() {
		all = append(all, hr.Op)
	}
	all = append(all, api.BlessingOperations()...)
	all = append(all, api.FollowOperations()...)
	all = append(all, api.SeenOperations()...)
	return append(all, ops.NewBuiltinCoreHandler().Operations()...)
}

// ⭐ An operation that takes a body declares its Input, and every Input uses
// only keywords the check evaluates, so the description never promises a
// check that is not made.
func TestEveryAPIOperationThatTakesABodyDeclaresItsInput(t *testing.T) {
	s := newConfiguredServer(t)
	for _, op := range everyOperation(s) {
		if op.Method != http.MethodGet && op.Auth != apidesc.AuthSiteSigned && op.Input == nil {
			if _, ok := hostTakesNoBody[op.ID()]; !ok {
				t.Errorf("%s (%s %s) takes a body but declares no Input", op.ID(), op.Method, op.Path)
			}
		}
		if op.Input != nil {
			if bad := apidesc.UncheckedKeywords(op.Input); len(bad) > 0 {
				t.Errorf("%s's Input uses keywords the check does not evaluate: %v", op.ID(), bad)
			}
		}
	}
}

// refusals are the three ways a body can fail its declaration, for one
// operation: each body and the message its refusal must carry.
type refusal struct{ name, body, message string }

func checkRefusals(t *testing.T, s *Server, h http.Handler, method, path, token, op string, cases []refusal) {
	t.Helper()
	for _, c := range cases {
		var code int
		var out map[string]any
		events := captureEvents(t, func() { code, out = apiCall(t, h, method, path, token, c.body) })
		e, _ := out["error"].(map[string]any)
		if code != http.StatusBadRequest || out["status"] != "error" || e["code"] != "invalid_request" || e["message"] != c.message {
			t.Errorf("%s %s (%s): %d %v, want 400 invalid_request %q", method, path, c.name, code, out, c.message)
		}
		errs := eventsNamed(events, api.APIErrorEvent)
		if len(errs) != 1 || errs[0]["code"] != "invalid_request" || errs[0]["op"] != op {
			t.Errorf("%s (%s): api error rows %v, want one invalid_request for %s", path, c.name, errs, op)
		}
		// ⭐ What a refused request leaves: its error row, the audit of the
		// request (pub.polis.api.write, before the body is read) and, for an
		// agent, its act record marked 400. Never the write's own event.
		for _, ev := range events {
			attempt := ev["action"] == "pub.polis.api.agent_act" && ev["status"] == float64(http.StatusBadRequest)
			if ev["op"] == op && ev["action"] != api.APIErrorEvent && ev["action"] != "pub.polis.api.write" && !attempt {
				t.Errorf("%s (%s): a refused request logged %v", path, c.name, ev)
			}
		}
	}
}

// ⭐ A content operation (post.create), with the owner's own token and with an
// agent's scoped one: each refusal names the field, and no post is written.
func TestAContentOperationRefusesABodyItsInputDoesNotAllow(t *testing.T) {
	s, h := observedServer(t)
	cases := []refusal{
		{"missing", `{"page_path":"/writing/hello"}`, "markdown is required."},
		{"wrong type", `{"markdown":"# Hi\n\nbody","page_path":5}`, "page_path must be a string."},
		{"undeclared", `{"markdown":"# Hi\n\nbody","page_pth":"/writing/hello"}`, `"page_pth" is not a field this operation takes.`},
	}
	for who, token := range map[string]string{"owner": mint(t, s), "agent": mint(t, s, "publish")} {
		t.Run(who, func(t *testing.T) {
			checkRefusals(t, s, h, "POST", "/v1/content/post", token, "pub.polis.post.create", cases)
		})
	}
	var posts []string
	_ = filepath.Walk(filepath.Join(s.DataDir, "content", "pub.polis.core", "post"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".md") {
			posts = append(posts, p)
		}
		return nil
	})
	if len(posts) != 0 {
		t.Errorf("a refused request wrote %v", posts)
	}
	// A body that matches still publishes, as before.
	if code, out := apiCall(t, h, "POST", "/v1/content/post", mint(t, s, "publish"), `{"markdown":"# Hi\n\nbody"}`); code != http.StatusCreated {
		t.Errorf("a matching body = %d %v", code, out)
	}
}

// ⭐ A host route (site.set_about), with the owner's own token and with an
// agent's scoped one: each refusal names the field, and the bio is unchanged.
func TestAHostRouteRefusesABodyItsInputDoesNotAllow(t *testing.T) {
	s, h := observedServer(t)
	about := filepath.Join(s.DataDir, "site", "snippets", "about.md")
	if err := os.MkdirAll(filepath.Dir(about), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(about, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []refusal{
		{"missing", `{}`, "content is required."},
		{"wrong type", `{"content":5}`, "content must be a string."},
		{"undeclared", `{"content":"after","conten":"after"}`, `"conten" is not a field this operation takes.`},
	}
	for who, token := range map[string]string{"owner": mint(t, s), "agent": mint(t, s, "profile")} {
		t.Run(who, func(t *testing.T) {
			checkRefusals(t, s, h, "POST", "/v1/site/about", token, "pub.polis.site.set_about", cases)
		})
	}
	if got, _ := os.ReadFile(about); string(got) != "before" {
		t.Errorf("a refused request changed the bio to %q", got)
	}
	// A body that matches still changes it, as before.
	if code, out := apiCall(t, h, "POST", "/v1/site/about", mint(t, s, "profile"), `{"content":"after"}`); code != http.StatusOK {
		t.Errorf("a matching body = %d %v", code, out)
	}
	if got, _ := os.ReadFile(about); string(got) != "after" {
		t.Errorf("the bio is %q after a matching request", got)
	}
}

// ⭐ The host actions on content paths (the blessing decisions, follow) and
// the seen marks are checked the same way, and an operation that takes no
// body refuses a field.
func TestEveryKindOfHostOperationIsChecked(t *testing.T) {
	s, h := queryRoutes(t)
	owner := mint(t, s)
	for _, c := range []struct{ path, body, message string }{
		{"/v1/content/comment/actions/unbless", `{"comment_url":"https://a.example/c.md","in_reply_to":"https://b.example/p.md"}`, `"in_reply_to" is not a field this operation takes.`},
		{"/v1/content/follow", `{"url":5}`, "url must be a string."},
		{"/v1/seen", `{"section":"gather"}`, "up_to is required."},
		{"/v1/site/policy/reset", `{"which":"public"}`, `"which" is not a field this operation takes.`},
		{"/v1/site/policy", `{"which":"secret","rules":[]}`, "which must be one of: public, private."},
		{"/v1/content/dm/actions/retry", `{"all":true}`, `"all" is not a field this operation takes.`},
	} {
		code, out := apiCall(t, h, "POST", c.path, owner, c.body)
		e, _ := out["error"].(map[string]any)
		if code != http.StatusBadRequest || e["code"] != "invalid_request" || e["message"] != c.message {
			t.Errorf("%s %s = %d %v, want 400 %q", c.path, c.body, code, out, c.message)
		}
	}
}
