// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// tag apply stores a tag name it can store as written, and when it has to
// change the name, it says the name it stored: in --json beside the name as
// typed, and in the terminal in one line.
func TestTagApplySaysTheNameItStoredWhenItChangedIt(t *testing.T) {
	var target string
	dir, _ := twinSites(t, bothWaysBase, func(dir string) {
		target = bothWaysBase + "/" + publishedPost(t, dir, bothWaysBase, "# Tagged\n\nA post to tag.\n")
	})

	answer := func(out []byte) map[string]any {
		t.Helper()
		var env struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(out, &env); err != nil {
			t.Fatalf("not one JSON document: %v\n%s", err, out)
		}
		return env.Data
	}

	data := answer(runCLI(t, "tag", dir, bothWaysBase, []string{"apply", "r&d<x>", target}, "DISCOVERY_SERVICE_URL="))
	if data["tag"] != "rdx" || data["requested"] != "r&d<x>" {
		t.Errorf("a changed name: data = %v, want tag rdx and requested r&d<x>", data)
	}

	data = answer(runCLI(t, "tag", dir, bothWaysBase, []string{"apply", "rust", target}, "DISCOVERY_SERVICE_URL="))
	if _, ok := data["requested"]; ok || data["tag"] != "rust" {
		t.Errorf("an unchanged name: data = %v, want tag rust and no requested", data)
	}

	note := tagRenameNote("r&d<x>", "rdx")
	if !strings.Contains(note, `"rdx"`) || !strings.Contains(note, `"r&d<x>"`) {
		t.Errorf("the terminal note names neither name: %q", note)
	}
	if tagRenameNote("rust", "rust") != "" {
		t.Error("an unchanged name printed a note")
	}
}
