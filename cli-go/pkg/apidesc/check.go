// SPDX-License-Identifier: AGPL-3.0-only

package apidesc

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ⭐⭐ THE ONE INPUT CHECK. A request's fields are checked against the
// operation's declared Input, the same declaration the description
// (/v1/openapi.json) publishes, before its handler runs: the action layer's
// dispatch does it for every content operation (so /v1, MCP and the CLI's
// in-process engine get the same answer), and the webapp's wrapper for every
// host route. A field the operation does not take, a field of the wrong type,
// or a required field missing is refused, naming the field, and nothing is
// written.
//
// ⛔ It evaluates only the keywords the declarations use (Keywords), and
// TestEveryInputUsesOnlyCheckedKeywords fails on a declaration that uses any
// other, so a schema can never promise a check that is not made. A new
// keyword is added here, with its evaluation, before a declaration uses it.

// Keywords are the JSON Schema keywords CheckInput evaluates. description is
// an annotation: it is read past, never evaluated.
var Keywords = map[string]bool{
	"type": true, "properties": true, "required": true, "additionalProperties": true,
	"items": true, "enum": true, "description": true,
}

// InputError is a request whose fields do not match its operation's Input.
// Its message names the field and, for a wrong type, the type expected.
type InputError struct {
	// Field is the field's place in the body: "page_path", "tokens.site",
	// "rules[2]"; "" for the body itself.
	Field string
	// Problem is what is wrong: ProblemMissing, ProblemType,
	// ProblemUndeclared or ProblemEnum.
	Problem string
	// Expected is the type, or the values, the field must have (for
	// ProblemType and ProblemEnum).
	Expected string
}

// What an InputError can say.
const (
	ProblemMissing    = "missing"
	ProblemType       = "type"
	ProblemUndeclared = "undeclared"
	ProblemEnum       = "enum"
)

// Message is the refusal for a person, naming the field.
//
// ⚠️ An undeclared field's name is the caller's own text, so it is quoted with
// escapes and cut short; every other name is the declaration's.
func (e *InputError) Message() string {
	name := e.Field
	switch e.Problem {
	case ProblemMissing:
		return name + " is required."
	case ProblemUndeclared:
		return quoteField(e.Field) + " is not a field this operation takes."
	case ProblemEnum:
		return name + " must be one of: " + e.Expected + "."
	}
	if e.Field == "" {
		return "The request body must be " + e.Expected + "."
	}
	return name + " must be " + e.Expected + "."
}

func (e *InputError) Error() string { return "invalid request: " + e.Message() }

// quoteField quotes a caller's field name for a message, with escapes, cut
// short: never echoed raw.
func quoteField(f string) string {
	if len(f) > 64 {
		f = f[:64] + "…"
	}
	return fmt.Sprintf("%q", f)
}

// CheckInput checks a request's fields against an operation's declared Input.
// A nil schema is an operation that takes no body: any field is refused.
// filled names the fields the host fills itself from the request's path or
// query string (an {id}, a limit), which are not the body's and are not
// checked. It answers nil, or the first problem as an *InputError.
func CheckInput(schema map[string]any, payload map[string]any, filled ...string) error {
	if schema == nil {
		schema = map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	}
	body := make(map[string]any, len(payload))
	for k, v := range payload {
		body[k] = v
	}
	for _, f := range filled {
		delete(body, f)
	}
	return check(schema, body, "")
}

// check checks one value against one schema; at is the value's place.
func check(schema map[string]any, v any, at string) error {
	if t, ok := schema["type"]; ok && !typeMatches(t, v) {
		return &InputError{Field: at, Problem: ProblemType, Expected: typeWords(t)}
	}
	if e, ok := schema["enum"]; ok && !inEnum(e, v) {
		return &InputError{Field: at, Problem: ProblemEnum, Expected: strings.Join(enumWords(e), ", ")}
	}
	switch val := v.(type) {
	case map[string]any:
		return checkObject(schema, val, at)
	case []any:
		if item, ok := schema["items"].(map[string]any); ok {
			for i, x := range val {
				if err := check(item, x, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case []string:
		if item, ok := schema["items"].(map[string]any); ok {
			for i, x := range val {
				if err := check(item, x, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// checkObject checks an object's members: undeclared ones first, then each
// declared one's own schema, then the required ones, each in name order so
// the same request always gets the same answer.
func checkObject(schema map[string]any, obj map[string]any, at string) error {
	props, _ := schema["properties"].(map[string]any)
	names := make([]string, 0, len(obj))
	for k := range obj {
		names = append(names, k)
	}
	sort.Strings(names)
	extra, hasExtra := schema["additionalProperties"]
	for _, k := range names {
		if _, declared := props[k]; declared {
			continue
		}
		switch ap := extra.(type) {
		case bool:
			if !ap {
				return &InputError{Field: join(at, k), Problem: ProblemUndeclared}
			}
		case map[string]any:
			if err := check(ap, obj[k], join(at, k)); err != nil {
				return err
			}
		default:
			if hasExtra {
				// A declaration this check cannot read refuses rather than
				// letting the field through (the census catches it first).
				return &InputError{Field: join(at, k), Problem: ProblemUndeclared}
			}
		}
	}
	for _, k := range names {
		p, ok := props[k].(map[string]any)
		if !ok {
			continue
		}
		if err := check(p, obj[k], join(at, k)); err != nil {
			return err
		}
	}
	for _, k := range stringList(schema["required"]) {
		if _, ok := obj[k]; !ok {
			return &InputError{Field: join(at, k), Problem: ProblemMissing}
		}
	}
	return nil
}

func join(at, k string) string {
	if at == "" {
		return k
	}
	return at + "." + k
}

// typeMatches reports whether v is of the declared type (a name, or a list of
// names). Values come from a decoded JSON body or a Go caller, so a number is
// any Go number and an array may be a []string.
func typeMatches(t any, v any) bool {
	for _, name := range stringList(t) {
		if isType(name, v) {
			return true
		}
	}
	return false
}

func isType(name string, v any) bool {
	switch name {
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		switch v.(type) {
		case []any, []string:
			return true
		}
		return false
	case "number":
		_, ok := number(v)
		return ok
	case "integer":
		f, ok := number(v)
		return ok && f == math.Trunc(f) && !math.IsInf(f, 0)
	}
	return false
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	}
	return 0, false
}

// typeWords is a declared type said for a person: "a string", "an object or null".
func typeWords(t any) string {
	var words []string
	for _, name := range stringList(t) {
		switch name {
		case "string", "boolean", "number", "integer", "object", "array":
			article := "a "
			if name == "integer" || name == "object" || name == "array" {
				article = "an "
			}
			words = append(words, article+name)
		default:
			words = append(words, name)
		}
	}
	return strings.Join(words, " or ")
}

func inEnum(e any, v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, allowed := range enumWords(e) {
		if allowed == s {
			return true
		}
	}
	return false
}

// enumWords is an enum's values; the declarations' enums are strings.
func enumWords(e any) []string { return stringList(e) }

// stringList reads a list of strings declared as []string or []any (a single
// string is a list of one).
func stringList(v any) []string {
	switch l := v.(type) {
	case string:
		return []string{l}
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// UncheckedKeywords answers each keyword a schema uses, at any depth, that
// CheckInput does not evaluate, and each keyword it evaluates but whose value
// it cannot read (an enum of numbers, a type that is not a name), as
// "place: keyword". Empty means every keyword the schema uses is checked.
func UncheckedKeywords(schema map[string]any) []string {
	var out []string
	walkSchema(schema, "", &out)
	sort.Strings(out)
	return out
}

func walkSchema(s map[string]any, at string, out *[]string) {
	bad := func(k string) { *out = append(*out, at+": "+k) }
	for k, v := range s {
		if !Keywords[k] {
			bad(k)
			continue
		}
		switch k {
		case "type":
			names := stringList(v)
			if len(names) == 0 {
				bad(k)
			}
			for _, n := range names {
				switch n {
				case "string", "boolean", "null", "object", "array", "number", "integer":
				default:
					bad(k + " " + n)
				}
			}
		case "enum":
			if len(stringList(v)) == 0 || !allStrings(v) {
				bad(k)
			}
		case "required":
			if !allStrings(v) {
				bad(k)
			}
		case "properties":
			props, ok := v.(map[string]any)
			if !ok {
				bad(k)
				continue
			}
			for name, p := range props {
				ps, ok := p.(map[string]any)
				if !ok {
					bad(k + " " + name)
					continue
				}
				walkSchema(ps, join(at, name), out)
			}
		case "additionalProperties":
			switch ap := v.(type) {
			case bool:
			case map[string]any:
				walkSchema(ap, join(at, "*"), out)
			default:
				bad(k)
			}
		case "items":
			item, ok := v.(map[string]any)
			if !ok {
				bad(k)
				continue
			}
			walkSchema(item, at+"[]", out)
		}
	}
}

func allStrings(v any) bool {
	switch l := v.(type) {
	case []string:
		return true
	case []any:
		for _, x := range l {
			if _, ok := x.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}
