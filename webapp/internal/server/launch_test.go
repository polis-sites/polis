// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/owner"
)

const testLaunchSecret = "test-launch-secret"

// testLaunch is a launch whose secret tests know.
func testLaunch() *launch {
	return &launch{secret: testLaunchSecret, cookie: owner.LaunchCookieName(8765), code: "test-code"}
}

// asLaunchOwner makes r present the test launch's secret, as a script would.
func asLaunchOwner(r *http.Request) *http.Request {
	r.Header.Set(owner.LaunchSecretHeader, testLaunchSecret)
	return r
}

// ⭐ The one-time link: its first use sets the launch cookie (HttpOnly,
// SameSite=Strict) and sends the browser on without the code; a second use
// sets nothing.
func TestTheLaunchLinkWorksOnce(t *testing.T) {
	l, err := newLaunch(8765)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.secret) < 40 || len(l.code) < 40 || l.secret == l.code {
		t.Fatalf("weak or reused launch values: secret %d chars, code %d chars", len(l.secret), len(l.code))
	}
	link := l.link("http://localhost:8765")
	u, err := url.Parse(link)
	if err != nil || u.Path != "/_/" {
		t.Fatalf("link %q does not open the owner app", link)
	}
	h := l.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, u.RequestURI(), nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/_/" {
		t.Fatalf("first use = %d → %q, want 303 → /_/", w.Code, w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("first use set %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != owner.LaunchCookieName(8765) || c.Value != l.secret || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Errorf("launch cookie = %+v", c)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, u.RequestURI(), nil))
	if len(w.Result().Cookies()) != 0 {
		t.Error("the link set the cookie a second time")
	}
	if w.Code != http.StatusSeeOther {
		t.Errorf("second use = %d, want the code dropped from the address", w.Code)
	}

	// A wrong code sets nothing either.
	l2, _ := newLaunch(8765)
	w = httptest.NewRecorder()
	l2.middleware(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/_/?"+launchCodeParam+"=guess&x=1", nil))
	if len(w.Result().Cookies()) != 0 || w.Header().Get("Location") != "/_/?x=1" {
		t.Errorf("a wrong code = %d → %q with %d cookies", w.Code, w.Header().Get("Location"), len(w.Result().Cookies()))
	}
}

// ⭐ The owner app's pages are refused, with a page that says how to get in, to
// a browser without the cookie; the site's public pages are not.
func TestTheOwnerAppNeedsTheLaunchCookie(t *testing.T) {
	l := testLaunch()
	h := l.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	get := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, p := range []string{"/_/", "/_/write", "/_/v5/frame.js"} {
		w := get(p, nil)
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "polis serve") {
			t.Errorf("GET %s with no cookie = %d", p, w.Code)
		}
		if w := get(p, &http.Cookie{Name: l.cookie, Value: "wrong"}); w.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with a wrong cookie = %d", p, w.Code)
		}
		if w := get(p, &http.Cookie{Name: l.cookie, Value: testLaunchSecret}); w.Code != http.StatusOK {
			t.Errorf("GET %s with the cookie = %d", p, w.Code)
		}
	}
	for _, p := range []string{"/", "/posts/x.html", "/.well-known/polis"} {
		if w := get(p, nil); w.Code != http.StatusOK {
			t.Errorf("public GET %s = %d, want it passed through", p, w.Code)
		}
	}
}

// ⭐ The secret file is the owner's alone (0600 in a 0700 directory), and a
// symlink planted at its address is replaced, never written through.
func TestTheLaunchSecretFileIsTheOwnersAlone(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".polis", "serve"), 0o755); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(elsewhere, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, filepath.FromSlash(LaunchSecretKey))
	if err := os.Symlink(elsewhere, path); err != nil {
		t.Fatal(err)
	}
	if err := writeLaunchSecret(dir, "s3cret"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("secret file mode = %v, want a regular 0600 file", fi.Mode())
	}
	if di, _ := os.Stat(filepath.Dir(path)); di.Mode().Perm() != 0o700 {
		t.Errorf("secret directory mode = %v, want 0700", di.Mode().Perm())
	}
	if b, _ := os.ReadFile(path); strings.TrimSpace(string(b)) != "s3cret" {
		t.Errorf("secret file holds %q", b)
	}
	if b, _ := os.ReadFile(elsewhere); string(b) != "untouched" {
		t.Error("the secret was written through a planted symlink")
	}
}

// ⭐ Through the whole self-hosted chain: a bare loopback request cannot act as
// the owner (the finding: a curl with no credentials published a signed post),
// the launch secret can, and the root is the site's public front page.
func TestALocalServerRefusesABareLoopbackRequest(t *testing.T) {
	s := newConfiguredServer(t)
	s.BoundToLoopback = true
	s.launch = testLaunch()
	h := localhostModeHandler(nil, s.launch.middleware(s.instanceHandler(editorRoutes(s, newTestFS()))))
	do := func(method, path, body string, secret bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "127.0.0.1:8765"
		r.Header.Set("Content-Type", "application/json")
		if secret {
			asLaunchOwner(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do(http.MethodPost, "/v1/content/post", `{"markdown":"# hi\n\nhello"}`, false); w.Code != http.StatusUnauthorized {
		t.Errorf("a bare loopback publish = %d %s, want 401", w.Code, w.Body.String())
	}
	if w := do(http.MethodPost, "/v1/content/post/actions/save_draft", `{"markdown":"x"}`, true); w.Code >= 300 {
		t.Errorf("the owner, with the launch secret, saves a draft = %d %s", w.Code, w.Body.String())
	}
	if w := do(http.MethodGet, "/api/download-site", "", false); w.Code == http.StatusOK {
		t.Error("a bare loopback request downloaded the site")
	}
}

// ⛔ The redirect after a launch code names a path on this server, never
// another host, whatever path the link carried.
func TestTheLaunchRedirectNeverLeavesThisServer(t *testing.T) {
	l, err := newLaunch(8765)
	if err != nil {
		t.Fatal(err)
	}
	h := l.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct{ path, query, want string }{
		{"//evil.example/x", launchCodeParam + "=guess", "/"},
		{"/\\evil.example", launchCodeParam + "=guess", "/"},
		{"/_/\\x", launchCodeParam + "=guess&a=1", "/?a=1"},
		{"/_/write", launchCodeParam + "=guess&a=1", "/_/write?a=1"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL.Path, req.URL.RawQuery = c.path, c.query
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != c.want {
			t.Errorf("%q = %d → %q, want 303 → %q", c.path, w.Code, w.Header().Get("Location"), c.want)
		}
	}
}
