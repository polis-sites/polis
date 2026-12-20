// SPDX-License-Identifier: AGPL-3.0-only

package dm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/privatepath"
)

// switchableRecipient serves a recipient whose published well-known can be
// swapped mid-test, as a host holding its identity key could.
type switchableRecipient struct {
	mu        sync.Mutex
	wk        map[string]interface{}
	delivered int
	srv       *httptest.Server
}

func newSwitchableRecipient(t *testing.T) *switchableRecipient {
	t.Helper()
	r := &switchableRecipient{wk: recipientWellKnown(t)}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		switch req.URL.Path {
		case "/.well-known/polis":
			_ = json.NewEncoder(w).Encode(r.wk)
		case "/v1/content/dm/actions/deliver":
			r.delivered++
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// swap publishes a new identity and messages key (what a host holding the
// identity key, or an owner starting again, would publish).
func (r *switchableRecipient) swap(t *testing.T) {
	t.Helper()
	wk := recipientWellKnown(t)
	r.mu.Lock()
	r.wk = wk
	r.mu.Unlock()
}

// freshSender drops the key cache, as a new request's sender has none.
func freshSender(s *Sender) *Sender {
	return NewSender(s.PrivateKeyPEM, s.PublicKeySSH, s.Domain, s.Site)
}

func TestAFingerprintIsSixGroupsOfFiveDigitsAndStable(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	fp, err := MessagesKeyFingerprint(key)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\d{5}( \d{5}){5}$`).MatchString(fp) {
		t.Fatalf("fingerprint %q is not six groups of five digits", fp)
	}
	// The published vector (PROTOCOL.md, "Messages-key fingerprint"): another
	// implementation must show the same digits for the same key.
	if fp != allZeroKeyFingerprint {
		t.Errorf("fingerprint of the all-zero key = %q, the spec says %q", fp, allZeroKeyFingerprint)
	}
	other := make([]byte, 32)
	other[31] = 1
	fp2, _ := MessagesKeyFingerprint(base64.StdEncoding.EncodeToString(other))
	if fp2 == fp {
		t.Error("two keys gave one fingerprint")
	}
	if _, err := MessagesKeyFingerprint("not-a-key"); err == nil {
		t.Error("a malformed key should have no fingerprint")
	}
	if NormalizeFingerprint("12345-67890 11111") != "123456789011111" {
		t.Error("normalising keeps only the digits")
	}
}

// allZeroKeyFingerprint is the fingerprint of 32 zero bytes, as PROTOCOL.md
// states it.
const allZeroKeyFingerprint = "83010 54522 95357 99850 79452 46957"

// ⭐ The first send pins the key; a later send to a different key is refused,
// saves nothing, and says it may be an ordinary password change and which
// fingerprints to compare; once the owner accepts the new key's fingerprint,
// sending works again.
func TestASenderPinsTheFirstKeyAndWarnsWhenItChanges(t *testing.T) {
	sender, _ := testSender(t)
	rcpt := newSwitchableRecipient(t)
	peer := ExtractDomainFromURL(rcpt.srv.URL)

	if rk, err := sender.RecipientKeyStatus(rcpt.srv.URL); err != nil || rk.Pin != PinNew {
		t.Fatalf("before any send: %+v, %v (want new)", rk, err)
	}
	if _, err := sender.SendMessage(rcpt.srv.URL, "first", ""); err != nil {
		t.Fatal(err)
	}
	pin, err := LoadPin(sender.Site, peer)
	if err != nil || pin == nil {
		t.Fatalf("no pin after the first send: %v", err)
	}
	first := pin.Fingerprint
	if _, err := freshSender(sender).SendMessage(rcpt.srv.URL, "second, same key", ""); err != nil {
		t.Fatalf("a send to the pinned key: %v", err)
	}

	rcpt.swap(t)
	s2 := freshSender(sender)
	rk, err := s2.RecipientKeyStatus(rcpt.srv.URL)
	if err != nil || rk.Pin != PinChanged || rk.PinnedFingerprint != first || rk.Fingerprint == first {
		t.Fatalf("after the switch: %+v, %v (want changed, pinned %s)", rk, err, first)
	}
	before := rcpt.delivered
	msg, err := s2.SendMessage(rcpt.srv.URL, "third, to a new key", "")
	var changed *KeyChangedError
	if !errors.As(err, &changed) || !errors.Is(err, ErrMessagesKeyChanged) || msg != nil {
		t.Fatalf("send to a changed key: msg %v, err %v (want a KeyChangedError and nothing saved)", msg, err)
	}
	if rcpt.delivered != before {
		t.Error("a refused send was delivered")
	}
	words := err.Error()
	for _, want := range []string{"password", "fingerprint", first, rk.Fingerprint} {
		if !strings.Contains(words, want) {
			t.Errorf("the warning should mention %q: %s", want, words)
		}
	}
	if conv, _ := NewMailbox(sender.Site).ReadConversation(peer, senderDEKs(t, sender)); len(conv) != 2 {
		t.Errorf("stored %d messages, want the 2 sent before the switch", len(conv))
	}

	// Accepting a fingerprint that is not the published key's changes nothing.
	if _, err := s2.AcceptRecipientKey(rcpt.srv.URL, first); !errors.Is(err, ErrFingerprintMismatch) {
		t.Fatalf("accepting the old fingerprint: %v", err)
	}
	p, err := s2.AcceptRecipientKey(rcpt.srv.URL, strings.ReplaceAll(rk.Fingerprint, " ", "-"))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Accepted || p.Fingerprint != rk.Fingerprint || len(p.Replaced) != 1 || p.Replaced[0].Fingerprint != first {
		t.Errorf("accepted pin = %+v", p)
	}
	if _, err := freshSender(sender).SendMessage(rcpt.srv.URL, "fourth, after comparing", ""); err != nil {
		t.Fatalf("a send after accepting: %v", err)
	}
}

// The browser's sealed send goes through the same pin, and refuses a box
// sealed to a key the recipient does not publish now.
func TestABrowserSealedSendIsPinnedToo(t *testing.T) {
	sender, _ := testSender(t)
	rcpt := newSwitchableRecipient(t)
	box := func() SealedBox {
		return SealedBox{Ciphertext: base64.StdEncoding.EncodeToString([]byte("box")), Nonce: base64.StdEncoding.EncodeToString(make([]byte, 24))}
	}
	pub := base64.StdEncoding.EncodeToString(make([]byte, 32))
	rk, err := sender.RecipientKeyStatus(rcpt.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.SendSealed(rcpt.srv.URL, 0, rk.Epoch, pub, pub, box(), box(), ""); !errors.Is(err, ErrRecipientKeyStale) {
		t.Fatalf("a box sealed to a key the recipient does not publish: %v", err)
	}
	if _, err := sender.SendSealed(rcpt.srv.URL, 0, rk.Epoch, pub, rk.Key, box(), box(), ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := LoadPin(sender.Site, rk.Domain); p == nil || p.Key != rk.Key {
		t.Fatalf("the sealed send did not pin the key: %+v", p)
	}

	rcpt.swap(t)
	s2 := freshSender(sender)
	rk2, _ := s2.RecipientKeyStatus(rcpt.srv.URL)
	if _, err := s2.SendSealed(rcpt.srv.URL, 0, rk2.Epoch, pub, rk2.Key, box(), box(), ""); !errors.Is(err, ErrMessagesKeyChanged) {
		t.Fatalf("a sealed send to a changed key: %v", err)
	}
}

// ⛔ The pins are private: under .polis, which is never served.
func TestThePinFileIsNeverServed(t *testing.T) {
	if !privatepath.Denied("/" + pinsKey) {
		t.Fatalf("%s would be served", pinsKey)
	}
}

func TestOwnFingerprintIsTheCurrentEpochsKey(t *testing.T) {
	sender, _ := testSender(t)
	fp, epoch, err := OwnMessagesKeyFingerprint(sender.Site)
	if err != nil {
		t.Fatal(err)
	}
	kr, _ := LoadKeyring(sender.Site)
	cur, _ := kr.CurrentEpoch()
	want, _ := MessagesKeyFingerprint(cur.PublicKeyMessages)
	if fp != want || epoch != cur.ID {
		t.Errorf("own fingerprint %q (epoch %d), want %q (epoch %d)", fp, epoch, want, cur.ID)
	}
}
