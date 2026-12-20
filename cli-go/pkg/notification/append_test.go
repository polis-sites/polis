// SPDX-License-Identifier: AGPL-3.0-only

package notification

import (
	"fmt"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

func ids(t *testing.T, m *Manager) []string {
	t.Helper()
	all, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range all {
		out = append(out, e.ID)
	}
	return out
}

// ⭐ An entry already recorded, or twice in one batch, is recorded once.
func TestAppendRecordsEachEntryOnce(t *testing.T) {
	m := NewManager(storage.At(t.TempDir()), "ds.example")
	c := StateEntry{ID: "new-comment:https://bob.example/c.md", RuleID: "new-comment", Actor: "bob.example"}
	if n, err := m.Append([]StateEntry{c, c}); err != nil || n != 1 {
		t.Fatalf("first append: %d, %v; want 1", n, err)
	}
	if n, _ := m.Append([]StateEntry{c}); n != 0 {
		t.Errorf("second append of the same entry wrote %d, want 0", n)
	}
	if got := ids(t, m); len(got) != 1 {
		t.Errorf("file holds %v", got)
	}
}

// ⭐ A follower's entries alternate: a re-announce of someone already
// following is not new, but following again after leaving is.
func TestAppendRecordsAFollowerOnlyWhenTheirStateChanges(t *testing.T) {
	m := NewManager(storage.At(t.TempDir()), "ds.example")
	f := func(id, rule string) StateEntry { return StateEntry{ID: id, RuleID: rule, Actor: "Alice.example"} }
	n, err := m.Append([]StateEntry{
		f("a1", "new-follower"),
		f("a2", "new-follower"), // re-announce
		f("a3", "lost-follower"),
		f("a4", "lost-follower"), // again
		f("a5", "new-follower"),  // back
	})
	if err != nil || n != 3 {
		t.Fatalf("append: %d, %v; want 3", n, err)
	}
	if got := fmt.Sprint(ids(t, m)); got != "[a1 a3 a5]" {
		t.Errorf("file holds %s, want [a1 a3 a5]", got)
	}
	if n, _ := m.Append([]StateEntry{{ID: "a6", RuleID: "new-follower", Actor: "alice.example"}}); n != 0 {
		t.Errorf("a re-announce in a later sync wrote %d, want 0", n)
	}
}

// ⭐ The file keeps only the newest MaxEntries.
func TestAppendKeepsOnlyTheNewestMaxEntries(t *testing.T) {
	m := NewManager(storage.At(t.TempDir()), "ds.example")
	var batch []StateEntry
	for i := 0; i < MaxEntries+7; i++ {
		batch = append(batch, StateEntry{ID: fmt.Sprintf("n%d", i), RuleID: "new-comment"})
	}
	if n, err := m.Append(batch); err != nil || n != MaxEntries+7 {
		t.Fatalf("append: %d, %v", n, err)
	}
	got := ids(t, m)
	if len(got) != MaxEntries || got[0] != "n7" || got[len(got)-1] != fmt.Sprintf("n%d", MaxEntries+6) {
		t.Errorf("file holds %d entries, %s … %s; want %d, n7 … n%d", len(got), got[0], got[len(got)-1], MaxEntries, MaxEntries+6)
	}
}
