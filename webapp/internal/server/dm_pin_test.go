// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/dm"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// pinRecipient is a recipient site that publishes a signed messages key and
// accepts deliveries; rekey publishes a different one, as a host holding its
// identity key (or an owner starting again) would.
type pinRecipient struct {
	mu        sync.Mutex
	wk        map[string]any
	delivered int
	srv       *httptest.Server
}

func newPinRecipient(t *testing.T) *pinRecipient {
	t.Helper()
	r := &pinRecipient{}
	r.rekey(t)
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

func (r *pinRecipient) rekey(t *testing.T) {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	kr := &dm.Keyring{}
	if _, err := kr.AddBootstrapEpoch(); err != nil {
		t.Fatal(err)
	}
	block, err := dm.BuildMessagesKeyBlock(kr, priv)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.wk = map[string]any{"public_key": string(pub), "public_key_messages": block}
	r.mu.Unlock()
}

// ensureKeyring gives the test site a messages keyring if it has none.
func ensureKeyring(t *testing.T, s *Server) {
	t.Helper()
	if _, err := dm.LoadKeyring(s.Site()); err == nil {
		return
	}
	kr := &dm.Keyring{}
	if _, err := kr.AddBootstrapEpoch(); err != nil {
		t.Fatal(err)
	}
	if err := kr.Save(s.Site()); err != nil {
		t.Fatal(err)
	}
}

func sealedBody(recipientURL string, epoch int, key string) string {
	box := func() map[string]string {
		return map[string]string{"ciphertext": base64.StdEncoding.EncodeToString([]byte("box")), "nonce": base64.StdEncoding.EncodeToString(make([]byte, 24))}
	}
	b, _ := json.Marshal(map[string]any{
		"recipient_url": recipientURL, "sender_epoch": 0, "recipient_epoch": epoch,
		"box_pub": base64.StdEncoding.EncodeToString(make([]byte, 32)), "recipient_key": key,
		"delivery": box(), "sent": box(),
	})
	return string(b)
}

func errorOf(out map[string]any) map[string]any {
	e, _ := out["error"].(map[string]any)
	return e
}

// ⭐ Through /v1, as the owner's app does it: the recipient's key and both
// fingerprints are shown before anything is pinned; the first send pins it;
// once the recipient publishes another key, both sends (the browser-sealed
// and the site-sealed) are refused with messages_key_changed, naming both
// fingerprints and saying it may be a password change; accepting the new
// key's fingerprint lets sending carry on.
func TestASendToAChangedMessagesKeyIsRefusedUntilTheOwnerAcceptsIt(t *testing.T) {
	s, h := queryRoutes(t)
	ensureKeyring(t, s)
	owner := mint(t, s)
	rcpt := newPinRecipient(t)
	q := "/v1/messages/recipient-key?recipient_url=" + rcpt.srv.URL

	code, out := apiCall(t, h, "GET", q, owner, "")
	if code != 200 || out["pin"] != "new" || out["fingerprint"] == "" || out["own_fingerprint"] == "" {
		t.Fatalf("recipient-key before any send = %d %v", code, out)
	}
	first, _ := out["fingerprint"].(string)
	key, _ := out["public_key_messages"].(string)
	epoch := int(out["recipient_epoch"].(float64))

	if code, out := apiCall(t, h, "POST", "/v1/messages/send-sealed", owner, sealedBody(rcpt.srv.URL, epoch, key)); code != 200 {
		t.Fatalf("first sealed send = %d %v", code, out)
	}
	if _, out := apiCall(t, h, "GET", q, owner, ""); out["pin"] != "same" {
		t.Fatalf("after the first send the key should be pinned: %v", out)
	}

	rcpt.rekey(t)
	code, out = apiCall(t, h, "GET", q, owner, "")
	if code != 200 || out["pin"] != "changed" || out["pinned_fingerprint"] != first || out["fingerprint"] == first {
		t.Fatalf("recipient-key after the switch = %d %v", code, out)
	}
	newFP, _ := out["fingerprint"].(string)
	newKey, _ := out["public_key_messages"].(string)
	newEpoch := int(out["recipient_epoch"].(float64))
	delivered := rcpt.delivered

	code, out = apiCall(t, h, "POST", "/v1/messages/send-sealed", owner, sealedBody(rcpt.srv.URL, newEpoch, newKey))
	e := errorOf(out)
	if code != http.StatusConflict || e["code"] != "messages_key_changed" || e["fingerprint"] != newFP || e["pinned_fingerprint"] != first {
		t.Fatalf("sealed send to the changed key = %d %v", code, out)
	}
	if msg, _ := e["message"].(string); !strings.Contains(msg, "password") || !strings.Contains(msg, "fingerprint") {
		t.Errorf("the refusal should say it may be a password change and to compare fingerprints: %q", msg)
	}
	code, out = apiCall(t, h, "POST", "/v1/content/dm/actions/send", owner, fmt.Sprintf(`{"recipient_url":%q,"content":"hello"}`, rcpt.srv.URL))
	if e := errorOf(out); code != http.StatusConflict || e["code"] != "messages_key_changed" {
		t.Fatalf("site-sealed send to the changed key = %d %v", code, out)
	}
	if rcpt.delivered != delivered {
		t.Error("a refused send was delivered")
	}

	// Accepting the fingerprint that was pinned before is not accepting the new key.
	if code, out := apiCall(t, h, "POST", "/v1/messages/accept-key", owner, fmt.Sprintf(`{"recipient_url":%q,"fingerprint":%q}`, rcpt.srv.URL, first)); code != http.StatusConflict {
		t.Fatalf("accepting the old fingerprint = %d %v", code, out)
	}
	code, out = apiCall(t, h, "POST", "/v1/messages/accept-key", owner, fmt.Sprintf(`{"recipient_url":%q,"fingerprint":%q}`, rcpt.srv.URL, newFP))
	if code != 200 || out["fingerprint"] != newFP {
		t.Fatalf("accept-key = %d %v", code, out)
	}
	if code, out := apiCall(t, h, "POST", "/v1/messages/send-sealed", owner, sealedBody(rcpt.srv.URL, newEpoch, newKey)); code != 200 {
		t.Fatalf("sealed send after accepting = %d %v", code, out)
	}
	if rcpt.delivered != delivered+1 {
		t.Errorf("delivered %d after accepting, want %d", rcpt.delivered, delivered+1)
	}
}
