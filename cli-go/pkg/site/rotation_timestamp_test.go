// SPDX-License-Identifier: AGPL-3.0-only

package site

import (
	"context"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// A rotation's valid_from is the next whole second after now and after the
// chain's last timestamp, waited for, so no key is ever given a zero-width
// window and nothing signed before the rotation began claims a time the old
// key's window no longer holds.

func driveRotationClock(t *testing.T, now time.Time) *time.Duration {
	t.Helper()
	var slept time.Duration
	prevNow, prevSleep := rotationNow, rotationSleep
	rotationNow = func() time.Time { return now }
	rotationSleep = func(d time.Duration) { slept += d }
	t.Cleanup(func() { rotationNow, rotationSleep = prevNow, prevSleep })
	return &slept
}

func TestRotationTimestampIsTheNextWholeSecondWaitedFor(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 300_000_000, time.UTC)
	cases := []struct {
		name, last, want string
		wait             time.Duration
	}{
		{"no chain", "", "2026-12-18T10:00:01Z", 700 * time.Millisecond},
		{"genesis in this same second", "2026-12-18T10:00:00Z", "2026-12-18T10:00:01Z", 700 * time.Millisecond},
		{"the last rotation a second ahead of this clock", "2026-12-18T10:00:01Z", "2026-12-18T10:00:02Z", 1700 * time.Millisecond},
		{"the last rotation far ahead: stamped after it, no long wait", "2026-12-18T11:00:00Z", "2026-12-18T11:00:01Z", 0},
		{"an earlier rotation", "2026-01-01T00:00:00Z", "2026-12-18T10:00:01Z", 700 * time.Millisecond},
	}
	for _, c := range cases {
		slept := driveRotationClock(t, now)
		var chain *KeyHistoryBlock
		if c.last != "" {
			chain = &KeyHistoryBlock{Current: KeyHistoryEntry{ValidFrom: c.last}}
		}
		if got := RotationTimestamp(chain); got != c.want || *slept != c.wait {
			t.Errorf("%s: got %s after %v, want %s after %v", c.name, got, *slept, c.want, c.wait)
		}
	}
}

// Real rotations, back to back, as fast as the machine allows: genesis and two
// rotations never share a second.
func TestBackToBackRotationsNeverMakeAZeroWidthWindow(t *testing.T) {
	dir := t.TempDir()
	s := storage.At(dir)
	if _, err := Init(s, InitOptions{BaseURL: "https://alice.polis.pub", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		keys, err := PrepareRotation(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompleteRotation(context.Background(), s, keys, RotationOptions{SigningDomain: "alice.polis.pub"}); err != nil {
			t.Fatal(err)
		}
	}
	chain, err := LoadKeyHistory(s)
	if err != nil || chain == nil {
		t.Fatal(err)
	}
	if err := VerifyChain(chain, "alice.polis.pub"); err != nil {
		t.Fatal(err)
	}
	if zw := ZeroWidthWindows(chain); len(zw) != 0 {
		t.Fatalf("back-to-back rotations left a zero-width window: %+v", zw)
	}
	for _, e := range chain.History {
		if !(e.ValidFrom < e.ValidUntil) {
			t.Errorf("epoch %d: valid_from %s is not before valid_until %s", e.Epoch, e.ValidFrom, e.ValidUntil)
		}
	}
}

// The boundary rule: a claim equal to a retired entry's valid_until names that
// entry as well as the one the walk lands on, and a zero-width window is
// reachable only that way.
func TestRetiredEntriesForIncludesTheBoundary(t *testing.T) {
	chain := &KeyHistoryBlock{
		History: []KeyHistoryEntry{
			{Epoch: 0, Key: "k0", ValidFrom: "2026-01-01T00:00:00Z", ValidUntil: "2026-01-01T00:00:00Z"},
			{Epoch: 1, Key: "k1", ValidFrom: "2026-01-01T00:00:00Z", ValidUntil: "2026-06-01T00:00:00Z"},
		},
		Current: KeyHistoryEntry{Epoch: 2, Key: "k2", ValidFrom: "2026-06-01T00:00:00Z"},
	}
	epochs := func(claim string) []int {
		var out []int
		for _, e := range RetiredEntriesFor(chain, claim) {
			out = append(out, e.Epoch)
		}
		return out
	}
	if got := epochs("2026-01-01T00:00:00Z"); len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Errorf("the zero-width second must name epoch 1 (landed) then epoch 0 (boundary), got %v", got)
	}
	if got := epochs("2026-06-01T00:00:00Z"); len(got) != 1 || got[0] != 1 {
		t.Errorf("the rotation's own second must name the retired epoch 1, got %v", got)
	}
	if got := epochs("2026-06-01T00:00:01Z"); len(got) != 0 {
		t.Errorf("a second after the boundary names no retired key, got %v", got)
	}
	if got := ZeroWidthWindows(chain); len(got) != 1 || got[0].Epoch != 0 {
		t.Errorf("ZeroWidthWindows must find epoch 0, got %+v", got)
	}
}
