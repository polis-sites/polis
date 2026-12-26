// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/apidesc"
)

// takesNoBody are the core operations that change something and take no body,
// each with why. ⛔ An operation that takes a body declares its Input: a write
// with no Input is refused any field, so one added here must truly read none.
var takesNoBody = map[string]string{
	"dm.retry": "it lists the undelivered messages and reads no field",
}

// ⭐ Every core operation that takes a body declares its Input, and every Input
// uses only keywords the one check evaluates, so the description never
// promises a check that is not made.
func TestEveryCoreOperationThatTakesABodyDeclaresItsInput(t *testing.T) {
	for _, op := range NewBuiltinCoreHandler().Operations() {
		if op.Method != http.MethodGet && op.Auth != apidesc.AuthSiteSigned && op.Input == nil {
			if _, ok := takesNoBody[op.ID()]; !ok {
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

// ⭐ The action layer refuses a request that does not match its operation's
// Input before the handler runs, for every caller (the CLI's in-process engine
// here): nothing is written and no after-write effect runs.
func TestDispatchRefusesARequestItsInputDoesNotAllowAndWritesNothing(t *testing.T) {
	engine, siteDir := newTestEngine(t)
	effects := 0
	engine.AfterWrite = func(context.Context, Written) { effects++ }
	cases := []struct {
		payload map[string]any
		problem string
		words   string
	}{
		{map[string]any{"page_path": "/writing/a"}, apidesc.ProblemMissing, "markdown is required."},
		{map[string]any{"markdown": "# Hi\n\nbody", "page_path": 5}, apidesc.ProblemType, "page_path must be a string."},
		{map[string]any{"markdown": "# Hi\n\nbody", "page_pth": "/writing/a"}, apidesc.ProblemUndeclared, `"page_pth" is not a field this operation takes.`},
	}
	for _, c := range cases {
		_, err := engine.Dispatch(context.Background(), ActionRequest{ContentType: "post", Action: "create", Payload: c.payload})
		var bad *apidesc.InputError
		if !errors.As(err, &bad) || bad.Problem != c.problem || bad.Message() != c.words {
			t.Errorf("%v: %v, want %s %q", c.payload, err, c.problem, c.words)
		}
	}
	if effects != 0 {
		t.Errorf("a refused request ran %d after-write effects", effects)
	}
	var posts []string
	_ = filepath.Walk(filepath.Join(siteDir, "content/pub.polis.core/post"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".md") {
			posts = append(posts, p)
		}
		return nil
	})
	if len(posts) != 0 {
		t.Errorf("a refused request wrote %v", posts)
	}
}

// ⭐ The fields the host fills from the path (an update's {id}) are not the
// body's and are not refused; a read is not checked.
func TestDispatchLetsThroughWhatTheHostFills(t *testing.T) {
	engine, _ := newTestEngine(t)
	_, err := engine.Dispatch(context.Background(), ActionRequest{ContentType: "comment", Action: "update",
		Payload: map[string]any{"id": "_", "markdown": "x"}})
	var bad *apidesc.InputError
	if !errors.As(err, &bad) || bad.Field != "path" {
		t.Errorf("an update with its path id and no path: %v, want path refused (and id let through)", err)
	}
	if _, err := engine.Dispatch(context.Background(), ActionRequest{ContentType: "license", Action: "get",
		Payload: map[string]any{"id": "current"}}); errors.As(err, &bad) {
		t.Errorf("a read was checked: %v", err)
	}
}
