// SPDX-License-Identifier: AGPL-3.0-only

package dm

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/atomicfile"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// ⭐ A SENDER PINS EACH RECIPIENT'S MESSAGES KEY ON FIRST USE.
//
// A recipient's messages key is read from its .well-known/polis and checked
// against the identity key published beside it, so anyone who holds that
// identity key (on a hosted service, the operator) can publish a messages key
// of its own. The pin is what makes such a switch visible: the first key a
// site seals a message to is stored here, and a later send to a different key
// is refused until the owner accepts it (ideally after comparing fingerprints
// with the recipient by some other route).
//
// ⚠️ A changed key is usually not an attack: a site gets a new messages key when
// its owner first sets a messages password, or starts again with a new one. So
// the refusal is a question to the owner, never a verdict, and the words that
// reach a person say so.
//
// ⛔ The pins are the owner's private data, kept under .polis (never served:
// the private-name denial covers every .polis path). Nothing here is signed,
// and no signed format changes: the fingerprint is a display of a published
// key, computed by whoever shows it.

// pinsKey is the pin file, inside the DM tree.
const pinsKey = DMDirKey + "/pins.json"

// fingerprintDomain separates the fingerprint hash from every other use of
// SHA-256 over a messages key.
const fingerprintDomain = "pub.polis.messages-key-fingerprint.v1\n"

// MessagesKeyFingerprint is a messages key's fingerprint: 30 decimal digits in
// six groups of five, short enough to read aloud and compare by eye.
//
// It is SHA-256 over fingerprintDomain followed by the raw 32-byte key; the
// first 30 bytes of the digest, as six 5-byte big-endian numbers, each reduced
// modulo 100000 and written as five digits. (About 99 bits: finding a second
// key with the same fingerprint is out of reach.)
func MessagesKeyFingerprint(keyB64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil || len(raw) != 32 {
		return "", fmt.Errorf("a messages key is 32 bytes of base64")
	}
	h := sha256.New()
	h.Write([]byte(fingerprintDomain))
	h.Write(raw)
	sum := h.Sum(nil)
	groups := make([]string, 6)
	for i := range groups {
		var b [8]byte
		copy(b[3:], sum[i*5:i*5+5])
		groups[i] = fmt.Sprintf("%05d", binary.BigEndian.Uint64(b[:])%100000)
	}
	return strings.Join(groups, " "), nil
}

// NormalizeFingerprint keeps only a fingerprint's digits, so one typed with
// other spacing, or pasted with dashes, compares equal.
func NormalizeFingerprint(fp string) string {
	var b strings.Builder
	for _, r := range fp {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Pin is the messages key this site seals to for one recipient.
type Pin struct {
	Key         string `json:"key"`   // base64 X25519 public key
	Epoch       int    `json:"epoch"` // the recipient's epoch it was published under
	Fingerprint string `json:"fingerprint"`
	PinnedAt    string `json:"pinned_at"`
	// Accepted is true when the owner accepted this key in place of an
	// earlier one (false: it was the first key this site used).
	Accepted bool `json:"accepted,omitempty"`
	// Replaced is every key pinned before this one, oldest first.
	Replaced []ReplacedPin `json:"replaced,omitempty"`
}

// ReplacedPin is a key the owner accepted a newer one in place of.
type ReplacedPin struct {
	Key         string `json:"key"`
	Epoch       int    `json:"epoch"`
	Fingerprint string `json:"fingerprint"`
	ReplacedAt  string `json:"replaced_at"`
}

type pinFile struct {
	SchemaVersion int            `json:"schema_version"`
	Generator     string         `json:"generator,omitempty"`
	Pins          map[string]Pin `json:"pins"`
}

// PinState is how a recipient's published key compares with its pin.
type PinState string

const (
	PinNew     PinState = "new"     // no key pinned yet: the next send pins this one
	PinSame    PinState = "same"    // the published key is the pinned one
	PinChanged PinState = "changed" // the published key differs from the pinned one
)

// KeyChangedError is a send refused because the recipient's published
// messages key is not the one this site pinned. Its words are for a person
// and name both fingerprints.
type KeyChangedError struct {
	Site               string
	PinnedFingerprint  string
	CurrentFingerprint string
}

// ErrMessagesKeyChanged is what a KeyChangedError matches with errors.Is.
var ErrMessagesKeyChanged = errors.New("the recipient's messages key has changed")

func (e *KeyChangedError) Error() string {
	return e.Site + "'s messages key has changed since you last wrote, so the message wasn't sent. " +
		"That usually means they set a messages password or started again with a new one, " +
		"but it could also mean someone else put in a key of their own. Ask " + e.Site +
		" by another route (in person, by phone, an app you trust) to read you their key's fingerprint; if it is " +
		e.CurrentFingerprint + ", accept the new key and send again. The key you wrote to before was " +
		e.PinnedFingerprint + "."
}

func (e *KeyChangedError) Is(target error) bool { return target == ErrMessagesKeyChanged }

func pinLock(site storage.Site) func() { return lockDMDir(site.ID() + "|" + pinsKey) }

func loadPins(site storage.Site) (*pinFile, error) {
	pf := &pinFile{SchemaVersion: 1, Pins: map[string]Pin{}}
	data, err := site.Store().Get(context.Background(), pinsKey)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return pf, nil
		}
		return nil, fmt.Errorf("read pins: %w", err)
	}
	if err := json.Unmarshal(data, pf); err != nil {
		return nil, fmt.Errorf("parse pins.json: %w", err)
	}
	if pf.Pins == nil {
		pf.Pins = map[string]Pin{}
	}
	return pf, nil
}

func savePins(site storage.Site, pf *pinFile) error {
	pf.SchemaVersion = 1
	pf.Generator = GetGenerator()
	data, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal pins: %w", err)
	}
	if err := atomicfile.Write(context.Background(), site, pinsKey, data, 0600); err != nil {
		return fmt.Errorf("write pins.json: %w", err)
	}
	return nil
}

// LoadPin returns the key pinned for a recipient domain, if any.
func LoadPin(site storage.Site, domain string) (*Pin, error) {
	pf, err := loadPins(site)
	if err != nil {
		return nil, err
	}
	p, ok := pf.Pins[strings.ToLower(domain)]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

// usePin is the check every send makes before sealing to keyB64: it pins the
// key on first use, passes when it is the pinned one, and refuses with a
// KeyChangedError when it is not.
func usePin(site storage.Site, domain, keyB64 string, epoch int) error {
	domain = strings.ToLower(domain)
	fp, err := MessagesKeyFingerprint(keyB64)
	if err != nil {
		return err
	}
	unlock := pinLock(site)
	defer unlock()
	pf, err := loadPins(site)
	if err != nil {
		return err
	}
	if p, ok := pf.Pins[domain]; ok {
		if p.Key == keyB64 {
			return nil
		}
		return &KeyChangedError{Site: domain, PinnedFingerprint: p.Fingerprint, CurrentFingerprint: fp}
	}
	pf.Pins[domain] = Pin{Key: keyB64, Epoch: epoch, Fingerprint: fp, PinnedAt: time.Now().UTC().Format(time.RFC3339)}
	return savePins(site, pf)
}

// acceptPin puts keyB64 in place of the recipient's pinned key, keeping the
// old one in Replaced. With no pin yet it pins keyB64 as accepted.
func acceptPin(site storage.Site, domain, keyB64 string, epoch int) (Pin, error) {
	domain = strings.ToLower(domain)
	fp, err := MessagesKeyFingerprint(keyB64)
	if err != nil {
		return Pin{}, err
	}
	unlock := pinLock(site)
	defer unlock()
	pf, err := loadPins(site)
	if err != nil {
		return Pin{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	old, had := pf.Pins[domain]
	if had && old.Key == keyB64 {
		return old, nil
	}
	p := Pin{Key: keyB64, Epoch: epoch, Fingerprint: fp, PinnedAt: now, Accepted: true}
	if had {
		p.Replaced = append(append([]ReplacedPin(nil), old.Replaced...),
			ReplacedPin{Key: old.Key, Epoch: old.Epoch, Fingerprint: old.Fingerprint, ReplacedAt: now})
	}
	pf.Pins[domain] = p
	if err := savePins(site, pf); err != nil {
		return Pin{}, err
	}
	return p, nil
}

// RecipientKey is a recipient's published messages key as this site sees it:
// the verified key, its fingerprint, and how it compares with the pin.
type RecipientKey struct {
	Domain            string
	Key               string // base64 X25519
	Epoch             int
	Fingerprint       string
	Pin               PinState
	PinnedFingerprint string // the pinned key's, when Pin is PinChanged
}

// RecipientKeyStatus fetches and verifies a recipient's messages key and says
// how it compares with the pin. It reads and pins nothing.
func (s *Sender) RecipientKeyStatus(recipientURL string) (RecipientKey, error) {
	domain := extractDomain(recipientURL)
	_, pk, epoch, err := s.fetchRecipientKey(recipientURL)
	if err != nil {
		return RecipientKey{}, err
	}
	keyB64 := base64.StdEncoding.EncodeToString(pk[:])
	fp, err := MessagesKeyFingerprint(keyB64)
	if err != nil {
		return RecipientKey{}, err
	}
	rk := RecipientKey{Domain: domain, Key: keyB64, Epoch: epoch, Fingerprint: fp, Pin: PinNew}
	p, err := LoadPin(s.Site, domain)
	if err != nil {
		return RecipientKey{}, err
	}
	switch {
	case p == nil:
	case p.Key == keyB64:
		rk.Pin = PinSame
	default:
		rk.Pin = PinChanged
		rk.PinnedFingerprint = p.Fingerprint
	}
	return rk, nil
}

// ErrFingerprintMismatch is an acceptance refused because the recipient's
// published key is not the one whose fingerprint the owner accepted.
var ErrFingerprintMismatch = errors.New("the recipient's messages key is not the one with that fingerprint")

// AcceptRecipientKey pins the recipient's currently published messages key in
// place of the earlier one, but only if its fingerprint is the one the owner
// names: what is accepted is exactly the key that was compared, never
// whatever is published by the time the request arrives.
func (s *Sender) AcceptRecipientKey(recipientURL, fingerprint string) (Pin, error) {
	rk, err := s.RecipientKeyStatus(recipientURL)
	if err != nil {
		return Pin{}, err
	}
	if NormalizeFingerprint(fingerprint) == "" || NormalizeFingerprint(fingerprint) != NormalizeFingerprint(rk.Fingerprint) {
		return Pin{}, ErrFingerprintMismatch
	}
	p, err := acceptPin(s.Site, rk.Domain, rk.Key, rk.Epoch)
	if err != nil {
		return Pin{}, err
	}
	s.Logger.Event("pub.polis.dm.key_accepted", map[string]any{
		"recipient_domain": rk.Domain, "recipient_epoch": rk.Epoch, "replaced": len(p.Replaced)})
	return p, nil
}

// OwnMessagesKeyFingerprint is the fingerprint of this site's own current
// messages key, the one a correspondent compares with.
func OwnMessagesKeyFingerprint(site storage.Site) (string, int, error) {
	kr, err := LoadKeyring(site)
	if err != nil {
		return "", 0, err
	}
	cur, err := kr.CurrentEpoch()
	if err != nil {
		return "", 0, err
	}
	fp, err := MessagesKeyFingerprint(cur.PublicKeyMessages)
	return fp, cur.ID, err
}
