// SPDX-License-Identifier: AGPL-3.0-only

package index

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// midRebuildStore appends to the index the first time a rebuild reads it.
type midRebuildStore struct {
	storage.Store
	key   string
	once  sync.Once
	other func()
	done  chan struct{}
}

func (s *midRebuildStore) Get(ctx context.Context, key string) ([]byte, error) {
	data, err := s.Store.Get(ctx, key)
	if key == s.key {
		s.once.Do(func() {
			go func() { defer close(s.done); s.other() }()
			select {
			case <-s.done:
			case <-time.After(200 * time.Millisecond):
			}
		})
	}
	return data, err
}

// A post published while Medic's rebuild is between its read of the index and
// its write of it stays in the index.
func TestAnAppendDuringARebuildIsKept(t *testing.T) {
	dir := seedFourTypes(t)
	write(t, filepath.Join(dir, "content", "pub.polis.core", "index.jsonl"), "")
	plain := storage.At(dir)
	st := &midRebuildStore{Store: plain.Store(), key: IndexKey(plain), done: make(chan struct{})}
	var otherErr error
	st.other = func() {
		otherErr = metadata.AppendToPublicIndex(plain, &metadata.IndexEntry{
			Type: "post", Path: "content/pub.polis.core/post/20260909/late.md", Title: "late", Published: "2026-09-09T00:00:00Z"})
	}
	if _, err := RebuildContentIndex(storage.On(dir, st), []string{EntryTypeTag, EntryTypeAttestation}); err != nil {
		t.Fatal(err)
	}
	<-st.done
	if otherErr != nil {
		t.Fatal(otherErr)
	}
	data, err := plain.Store().Get(context.Background(), IndexKey(plain))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"late.md", `"type":"tag"`, `"type":"attestation"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the index lost %s:\n%s", want, data)
		}
	}
}
