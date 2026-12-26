// SPDX-License-Identifier: AGPL-3.0-only

package apidesc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// decoded is a body as the API reads it: JSON into map[string]any.
func decoded(t *testing.T, body string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

var checkSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"markdown": String("text"),
		"on":       map[string]any{"type": "boolean"},
		"count":    map[string]any{"type": "integer"},
		"which":    map[string]any{"type": "string", "enum": []string{"public", "private"}},
		"rules":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"avatar":   map[string]any{"type": []string{"object", "null"}},
		"tokens":   map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		"nested": Object(map[string]any{
			"inner": String("inner"),
		}, "inner"),
	},
	"required":             []string{"markdown"},
	"additionalProperties": false,
}

// ⭐ Each refusal names the field and what is wrong, and for a wrong type the
// type expected.
func TestCheckInputNamesTheFieldAndTheProblem(t *testing.T) {
	cases := []struct {
		body, field, problem, words string
	}{
		{`{}`, "markdown", ProblemMissing, "markdown is required."},
		{`{"markdown":5}`, "markdown", ProblemType, "markdown must be a string."},
		{`{"markdown":"x","page_pth":"/a/b"}`, "page_pth", ProblemUndeclared, `"page_pth" is not a field this operation takes.`},
		{`{"markdown":"x","on":"yes"}`, "on", ProblemType, "on must be a boolean."},
		{`{"markdown":"x","count":1.5}`, "count", ProblemType, "count must be an integer."},
		{`{"markdown":"x","which":"secret"}`, "which", ProblemEnum, "which must be one of: public, private."},
		{`{"markdown":"x","rules":["a",2]}`, "rules[1]", ProblemType, "rules[1] must be a string."},
		{`{"markdown":"x","rules":"a"}`, "rules", ProblemType, "rules must be an array."},
		{`{"markdown":"x","avatar":"red"}`, "avatar", ProblemType, "avatar must be an object or null."},
		{`{"markdown":"x","tokens":{"site":3}}`, "tokens.site", ProblemType, "tokens.site must be a string."},
		{`{"markdown":"x","nested":{}}`, "nested.inner", ProblemMissing, "nested.inner is required."},
		{`{"markdown":"x","nested":{"inner":"a","other":1}}`, "nested.other", ProblemUndeclared, `"nested.other" is not a field this operation takes.`},
	}
	for _, c := range cases {
		err := CheckInput(checkSchema, decoded(t, c.body))
		var bad *InputError
		if !errors.As(err, &bad) {
			t.Errorf("%s: %v, want an InputError", c.body, err)
			continue
		}
		if bad.Field != c.field || bad.Problem != c.problem || bad.Message() != c.words {
			t.Errorf("%s: %+v %q, want %s %s %q", c.body, bad, bad.Message(), c.field, c.problem, c.words)
		}
		if !strings.HasPrefix(err.Error(), "invalid request: ") {
			t.Errorf("%s: %q does not say it is an invalid request", c.body, err)
		}
	}
}

func TestCheckInputPassesWhatTheDeclarationAllows(t *testing.T) {
	for _, body := range []string{
		`{"markdown":"x"}`,
		`{"markdown":"x","on":true,"count":3,"which":"public","rules":[],"avatar":null,"tokens":{"site":"#fff"},"nested":{"inner":"a"}}`,
		`{"markdown":"x","avatar":{"style":"any","fields":1}}`,
	} {
		if err := CheckInput(checkSchema, decoded(t, body)); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	// A Go caller (the CLI's engine) passes Go values.
	if err := CheckInput(checkSchema, map[string]any{"markdown": "x", "count": 2, "rules": []string{"a"}}); err != nil {
		t.Errorf("Go values: %v", err)
	}
}

// ⭐ A nil Input is an operation that takes no body: any field is refused,
// except those the host fills from the path or the query string.
func TestCheckInputWithNoInputRefusesEveryField(t *testing.T) {
	if err := CheckInput(nil, nil); err != nil {
		t.Errorf("no fields: %v", err)
	}
	if err := CheckInput(nil, map[string]any{"id": "x"}, "id"); err != nil {
		t.Errorf("a filled field: %v", err)
	}
	var bad *InputError
	if err := CheckInput(nil, map[string]any{"x": 1}); !errors.As(err, &bad) || bad.Problem != ProblemUndeclared {
		t.Errorf("a field sent to an operation that takes none: %v", err)
	}
}

// ⚠️ An object that declares no additionalProperties is open, as JSON Schema
// says: its other members pass.
func TestCheckInputLeavesAnOpenObjectOpen(t *testing.T) {
	open := map[string]any{"type": "object", "description": "as the owner's app builds it"}
	if err := CheckInput(open, map[string]any{"anything": 1}); err != nil {
		t.Error(err)
	}
}

// ⚠️ A caller's field name is quoted with escapes and cut short in the
// refusal, never echoed raw.
func TestCheckInputQuotesACallersFieldName(t *testing.T) {
	err := CheckInput(checkSchema, map[string]any{"markdown": "x", "<b>" + strings.Repeat("a", 200): 1})
	msg := err.(*InputError).Message()
	if strings.Contains(msg, strings.Repeat("a", 100)) || !strings.HasPrefix(msg, `"<b>`) {
		t.Errorf("the name is not quoted and cut: %s", msg)
	}
}

func TestUncheckedKeywordsNamesWhatTheCheckWouldNotEvaluate(t *testing.T) {
	if got := UncheckedKeywords(checkSchema); len(got) != 0 {
		t.Errorf("a schema of checked keywords reports %v", got)
	}
	s := map[string]any{"type": "object", "properties": map[string]any{
		"n":    map[string]any{"type": "integer", "minimum": 1},
		"e":    map[string]any{"enum": []any{1, 2}},
		"f":    map[string]any{"type": "string", "format": "uri"},
		"list": map[string]any{"type": "array", "items": map[string]any{"pattern": "x"}},
	}, "oneOf": []any{}}
	got := strings.Join(UncheckedKeywords(s), " | ")
	for _, want := range []string{": oneOf", "n: minimum", "e: enum", "f: format", "list[]: pattern"} {
		if !strings.Contains(got, want) {
			t.Errorf("unchecked keywords %q lack %q", got, want)
		}
	}
}
