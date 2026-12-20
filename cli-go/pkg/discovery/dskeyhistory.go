// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// DSKeyHandoverNamespace is the SSHSIG namespace a discovery service signs a
// handover from one of its keys to the next under.
//
// ⛔ A new signed format takes its own namespace. Every older polis signature is
// namespace "file"; a handover signature can never verify as one of those, nor
// one of those as a handover.
const DSKeyHandoverNamespace = "pub.polis.ds.key-handover"

// DSKeyHandoverAction is the `action` member of a handover's signed message.
const DSKeyHandoverAction = "ds-key-handover"

// DSKeyHistoryEntry is one key in a discovery service's published history.
type DSKeyHistoryEntry struct {
	Epoch      int    `json:"epoch"`
	KeyID      string `json:"key_id"`
	Key        string `json:"key"`
	ValidFrom  string `json:"valid_from"`
	ValidUntil string `json:"valid_until,omitempty"`
	// TransitionSig is the predecessor key's signature over the handover; nil on
	// genesis.
	TransitionSig *string `json:"transition_sig"`
}

// DSKeyHistory is `public_key_history` in a discovery service's
// .well-known/polis: the current key and every key before it, oldest first.
type DSKeyHistory struct {
	Current DSKeyHistoryEntry   `json:"current"`
	History []DSKeyHistoryEntry `json:"history"`
}

// Entries is the chain oldest first, current last.
func (h DSKeyHistory) Entries() []DSKeyHistoryEntry {
	out := append([]DSKeyHistoryEntry{}, h.History...)
	return append(out, h.Current)
}

// DSKeyHandoverCanonicalJSON is the exact bytes a handover signature covers:
// sorted keys, no whitespace, no HTML escaping. ds is the discovery service's
// base URL; a trailing slash is dropped. It must match the DS signer
// (handoverCanonicalJSON), pinned by the shared contract fixture.
func DSKeyHandoverCanonicalJSON(ds string, epoch int, oldKeyID, oldKey, newKeyID, newKey, validFrom string) []byte {
	return []byte(BuildCanonicalJSON(map[string]interface{}{
		"action":     DSKeyHandoverAction,
		"ds":         strings.TrimRight(ds, "/"),
		"epoch":      epoch,
		"new_key":    newKey,
		"new_key_id": newKeyID,
		"old_key":    oldKey,
		"old_key_id": oldKeyID,
		"valid_from": validFrom,
	}))
}

// sameDSKey reports whether two keys (OpenSSH, any comment, or raw base64) are
// the same Ed25519 key.
func sameDSKey(a, b string) bool {
	ka, errA := ensureSSHFormat(a)
	kb, errB := ensureSSHFormat(b)
	if errA != nil || errB != nil {
		return false
	}
	fa, fb := strings.Fields(ka), strings.Fields(kb)
	return len(fa) >= 2 && len(fb) >= 2 && fa[0] == fb[0] && fa[1] == fb[1]
}

// Verify walks the chain as published by ds, whose .well-known/polis names
// publishedKeyID and publishedKey as current. It returns the first problem, or
// nil when every handover verifies: genesis is epoch 0 with a null signature;
// epochs count up by one; no key id repeats; each entry's valid_until is the
// next entry's valid_from; each later entry's handover verifies against its
// predecessor under DSKeyHandoverNamespace; and the head is the published key.
//
// The validity windows are the DS's own claim, inside its handover signatures.
// Nothing here resolves a key by date: a signature names its key id.
func (h DSKeyHistory) Verify(ds, publishedKeyID, publishedKey string) error {
	entries := h.Entries()
	seen := map[string]bool{}
	for i, e := range entries {
		if e.Epoch != i {
			return fmt.Errorf("entry %d has epoch %d", i, e.Epoch)
		}
		if e.KeyID == "" || e.Key == "" {
			return fmt.Errorf("entry %d names no key id or no key", i)
		}
		if seen[e.KeyID] {
			return fmt.Errorf("key id %q appears twice", e.KeyID)
		}
		seen[e.KeyID] = true
		if i == 0 {
			if e.TransitionSig != nil {
				return fmt.Errorf("genesis carries a transition_sig")
			}
			continue
		}
		prev := entries[i-1]
		if prev.ValidUntil != e.ValidFrom {
			return fmt.Errorf("entry %d's valid_until is not entry %d's valid_from", i-1, i)
		}
		if e.TransitionSig == nil || *e.TransitionSig == "" {
			return fmt.Errorf("entry %d (%s) has no handover signature", i, e.KeyID)
		}
		prevKey, err := ensureSSHFormat(prev.Key)
		if err != nil {
			return fmt.Errorf("entry %d's key: %w", i-1, err)
		}
		msg := DSKeyHandoverCanonicalJSON(ds, e.Epoch, prev.KeyID, prev.Key, e.KeyID, e.Key, e.ValidFrom)
		ok, err := signing.VerifySignatureNS(msg, []byte(prevKey), *e.TransitionSig, DSKeyHandoverNamespace)
		if err != nil || !ok {
			return fmt.Errorf("the handover to %s does not verify against %s", e.KeyID, prev.KeyID)
		}
	}
	if h.Current.KeyID != publishedKeyID || !sameDSKey(h.Current.Key, publishedKey) {
		return fmt.Errorf("the history's current key (%s) is not the key the DS publishes (%s)", h.Current.KeyID, publishedKeyID)
	}
	return nil
}

// Lookup returns the key the chain names under keyID.
func (h DSKeyHistory) Lookup(keyID string) (DSKeyHistoryEntry, bool) {
	for _, e := range h.Entries() {
		if e.KeyID == keyID {
			return e, true
		}
	}
	return DSKeyHistoryEntry{}, false
}

// ErrNoDSKeyHistory means the discovery service publishes no key history: a DS
// from before the history existed. Keys are then fetched by id, as before.
var ErrNoDSKeyHistory = fmt.Errorf("the discovery service publishes no key history")

// FetchDSKeyHistory reads ds's .well-known/polis and returns its published key
// history, verified. ErrNoDSKeyHistory when it publishes none; any other error
// when it publishes one that does not verify.
func FetchDSKeyHistory(hc *http.Client, ds, requestID string) (*DSKeyHistory, error) {
	return fetchDSKeyHistory(hc, ds, requestID, "")
}

// fetchDSKeyHistory is FetchDSKeyHistory naming the caller's role in the
// User-Agent (UserAgent).
func fetchDSKeyHistory(hc *http.Client, ds, requestID, role string) (*DSKeyHistory, error) {
	if hc == nil {
		hc = &http.Client{}
	}
	ds = strings.TrimRight(ds, "/")
	req, err := NewRequestAs(context.Background(), role, http.MethodGet, ds+"/.well-known/polis", nil)
	if err != nil {
		return nil, err
	}
	if requestID != "" {
		req.Header.Set("X-Request-Id", requestID)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoDSKeyHistory
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s/.well-known/polis", resp.StatusCode, ds)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil, err
	}
	var doc struct {
		PublicKey string        `json:"public_key"`
		KeyID     string        `json:"key_id"`
		History   *DSKeyHistory `json:"public_key_history"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("%s/.well-known/polis: %w", ds, err)
	}
	if doc.History == nil {
		return nil, ErrNoDSKeyHistory
	}
	if err := doc.History.Verify(ds, doc.KeyID, doc.PublicKey); err != nil {
		return nil, fmt.Errorf("%s's key history does not verify: %w", ds, err)
	}
	return doc.History, nil
}
