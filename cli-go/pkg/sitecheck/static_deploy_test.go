// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"archive/tar"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// A site made by `polis init` and deployed the two ways the docs describe, then
// validated from outside. These are the outside-in proofs of what a static host
// does with a site directory; they do not stand in for a real deploy.

// initServedSite initialises a site whose base URL is the address the returned
// (not yet started) server will listen on.
func initServedSite(t *testing.T) (dir string, ts *httptest.Server) {
	t.Helper()
	ts = httptest.NewUnstartedServer(nil)
	dir = t.TempDir()
	base := "http://" + ts.Listener.Addr().(*net.TCPAddr).String()
	if _, err := site.Init(storage.At(dir), site.InitOptions{Author: "Example", BaseURL: base}); err != nil {
		t.Fatal(err)
	}
	return dir, ts
}

// gitDeployTree is what a git push would publish: the files git commits from
// the site directory, honouring the .gitignore init wrote.
func gitDeployTree(t *testing.T, dir string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	git := func(args ...string) []byte {
		cmd := exec.Command("git", append([]string{"-c", "user.name=Example", "-c", "user.email=me@example.com", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "First post")
	out := t.TempDir()
	tr := tar.NewReader(bytes.NewReader(git("archive", "HEAD")))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(out, filepath.FromSlash(h.Name))
		if h.Typeflag == tar.TypeDir {
			_ = os.MkdirAll(p, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		data, _ := io.ReadAll(tr)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// pagesHandler serves dir as GitHub Pages' default (Jekyll) build publishes
// it: with no .nojekyll at the root, nothing under a path segment starting
// "." or "_" is published.
func pagesHandler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(dir, ".nojekyll")); err != nil {
			for _, seg := range strings.Split(r.URL.Path, "/") {
				if strings.HasPrefix(seg, ".") || strings.HasPrefix(seg, "_") {
					http.NotFound(w, r)
					return
				}
			}
		}
		files.ServeHTTP(w, r)
	})
}

// ⭐ Pushed to GitHub Pages as the quick start says, a fresh site still serves
// its identity: init writes .nojekyll, without which Jekyll drops .well-known
// and every .versions directory. And git leaves .polis and .env* behind.
func TestAFreshSiteDeployedToPagesWithGitServesItsIdentityAndNoPrivateFile(t *testing.T) {
	dir, ts := initServedSite(t)
	deploy := gitDeployTree(t, dir)
	ts.Config.Handler = pagesHandler(deploy)
	ts.Start()
	defer ts.Close()

	report := NewRemote().RunSite(ts.URL)
	if report.FatalError != "" {
		t.Fatalf("validate from outside: %s", report.FatalError)
	}
	for _, c := range report.Checks {
		if c.Outcome == OutcomeFailed {
			t.Errorf("%s failed: %s %v", c.ID, c.Detail, c.Findings)
		}
	}
	if c := checkByID(t, report, "identity.private_files_served"); c.Outcome != OutcomePassed {
		t.Errorf("identity.private_files_served = %v, want passed", c.Outcome)
	}
}

// ⛔ Copied whole to a static host, the site directory serves its private key,
// and validate says so by URL, never by content.
func TestValidateFailsASiteDirectoryCopiedWholeToAStaticHost(t *testing.T) {
	dir, ts := initServedSite(t)
	ts.Config.Handler = http.FileServer(http.Dir(dir))
	ts.Start()
	defer ts.Close()

	report := NewRemote().RunSite(ts.URL)
	c := checkByID(t, report, "identity.private_files_served")
	if c.Outcome != OutcomeFailed {
		t.Fatalf("identity.private_files_served = %v, want failed", c.Outcome)
	}
	joined := strings.Join(c.Findings, "\n")
	if !strings.Contains(joined, "/.polis/keys/id_ed25519") {
		t.Errorf("the finding does not name the key file: %q", joined)
	}
	key, err := os.ReadFile(filepath.Join(dir, ".polis", "keys", "id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Split(strings.TrimSpace(string(key)), "\n")
	if len(body) < 3 {
		t.Fatalf("unexpected key file shape")
	}
	if strings.Contains(joined+c.Detail, body[1]) {
		t.Error("the report carries key material")
	}
}
