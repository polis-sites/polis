// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// The handover's canonical bytes and signature are pinned by the fixture the DS
// signer tests too, so the Go verifier and the Deno signer cannot drift.
func TestDSKeyHandoverMatchesTheSharedFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "discovery-service", "core", "contract-fixtures", "ds-key-handover.json"))
	if err != nil {
		skipWithoutDS(t)
		t.Fatal(err)
	}
	var fx struct {
		Namespace string `json:"namespace"`
		Fields    struct {
			DS        string `json:"ds"`
			Epoch     int    `json:"epoch"`
			OldKeyID  string `json:"old_key_id"`
			OldKey    string `json:"old_key"`
			NewKeyID  string `json:"new_key_id"`
			NewKey    string `json:"new_key"`
			ValidFrom string `json:"valid_from"`
		} `json:"fields"`
		Canonical     string `json:"canonical"`
		TransitionSig string `json:"transition_sig"`
	}
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	if fx.Namespace != DSKeyHandoverNamespace {
		t.Fatalf("fixture namespace %q, Go %q", fx.Namespace, DSKeyHandoverNamespace)
	}
	f := fx.Fields
	got := string(DSKeyHandoverCanonicalJSON(f.DS, f.Epoch, f.OldKeyID, f.OldKey, f.NewKeyID, f.NewKey, f.ValidFrom))
	if got != fx.Canonical {
		t.Fatalf("canonical bytes drifted:\n got %s\nwant %s", got, fx.Canonical)
	}
	ok, err := signing.VerifySignatureNS([]byte(got), []byte(f.OldKey), fx.TransitionSig, DSKeyHandoverNamespace)
	if err != nil || !ok {
		t.Fatalf("the fixture's handover does not verify under its namespace: %v", err)
	}
	// ⛔ and never as a "file" signature: a handover is not a witness, a signed
	// response, or a site rotation.
	if ok, _ := signing.VerifySignature([]byte(got), []byte(f.OldKey), fx.TransitionSig); ok {
		t.Fatal("a handover signature verified under namespace file")
	}
}

type dsKey struct {
	id   string
	priv []byte
	pub  string
}

func newDSKey(t *testing.T, id string) dsKey {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	return dsKey{id: id, priv: priv, pub: strings.TrimSpace(string(pub))}
}

// rotatingDS is a discovery service that can rotate: it publishes its current
// key and its key history in .well-known/polis, and serves every key it has
// held by id, counting those fetches.
type rotatingDS struct {
	*httptest.Server
	mu        sync.Mutex
	keys      []dsKey
	history   DSKeyHistory
	byID      atomic.Int64
	noByID    atomic.Bool
	noHistory atomic.Bool
}

func newRotatingDS(t *testing.T, genesis dsKey) *rotatingDS {
	t.Helper()
	d := &rotatingDS{keys: []dsKey{genesis}}
	d.history = DSKeyHistory{Current: DSKeyHistoryEntry{Epoch: 0, KeyID: genesis.id, Key: genesis.pub, ValidFrom: "2026-02-01T00:00:00.000Z"}, History: []DSKeyHistoryEntry{}}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		cur := d.keys[len(d.keys)-1]
		switch r.URL.Path {
		case "/.well-known/polis":
			doc := map[string]interface{}{"public_key": cur.pub, "key_id": cur.id, "signing_algorithm": "ed25519-ssh"}
			if !d.noHistory.Load() {
				doc["public_key_history"] = d.history
			}
			json.NewEncoder(w).Encode(doc)
		case "/v1/sites/public-key":
			d.byID.Add(1)
			if d.noByID.Load() {
				http.Error(w, "rate limited", http.StatusTooManyRequests)
				return
			}
			for _, k := range d.keys {
				if k.id == r.URL.Query().Get("key_id") {
					json.NewEncoder(w).Encode(map[string]string{"public_key": k.pub, "key_id": k.id})
					return
				}
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(d.Close)
	return d
}

// rotate hands over from the current key to next: the outgoing key signs the
// handover, exactly as the DS does before the new key is installed.
func (d *rotatingDS) rotate(t *testing.T, next dsKey, validFrom string) {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	prev := d.keys[len(d.keys)-1]
	head := d.history.Current
	msg := DSKeyHandoverCanonicalJSON(d.URL, head.Epoch+1, prev.id, prev.pub, next.id, next.pub, validFrom)
	sig, err := signing.SignContentNS(msg, prev.priv, DSKeyHandoverNamespace)
	if err != nil {
		t.Fatal(err)
	}
	head.ValidUntil = validFrom
	d.history.History = append(d.history.History, head)
	d.history.Current = DSKeyHistoryEntry{Epoch: head.Epoch + 1, KeyID: next.id, Key: next.pub, ValidFrom: validFrom, TransitionSig: &sig}
	d.keys = append(d.keys, next)
}

func (d *rotatingDS) witness(t *testing.T, k dsKey, url string) Witness {
	t.Helper()
	w := Witness{
		Action: WitnessActionContent, Type: "pub.polis.post", URL: url, Version: "sha256:aa",
		Author: "alice.example", Actor: "alice.example", PublicKey: "ssh-ed25519 AAAA",
		DS: d.URL, DSKeyID: k.id, WitnessedAt: "2026-09-13T12:00:00.123Z",
	}
	canonical, err := w.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if w.Signature, err = signing.SignContent(canonical, k.priv); err != nil {
		t.Fatal(err)
	}
	return w
}

// ⭐ Across a DS rotation, a witness made under the retired key resolves
// through the DS's signed history — with no fetch by id at all, so even a DS
// refusing its key endpoint cannot stop it — and a witness under the new key
// verifies too.
func TestAWitnessUnderARetiredDSKeyResolvesThroughTheDSKeyHistory(t *testing.T) {
	a, b := newDSKey(t, "ds-2026-02"), newDSKey(t, "ds-2027-01")
	ds := newRotatingDS(t, a)
	old := ds.witness(t, a, "https://alice.example/content/pub.polis.core/post/one.md")
	ds.rotate(t, b, "2027-01-15T12:00:00.000Z")
	fresh := ds.witness(t, b, "https://alice.example/content/pub.polis.core/post/two.md")
	ds.noByID.Store(true)

	keys := NewDSKeys(ds.Client(), "")
	h, err := keys.History(ds.URL)
	if err != nil {
		t.Fatalf("the history does not verify: %v", err)
	}
	if e, ok := h.Lookup(a.id); !ok || e.ValidUntil != "2027-01-15T12:00:00.000Z" {
		t.Fatalf("the retired key's entry: %+v", e)
	}
	for _, w := range []Witness{old, fresh} {
		key, err := keys.Key(ds.URL, w.DSKeyID)
		if err != nil {
			t.Fatalf("key %s: %v", w.DSKeyID, err)
		}
		if err := w.VerifySignature(key); err != nil {
			t.Fatalf("witness under %s: %v", w.DSKeyID, err)
		}
	}
	if n := ds.byID.Load(); n != 0 {
		t.Errorf("%d fetches by id; the history should answer both", n)
	}
	// The retired key does not verify the new key's witness.
	if err := fresh.VerifySignature(a.pub); err == nil {
		t.Error("the retired key verified a witness the new key made")
	}
}

// A history whose handover does not verify is not used: the key comes from the
// fetch by id, as before the history existed, and History says why.
func TestAForgedDSKeyHistoryIsNotUsed(t *testing.T) {
	a, b, evil := newDSKey(t, "ds-a"), newDSKey(t, "ds-b"), newDSKey(t, "ds-evil")
	ds := newRotatingDS(t, a)
	ds.rotate(t, b, "2027-01-15T12:00:00.000Z")
	// A history entry substituted for the retired key, which its successor's
	// handover does not cover.
	ds.mu.Lock()
	ds.history.History[0].Key = evil.pub
	ds.mu.Unlock()

	keys := NewDSKeys(ds.Client(), "")
	if _, err := keys.History(ds.URL); err == nil {
		t.Fatal("a forged history verified")
	}
	key, err := keys.Key(ds.URL, "ds-a")
	if err != nil {
		t.Fatal(err)
	}
	if !sameDSKey(key, a.pub) {
		t.Error("the key came from the forged history, not the DS's fetch by id")
	}
	if ds.byID.Load() != 1 {
		t.Errorf("%d fetches by id, want 1", ds.byID.Load())
	}
}

// A history whose head is not the key the DS publishes (a DS rotated without a
// handover) is not used either.
func TestADSKeyHistoryWhoseHeadIsNotThePublishedKeyIsNotUsed(t *testing.T) {
	a, b := newDSKey(t, "ds-a"), newDSKey(t, "ds-b")
	ds := newRotatingDS(t, a)
	ds.mu.Lock()
	ds.keys = append(ds.keys, b) // rotated, no handover
	ds.mu.Unlock()
	if _, err := NewDSKeys(ds.Client(), "").History(ds.URL); err == nil {
		t.Fatal("a history naming a key the DS no longer publishes verified")
	}
}

// ⛔ An existing witness still verifies: a DS that publishes no history (every
// DS before this) resolves keys by id exactly as before.
func TestAWitnessFromADSWithNoHistoryStillVerifies(t *testing.T) {
	a := newDSKey(t, "ds-2026-02")
	ds := newRotatingDS(t, a)
	ds.noHistory.Store(true)
	w := ds.witness(t, a, "https://alice.example/content/pub.polis.core/post/one.md")
	keys := NewDSKeys(ds.Client(), "")
	if _, err := keys.History(ds.URL); err != ErrNoDSKeyHistory {
		t.Fatalf("History = %v, want ErrNoDSKeyHistory", err)
	}
	key, err := keys.Key(ds.URL, a.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.VerifySignature(key); err != nil {
		t.Fatal(err)
	}
	if ds.byID.Load() != 1 {
		t.Errorf("%d fetches by id, want 1", ds.byID.Load())
	}
}

// liveWitness is a real content witness ds.polis.pub signed under ds-2026-02
// (why.polis.pub's, 2026-09-16), and liveDSKey the key ds.polis.pub publishes
// under that id, in the raw base64 form it publishes.
const (
	liveWitness = `{"action": "content-registration", "type": "pub.polis.attestation", "url": "https://why.polis.pub/content/pub.polis.core/attestation/20260916T030801Z-e11d9e2de544e712.json", "version": "sha256:e11d9e2de544e71205522ed8868464e165d3e1ca191d43cb548f58c362928f03", "author": "why.polis.pub", "actor": "why.polis.pub", "public_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKRqy9/pt0s/VduI/4FPZn3bWDAxxwD9gWATiHTnB2e4 polis-local", "ds": "https://ds.polis.pub", "ds_key_id": "ds-2026-02", "witnessed_at": "2026-09-16T03:08:01.607Z", "signature": "-----BEGIN SSH SIGNATURE-----\nU1NIU0lHAAAAAQAAADMAAAALc3NoLWVkMjU1MTkAAAAgqohN5YV1JQfws1/uqPaIt80Kv8\nrmj//Icks+A4TAxeEAAAAEZmlsZQAAAAAAAAAGc2hhNTEyAAAAUwAAAAtzc2gtZWQyNTUx\nOQAAAECAT6hVrLDdWzMeZdOYa61UYkes4oIyZIYaz816t4YLrULnHaa6uH5O1xdNBUFkdC\nvoduoIqIUXz1vT/TaNmzwC\n-----END SSH SIGNATURE-----"}`
	liveDSKey   = "qohN5YV1JQfws1/uqPaIt80Kv8rmj//Icks+A4TAxeE="
)

// ⛔ A witness already carried on the network still verifies once its DS
// publishes a history: ds.polis.pub's first history is a genesis entry for the
// key it runs, in the form it publishes it, and the witness resolves through it.
func TestALiveWitnessVerifiesThroughAGenesisOnlyDSKeyHistory(t *testing.T) {
	var w Witness
	if err := json.Unmarshal([]byte(liveWitness), &w); err != nil {
		t.Fatal(err)
	}
	var byID atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/polis" {
			byID.Add(1)
			http.Error(rw, "rate limited", http.StatusTooManyRequests)
			return
		}
		json.NewEncoder(rw).Encode(map[string]interface{}{
			"public_key": liveDSKey, "key_id": "ds-2026-02", "signing_algorithm": "ed25519-ssh",
			"public_key_history": DSKeyHistory{
				Current: DSKeyHistoryEntry{Epoch: 0, KeyID: "ds-2026-02", Key: liveDSKey, ValidFrom: "2026-02-20T00:00:00.000Z"},
				History: []DSKeyHistoryEntry{},
			},
		})
	}))
	defer srv.Close()
	keys := NewDSKeys(srv.Client(), "")
	key, err := keys.Key(srv.URL, w.DSKeyID)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.VerifySignature(key); err != nil {
		t.Fatalf("the live witness no longer verifies: %v", err)
	}
	if byID.Load() != 0 {
		t.Errorf("%d fetches by id; the genesis entry should answer", byID.Load())
	}
}
