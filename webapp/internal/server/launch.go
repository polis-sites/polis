// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/polis-sites/polis/cli-go/pkg/owner"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// The per-launch secret of a laptop's `polis serve`.
//
// ⭐ WHAT THE LOCAL SERVER TRUSTS: a request that presents this launch's
// secret, on a listener bound to loopback. Each start makes a new secret,
// writes it to LaunchSecretKey (readable by the owner's account alone) and
// prints a one-time link that hands it to a browser as an HttpOnly cookie.
// Scripts send it in owner.LaunchSecretHeader. Everything else on loopback
// (another account on the machine, a dev container, a forwarded port, a local
// program that cannot read the owner's files) is refused as the owner. The
// site's public pages are served to anyone who can reach the listener, as
// they would be on the web.
//
// ⛔ A program running as the owner's own account is out of scope: it can read
// the secret file, and the site's private key beside it.
//
// ⚠️ Browsers send a localhost cookie to every port on localhost, so a page
// another local account serves on a different port, opened in the owner's
// browser, would receive the cookie. The cookie's name carries the port only so
// that two of the owner's own servers do not sign each other out.

// LaunchSecretKey is where the secret is written, site-relative.
const LaunchSecretKey = ".polis/serve/launch-secret" //nolint:gosec // G101: a path name, not a credential

// launchCodeParam is the query parameter the one-time link carries.
const launchCodeParam = "polis-launch"

// launch holds one start's secret and its one-time code.
type launch struct {
	secret string
	cookie string

	mu   sync.Mutex
	code string // "" once used
}

// newLaunch makes a launch for a server on port.
func newLaunch(port int) (*launch, error) {
	secret, err := randomToken()
	if err != nil {
		return nil, err
	}
	code, err := randomToken()
	if err != nil {
		return nil, err
	}
	return &launch{secret: secret, cookie: owner.LaunchCookieName(port), code: code}, nil
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("launch secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// link is the one-time address that signs a browser in, opening the owner app.
func (l *launch) link(base string) string {
	return base + "/_/?" + launchCodeParam + "=" + url.QueryEscape(l.code)
}

// redeem uses the one-time code: true once, for the right code.
func (l *launch) redeem(code string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.code == "" || !owner.SameSecret(code, l.code) {
		return false
	}
	l.code = ""
	return true
}

// writeLaunchSecret writes the secret for scripts to read, readable by the
// owner's account alone.
//
// ⛔ Replaced, never written through: WriteFileAtomic with keepMode false
// replaces a symlink planted at the address rather than writing the secret
// wherever it points, and applies 0600 even if an older file was wider.
func writeLaunchSecret(dataDir, secret string) error {
	path := filepath.Join(dataDir, filepath.FromSlash(LaunchSecretKey))
	// Stays: the launch secret is a local file of a loopback server, which
	// only ever runs on a POSIX data dir; its directory must be 0700 and the
	// file 0600, which the store's Put does not promise for an existing file.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // G302: a directory, which needs its execute bit; 0700 is owner-only
		return err
	}
	return storage.WriteFileAtomic(path, []byte(secret+"\n"), 0o600, false)
}

// launchMiddleware runs on `polis serve`'s listener, in front of everything:
//
//   - a request carrying the one-time code is answered with the launch cookie
//     (once) and sent on to the same address without the code, so it stays out
//     of the address bar and the history;
//   - the owner app's pages (/_/ and below) are refused, with a page that says
//     how to get in, to a browser without the cookie. The data behind them is
//     refused anyway (the owner seam); this is what the owner reads.
func (l *launch) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if code := q.Get(launchCodeParam); code != "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if l.redeem(code) {
				http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: a plain-http loopback listener cannot carry a Secure cookie; HttpOnly and SameSite=Strict are set
					Name:     l.cookie,
					Value:    l.secret,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
			}
			q.Del(launchCodeParam)
			target := r.URL.Path
			// ⛔ Only ever a path on this server: "//host/x" or "/\host" is
			// read by a browser as another host, and the code need not even be
			// right for this redirect to happen.
			if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.Contains(target, "\\") {
				target = "/"
			}
			if enc := q.Encode(); enc != "" {
				target += "?" + enc
			}
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, target, http.StatusSeeOther) //nolint:gosec // G710: the request's own path on this server, with its query minus the code
			return
		}
		if isAppPath(trimLeadingSlash(r.URL.Path)) && !l.presented(r) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(launchRefusalPage))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// presented reports whether r carries this launch's secret.
func (l *launch) presented(r *http.Request) bool {
	if v := r.Header.Get(owner.LaunchSecretHeader); v != "" {
		return owner.SameSecret(v, l.secret)
	}
	c, err := r.Cookie(l.cookie)
	return err == nil && owner.SameSecret(c.Value, l.secret)
}

func trimLeadingSlash(p string) string {
	if len(p) > 0 && p[0] == '/' {
		return p[1:]
	}
	return p
}

const launchRefusalPage = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="robots" content="noindex"><title>polis</title></head>
<body style="font-family: system-ui, sans-serif; max-width: 36rem; margin: 4rem auto; padding: 0 1rem; line-height: 1.5">
<h1 style="font-size: 1.25rem">Open the link polis serve printed</h1>
<p>This server lets in only the browser that opened the link <code>polis serve</code> printed when it started. Each link works once.</p>
<p>To get a new one, stop <code>polis serve</code> and start it again.</p>
<p>Your site's public pages are at <a href="/">/</a>.</p>
</body></html>
`
