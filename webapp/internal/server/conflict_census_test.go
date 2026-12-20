// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ⛔ AN OPERATION STATES 409 EXACTLY WHEN ITS HANDLER CAN ANSWER IT.
//
// The description is generated from each operation's declaration, and 409 is
// stated only where the declaration says when (apidesc.Operation.Conflict).
// Nothing at run time can show which answers a handler is able to give, so
// this is a CENSUS OF THE SOURCE:
//
//  1. Every function in this package that names http.StatusConflict (or the
//     number 409) can answer it.
//  2. A function can answer whatever the functions it reaches can: a call or
//     a method value on its own receiver (s.handleAPIKeys, passed to forward
//     included) or a reference to a function of this package. Calls into
//     other packages are not followed; the last paragraph covers the ones
//     that could put a 409 on a /v1 answer.
//  3. Every /v1 operation this package serves is an api.HostRoute literal.
//     Its id comes from the literal's Type and Action, whether it declares a
//     conflict from its Conflict field, and what it reaches from its Serve.
//     An operation that can answer 409 and declares no Conflict fails, and so
//     does one that declares a Conflict its handler cannot answer.
//
// The census over-approximates by design: a handler shared by two methods
// answers 409 to one of them only, and a function counts as answering
// whatever it reaches on any path. Such a case is named in overReached with
// why, and an entry that is no longer needed fails too.
//
// It also holds the places outside this package that could put a 409 on a
// described operation: the API layer (webapp/internal/api, where the engine's
// and the blessing and follow operations' errors are mapped; only the
// envelope's code table may name 409) and the action layer (cli-go/pkg/ops,
// which may name none), the functions api.Host is given (apiHost), and
// polis.pub's service, which declares no /v1 operation of its own (it hands
// /v1 to the tenant's server).
func TestAnOperationStates409ExactlyWhenItsHandlerCanAnswerIt(t *testing.T) {
	g := parseConflictGraph(t, ".")

	// The census found these reach a 409 their operation never answers.
	overReached := map[string]string{
		"agent.list_tokens": "handleAPIKeys answers 409 only to POST (agent.make_token); list_tokens forwards a GET",
	}
	usedExemption := map[string]bool{}

	if len(g.routes) < 40 {
		t.Fatalf("the census found only %d host routes; is it still reading the HostRoute literals?", len(g.routes))
	}
	for _, rt := range g.routes {
		can := g.reachesConflict(rt.reach)
		if rt.id == "" {
			if can {
				t.Errorf("%s: a host route whose id is not literal can answer 409; give its Type and Action as literals so this census can hold its declaration", rt.pos)
			}
			continue
		}
		if _, ok := overReached[rt.id]; ok && can && !rt.declares {
			usedExemption[rt.id] = true
			continue
		}
		switch {
		case can && !rt.declares:
			t.Errorf("%s (%s): its handler can answer 409 (via %s), but the operation declares no Conflict; say when, so the description states 409",
				rt.id, rt.pos, strings.Join(g.conflictPath(rt.reach), " → "))
		case !can && rt.declares:
			t.Errorf("%s (%s): the operation declares a Conflict, but nothing its handler reaches answers 409; remove it", rt.id, rt.pos)
		}
	}
	for id := range overReached {
		if !usedExemption[id] {
			t.Errorf("overReached names %s, which the census no longer over-reaches (or which now declares a Conflict); remove the entry", id)
		}
	}

	// What api.Host is given beyond the host routes (blessing, following,
	// the query) serves operations that declare no Conflict.
	if fn, ok := g.funcs["Server.apiHost"]; ok {
		var roots []string
		for _, r := range fn.refs {
			if r != "Server.hostRoutes" {
				roots = append(roots, r)
			}
		}
		if g.reachesConflict(roots) {
			t.Errorf("a function api.Host is given can answer 409 (via %s); the operations it serves declare none",
				strings.Join(g.conflictPath(roots), " → "))
		}
	} else {
		t.Error("the census found no Server.apiHost")
	}

	// Outside this package: the API layer, where the engine's errors (the
	// content operations, coreOperations in cli-go/pkg/ops) and the blessing
	// and follow operations' errors become answers. Its 409s are found the
	// same way (any function naming StatusConflict or 409), and the
	// operations they belong to are not host routes, so they are read off the
	// served description below: the API layer may answer 409 outside the
	// envelope's code table exactly when at least one operation that is not a
	// host route declares a Conflict, and none may declare one when it cannot.
	var apiConflicts []string
	for _, where := range namesOf409(t, "../api") {
		if !strings.HasPrefix(where, "envelope.go:codeForStatus") {
			apiConflicts = append(apiConflicts, where)
		}
	}
	for _, where := range namesOf409(t, "../../../cli-go/pkg/ops") {
		t.Errorf("the action layer names 409 at %s; the operation it reaches must declare a Conflict and this census must hold it", where)
	}
	// polis.pub's service is not in the published tree, so the public build
	// has no ../hosted to read; where it exists, it is held to the census.
	if _, err := os.Stat("../hosted"); err == nil {
		for _, where := range declaresOperations(t, "../hosted") {
			t.Errorf("polis.pub's service declares an operation at %s; hold its 409 in this census", where)
		}
	}

	// And the served description says what the declarations say.
	_, h := queryRoutes(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/openapi.json", nil))
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string                    `json:"operationId"`
			Responses   map[string]map[string]any `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	declared, hostRoute := map[string]bool{}, map[string]bool{}
	for _, rt := range g.routes {
		if rt.id != "" {
			hostRoute[rt.id] = true
			if rt.declares {
				declared[rt.id] = true
			}
		}
	}
	stated := 0
	var engineDeclared []string
	for _, methods := range doc.Paths {
		for _, op := range methods {
			c, has := op.Responses["409"]
			if has {
				stated++
				if d, _ := c["description"].(string); strings.TrimSpace(d) == "" {
					t.Errorf("%s states 409 without saying when", op.OperationID)
				}
			}
			if !hostRoute[op.OperationID] {
				// An operation the API layer answers for: held below.
				if has {
					engineDeclared = append(engineDeclared, op.OperationID)
				}
				continue
			}
			if has != declared[op.OperationID] {
				t.Errorf("%s: the description states 409 = %v, its declaration's Conflict = %v", op.OperationID, has, declared[op.OperationID])
			}
		}
	}
	sort.Strings(engineDeclared)
	switch {
	case len(apiConflicts) > 0 && len(engineDeclared) == 0:
		t.Errorf("webapp/internal/api answers 409 at %s, but no operation it answers for declares a Conflict; "+
			"declare one (apidesc.Operation.Conflict, saying when) on each operation that error can reach", strings.Join(apiConflicts, ", "))
	case len(apiConflicts) == 0 && len(engineDeclared) > 0:
		t.Errorf("%s declare a Conflict, but nothing in webapp/internal/api answers 409 for them; remove it", strings.Join(engineDeclared, ", "))
	case len(apiConflicts) > 0:
		// Which of the API layer's operations a 409 can reach is not
		// visible to a source scan; say what is paired, for a reviewer.
		t.Logf("the API layer answers 409 at %s, declared by %s", strings.Join(apiConflicts, ", "), strings.Join(engineDeclared, ", "))
	}
	if stated == 0 {
		t.Error("the served description states 409 on no operation")
	}
}

type conflictFunc struct {
	direct bool     // names StatusConflict or 409 itself
	refs   []string // what it reaches in this package
}

type hostRouteLit struct {
	id       string // "" when Type or Action is not a literal
	declares bool
	reach    []string
	pos      string
}

type conflictGraph struct {
	funcs  map[string]*conflictFunc
	routes []hostRouteLit
}

func parseConflictGraph(t *testing.T, dir string) *conflictGraph {
	t.Helper()
	fset := token.NewFileSet()
	files := goFiles(t, fset, dir)
	pkgFuncs := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
				pkgFuncs[fd.Name.Name] = true
			}
		}
	}
	g := &conflictGraph{funcs: map[string]*conflictFunc{}}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			recvName, recvType := receiverOf(fd)
			key := fd.Name.Name
			if recvType != "" {
				key = recvType + "." + key
			}
			refsOf := func(n ast.Node) []string { return referencesIn(n, recvName, recvType, pkgFuncs) }
			g.funcs[key] = &conflictFunc{direct: names409(fd.Body), refs: refsOf(fd.Body)}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok || !isSel(lit.Type, "api", "HostRoute") {
					if ok {
						if at, isArr := lit.Type.(*ast.ArrayType); isArr && isSel(at.Elt, "api", "HostRoute") {
							for _, e := range lit.Elts {
								if el, ok := e.(*ast.CompositeLit); ok && el.Type == nil {
									g.routes = append(g.routes, hostRoute(fset, el, refsOf))
								}
							}
						}
					}
					return true
				}
				g.routes = append(g.routes, hostRoute(fset, lit, refsOf))
				return true
			})
		}
	}
	return g
}

func hostRoute(fset *token.FileSet, lit *ast.CompositeLit, refsOf func(ast.Node) []string) hostRouteLit {
	rt := hostRouteLit{pos: filepath.Base(fset.Position(lit.Pos()).Filename) + ":" + strconv.Itoa(fset.Position(lit.Pos()).Line)}
	var typ, action string
	typLit, actionLit := false, false
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch keyName(kv) {
		case "Op":
			op, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, oe := range op.Elts {
				okv, ok := oe.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch keyName(okv) {
				case "Type":
					typ, typLit = stringLit(okv.Value)
				case "Action":
					action, actionLit = stringLit(okv.Value)
				case "Conflict":
					rt.declares = true
				}
			}
		case "Serve":
			rt.reach = refsOf(kv.Value)
			if names409(kv.Value) {
				rt.reach = append(rt.reach, "<the Serve literal itself>")
			}
		}
	}
	if typLit && actionLit {
		rt.id = strings.TrimPrefix(typ, "pub.polis.") + "." + action
	}
	return rt
}

func (g *conflictGraph) reachesConflict(roots []string) bool { return len(g.conflictPath(roots)) > 0 }

// conflictPath is a chain from one of roots to a function that names 409,
// nil when none reaches one.
func (g *conflictGraph) conflictPath(roots []string) []string {
	seen := map[string]bool{}
	var walk func(k string) []string
	walk = func(k string) []string {
		if k == "<the Serve literal itself>" {
			return []string{k}
		}
		if seen[k] {
			return nil
		}
		seen[k] = true
		fn, ok := g.funcs[k]
		if !ok {
			return nil
		}
		if fn.direct {
			return []string{k}
		}
		for _, r := range fn.refs {
			if p := walk(r); p != nil {
				return append([]string{k}, p...)
			}
		}
		return nil
	}
	for _, r := range roots {
		if p := walk(r); p != nil {
			return p
		}
	}
	return nil
}

func goFiles(t *testing.T, fset *token.FileSet, dir string) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		t.Fatalf("no Go files in %s", dir)
	}
	return files
}

// namesOf409 lists, as file:function, every place in dir's non-test files
// that names http.StatusConflict or the number 409.
func namesOf409(t *testing.T, dir string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var out []string
	for _, f := range goFiles(t, fset, dir) {
		file := filepath.Base(fset.Position(f.Pos()).Filename)
		for _, d := range f.Decls {
			name := "<top level>"
			if fd, ok := d.(*ast.FuncDecl); ok {
				name = fd.Name.Name
			}
			if names409(d) {
				out = append(out, file+":"+name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// declaresOperations lists every apidesc.Operation or api.HostRoute literal in
// dir's non-test files.
func declaresOperations(t *testing.T, dir string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var out []string
	for _, f := range goFiles(t, fset, dir) {
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && (isSel(lit.Type, "apidesc", "Operation") || isSel(lit.Type, "api", "HostRoute")) {
				p := fset.Position(lit.Pos())
				out = append(out, filepath.Base(p.Filename)+":"+strconv.Itoa(p.Line))
			}
			return true
		})
	}
	return out
}

func names409(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if isSel(x, "http", "StatusConflict") {
				found = true
			}
		case *ast.BasicLit:
			if x.Kind == token.INT && x.Value == "409" {
				found = true
			}
		}
		return !found
	})
	return found
}

// referencesIn is what n reaches in this package: a selector on the
// receiver (a call or a method value) and any identifier naming one of the
// package's functions.
func referencesIn(n ast.Node, recvName, recvType string, pkgFuncs map[string]bool) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && recvName != "" && id.Name == recvName {
				out = append(out, recvType+"."+x.Sel.Name)
			}
			return true
		case *ast.Ident:
			if pkgFuncs[x.Name] {
				out = append(out, x.Name)
			}
		}
		return true
	})
	return out
}

func receiverOf(fd *ast.FuncDecl) (name, typ string) {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return "", ""
	}
	field := fd.Recv.List[0]
	expr := field.Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		typ = id.Name
	}
	if len(field.Names) > 0 {
		name = field.Names[0].Name
	}
	return name, typ
}

func isSel(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == name
}

func keyName(kv *ast.KeyValueExpr) string {
	if id, ok := kv.Key.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
