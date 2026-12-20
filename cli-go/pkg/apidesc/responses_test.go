// SPDX-License-Identifier: AGPL-3.0-only

package apidesc

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/mode"
)

// The error envelope is declared once, in components, and every operation's
// error answers point at it; every operation states 429 (each /v1 request is
// under a rate limit), and one that names a thing in its path states 404.
func TestErrorAnswersAreSharedComponentsWith404And429(t *testing.T) {
	doc := describeFor(t, mode.Local)
	comps := doc["components"].(map[string]any)
	schemas, _ := comps["schemas"].(map[string]any)
	if _, ok := schemas["Error"]; !ok {
		t.Fatal("components.schemas has no Error")
	}
	responses, _ := comps["responses"].(map[string]any)
	for _, name := range []string{"BadRequest", "Unauthorized", "Forbidden", "NotFound", "Conflict", "RateLimited", "Error"} {
		r, ok := responses[name].(map[string]any)
		if !ok {
			t.Errorf("components.responses has no %s", name)
			continue
		}
		b, _ := json.Marshal(r)
		if !strings.Contains(string(b), `"$ref":"#/components/schemas/Error"`) {
			t.Errorf("components.responses.%s is not the Error schema: %s", name, b)
		}
	}
	paths := doc["paths"].(map[string]any)
	for path, item := range paths {
		for method, raw := range item.(map[string]any) {
			resp := raw.(map[string]any)["responses"].(map[string]any)
			if _, ok := resp["429"]; !ok {
				t.Errorf("%s %s states no 429", method, path)
			}
			_, has404 := resp["404"]
			if strings.Contains(path, "{") != has404 {
				t.Errorf("%s %s: 404 stated = %v, want it exactly when the path names a thing", method, path, has404)
			}
			for code, r := range resp {
				if code[0] == '2' {
					continue
				}
				if _, ok := r.(map[string]any)["$ref"]; !ok {
					t.Errorf("%s %s: the %s answer is inline, not a shared component", method, path, code)
				}
			}
		}
	}
}

// A query parameter declared with a schema is typed: limit is an integer.
func TestAQueryParameterCarriesItsDeclaredType(t *testing.T) {
	ops := []Operation{{Type: "pub.polis.post", Action: "list", Method: "GET", Path: "/v1/content/post", Summary: "s", Description: "d",
		Auth: AuthPublic, QueryParams: map[string]string{"limit": "how many", "cursor": "where"},
		QueryTypes: map[string]map[string]any{"limit": Integer(1, 100)}}}
	doc := Describe(ops, nil, capability.For(mode.Local), Options{})
	params := doc["paths"].(map[string]any)["/v1/content/post"].(map[string]any)["get"].(map[string]any)["parameters"].([]map[string]any)
	got := map[string]string{}
	for _, p := range params {
		got[p["name"].(string)] = p["schema"].(map[string]any)["type"].(string)
	}
	if got["limit"] != "integer" || got["cursor"] != "string" {
		t.Errorf("parameter types = %v, want limit integer and cursor string", got)
	}
}

// 409 is stated only by an operation that declares when it answers it, as the
// shared Conflict answer with the operation's own description; the default
// answer no longer claims conflicts.
func TestOnlyAnOperationThatDeclaresAConflictStates409(t *testing.T) {
	ops := []Operation{
		{Type: "pub.polis.site", Action: "ping", Method: "POST", Path: "/v1/site/ping", Summary: "s", Description: "d",
			Auth: AuthOwner, Scope: ScopeFull, Conflict: "The thing is waiting for the owner."},
		{Type: "pub.polis.site", Action: "get", Method: "GET", Path: "/v1/site", Summary: "s", Description: "d", Auth: AuthPublic},
	}
	doc := Describe(ops, nil, capability.For(mode.Local), Options{})
	paths := doc["paths"].(map[string]any)
	ping := paths["/v1/site/ping"].(map[string]any)["post"].(map[string]any)["responses"].(map[string]any)
	c, ok := ping["409"].(map[string]any)
	if !ok {
		t.Fatal("an operation that declares a conflict states no 409")
	}
	if c["$ref"] != "#/components/responses/Conflict" || c["description"] != "The thing is waiting for the owner." {
		t.Errorf("409 = %v, want the Conflict component with the operation's own description", c)
	}
	get := paths["/v1/site"].(map[string]any)["get"].(map[string]any)["responses"].(map[string]any)
	if _, ok := get["409"]; ok {
		t.Error("an operation that declares no conflict states 409")
	}
	errDesc := doc["components"].(map[string]any)["responses"].(map[string]any)["Error"].(map[string]any)["description"].(string)
	if strings.Contains(errDesc, "409") || strings.Contains(errDesc, "conflict") {
		t.Errorf("the default answer still claims conflicts: %q", errDesc)
	}
}
