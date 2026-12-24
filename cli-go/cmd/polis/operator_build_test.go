// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const operatorFlag = "-X main.OperatorBuild=1"

// The copy of polis on the hosted machine is built knowing an operator serves
// the sites there. -X on a name that does not exist is silently ignored, so the
// flag's effect is checked by building with it (below), not only its presence.
func TestTheHostedMachinesCLIIsAnOperatorBuild(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "deploy-from-ref.sh"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("no deploy script in this tree (the public repo carries cli-go but not scripts/)")
	} else if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), operatorFlag) {
		t.Errorf("sync_cli no longer builds with %q: every site the machine's CLI draws would be drawn for a plain file host", operatorFlag)
	}
}

func TestAnOperatorBuildDrawsForAServer(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the command twice")
	}
	for _, c := range []struct{ name, flags, drawn string }{
		{"operator", operatorFlag, "server"},
		{"released", "", "static"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			bin := filepath.Join(tmp, "polis")
			if out, err := exec.Command("go", "build", "-ldflags", c.flags, "-o", bin, ".").CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			site := filepath.Join(tmp, "site")
			if err := os.Mkdir(site, 0o755); err != nil {
				t.Fatal(err)
			}
			run := func(args ...string) []byte {
				cmd := exec.Command(bin, args...)
				cmd.Dir = site
				cmd.Env = append(os.Environ(), "POLIS_MODE=", "DISCOVERY_SERVICE_URL=none", "POLIS_BASE_URL=https://test.example")
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("polis %v: %v\n%s", args, err, out)
				}
				return out
			}
			run("--json", "init")
			var answer struct {
				Data struct {
					Hosting struct {
						DrawnFor string `json:"drawn_for"`
					} `json:"hosting"`
				} `json:"data"`
			}
			out := run("--json", "render", "--force")
			if err := json.Unmarshal(out, &answer); err != nil {
				t.Fatalf("render's answer: %v\n%s", err, out)
			}
			if got := answer.Data.Hosting.DrawnFor; got != c.drawn {
				t.Errorf("drawn for %q, want %q", got, c.drawn)
			}
			page, err := os.ReadFile(filepath.Join(site, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			if files := strings.Contains(string(page), `data-host="files"`); files != (c.drawn == "static") {
				t.Errorf("the home page is drawn for plain files: %v", files)
			}
		})
	}
}
