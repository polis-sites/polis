// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A repository made first, with its own .gitignore, is an ordinary place to
// start a site. After init, real git must stage neither the private key nor
// .env, and init must say git leaves them out only when it does.
func TestInitKeepsThePrivateKeyOutOfGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	oldDataDir, oldJSON, oldBase := dataDir, jsonOutput, baseURL
	defer func() { dataDir, jsonOutput, baseURL = oldDataDir, oldJSON, oldBase }()
	jsonOutput = false

	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	initSite := func(dir string) string {
		dataDir, baseURL = dir, "https://example.com"
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		handleInit([]string{"--license", "none"})
		w.Close()
		os.Stdout = old
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		return buf.String()
	}
	exposed := func(staged string) bool {
		return strings.Contains(staged, "'.polis/") || strings.Contains(staged, "'.env")
	}

	for name, tc := range map[string]struct {
		gitignore string // "-" for none
		added     string // what init says it added, "" for nothing
	}{
		"none":                  {"-", ""},
		"another project's":     {"node_modules\n", ".polis/ and .env*"},
		"no final newline":      {"node_modules", ".polis/ and .env*"},
		"empty":                 {"", ".polis/ and .env*"},
		"Windows line endings":  {"node_modules\r\n.env\r\n", ".polis/ and .env*"},
		"only .env":             {".env*\n", ".polis/"},
		"taken back by a later": {".polis/\n.env*\n!.polis/\n!.env*\n", ".polis/ and .env*"},
		"already complete":      {"node_modules\n/.polis\n.env*\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			git(dir, "init", "-q")
			p := filepath.Join(dir, ".gitignore")
			if tc.gitignore != "-" {
				if err := os.WriteFile(p, []byte(tc.gitignore), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out := initSite(dir)
			staged := git(dir, "add", "-An", ".")
			if exposed(staged) {
				t.Errorf("git add would commit private files:\n%s", staged)
			}
			if !strings.Contains(out, "(git does)") || !strings.Contains(out, "kept out of git by .gitignore") {
				t.Errorf("init does not say git leaves the private files out:\n%s", out)
			}
			got, _ := os.ReadFile(p)
			if tc.gitignore != "-" && !strings.HasPrefix(string(got), tc.gitignore) {
				t.Errorf("the owner's lines were changed: %q", got)
			}
			if tc.added == "" {
				if strings.Contains(out, "to your .gitignore") {
					t.Errorf("init says it added lines:\n%s", out)
				}
				if tc.gitignore != "-" && string(got) != tc.gitignore {
					t.Errorf("a complete .gitignore was changed: %q", got)
				}
			} else if !strings.Contains(out, "Added "+tc.added+" to your .gitignore") {
				t.Errorf("init does not say it added %s:\n%s", tc.added, out)
			}
		})
	}

	// git does not read a .gitignore that is a symbolic link, so init can
	// protect nothing there, and must not claim otherwise.
	t.Run("a symbolic link", func(t *testing.T) {
		dir := t.TempDir()
		git(dir, "init", "-q")
		shared := filepath.Join(t.TempDir(), "ignore")
		if err := os.WriteFile(shared, []byte(".polis/\n.env*\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(shared, filepath.Join(dir, ".gitignore")); err != nil {
			t.Skip(err)
		}
		out := initSite(dir)
		if strings.Contains(out, "git does") || strings.Contains(out, "kept out of git") {
			t.Errorf("init claims git leaves the private files out:\n%s", out)
		}
	})
}
