// SPDX-License-Identifier: AGPL-3.0-only

package metadata

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// midReadStore runs another writer the first time the index is read, and gives
// it time to finish: the moment between a writer's read and its write.
type midReadStore struct {
	storage.Store
	once  sync.Once
	other func()
	done  chan struct{}
}

func (s *midReadStore) Get(ctx context.Context, key string) ([]byte, error) {
	data, err := s.Store.Get(ctx, key)
	if key == indexKey {
		s.once.Do(func() {
			go func() { defer close(s.done); s.other() }()
			select {
			case <-s.done: // it did not wait for the lock
			case <-time.After(200 * time.Millisecond): // it is waiting, as it should
			}
		})
	}
	return data, err
}

func TestAnAppendBetweenAWritersReadAndItsWriteIsKept(t *testing.T) {
	entry := func(path, title string) *IndexEntry {
		return &IndexEntry{Type: "post", Path: path, Title: title, Published: "2026-01-01T00:00:00Z"}
	}
	for name, c := range map[string]struct {
		write func(storage.Site) error
		want  map[string]string
	}{
		"replace": {
			func(s storage.Site) error { return AppendToPublicIndex(s, entry("a.md", "a, edited")) },
			map[string]string{"a.md": "a, edited", "b.md": "b", "new.md": "new"},
		},
		"append": {
			func(s storage.Site) error { return AppendToPublicIndex(s, entry("c.md", "c")) },
			map[string]string{"a.md": "a", "b.md": "b", "c.md": "c", "new.md": "new"},
		},
		"remove": {
			func(s storage.Site) error { return RemoveIndexEntry(s, "a.md") },
			map[string]string{"b.md": "b", "new.md": "new"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			plain := storage.At(dir)
			for _, p := range []string{"a", "b"} {
				if err := AppendToPublicIndex(plain, entry(p+".md", p)); err != nil {
					t.Fatal(err)
				}
			}
			st := &midReadStore{Store: plain.Store(), done: make(chan struct{})}
			var otherErr error
			st.other = func() { otherErr = AppendToPublicIndex(plain, entry("new.md", "new")) }
			if err := c.write(storage.On(dir, st)); err != nil {
				t.Fatal(err)
			}
			<-st.done
			if otherErr != nil {
				t.Fatal(otherErr)
			}
			got := map[string]string{}
			entries, err := LoadPublicIndex(plain)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				got[e.Path] = e.Title
			}
			if len(got) != len(c.want) || len(entries) != len(c.want) {
				t.Fatalf("index = %v, want %v", got, c.want)
			}
			for p, title := range c.want {
				if got[p] != title {
					t.Errorf("%s = %q, want %q", p, got[p], title)
				}
			}
		})
	}
}
