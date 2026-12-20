// SPDX-License-Identifier: AGPL-3.0-only

package site

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// Init states only the name it was given. It used to fall back to the
// machine's git user.name, publishing the owner's login as the site's author
// and title without asking.
func TestInitNeverPublishesTheMachinesGitName(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = machine-login\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if out, _ := exec.Command("git", "config", "user.name").Output(); string(out) != "machine-login\n" {
		t.Fatalf("the test's git name is not in effect: %q", out)
	}

	dir := t.TempDir()
	if _, err := Init(storage.At(dir), InitOptions{}); err != nil {
		t.Fatal(err)
	}
	wk, err := LoadWellKnown(storage.At(dir))
	if err != nil {
		t.Fatal(err)
	}
	if wk.AuthorName != "" || wk.SiteTitle != "" {
		t.Errorf("author_name %q, site_title %q; want neither, as no name was given", wk.AuthorName, wk.SiteTitle)
	}

	named := t.TempDir()
	if _, err := Init(storage.At(named), InitOptions{Author: "Alice Liddell"}); err != nil {
		t.Fatal(err)
	}
	wk, _ = LoadWellKnown(storage.At(named))
	if wk.AuthorName != "Alice Liddell" || wk.SiteTitle != "Alice Liddell" {
		t.Errorf("author_name %q, site_title %q; want the given name for both", wk.AuthorName, wk.SiteTitle)
	}
}
