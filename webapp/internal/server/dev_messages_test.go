// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/mode"
	"github.com/polis-sites/polis/webapp/internal/webui"
)

// A site run with --dev is an instance other people can reach: its API takes
// delivery of messages and leaves sending out of its description. It can still
// send, from the owner's app, to any site at a public address.
func TestASiteUnderDevTakesDeliveryAndCanStillSend(t *testing.T) {
	webFS, err := fs.Sub(webui.Assets, "www")
	if err != nil {
		t.Fatal(err)
	}
	for _, dev := range []bool{false, true} {
		base := newConfiguredServer(t)
		s, err := newInstance(instanceOptions{DataDir: base.DataDir, DevMode: dev, Getenv: func(string) string { return "" }})
		if err != nil {
			t.Fatal(err)
		}
		s.BaseURL = base.BaseURL
		h := editorRoutes(s, webFS)
		ensureKeyring(t, s)
		owner := mint(t, s)

		_, doc := apiCall(t, h, "GET", "/v1/openapi.json", "", "")
		paths, _ := doc["paths"].(map[string]any)
		for path, want := range map[string]bool{
			"/v1/content/dm/actions/send":    !dev,
			"/v1/messages/send-sealed":       !dev,
			"/v1/content/dm/actions/deliver": dev,
		} {
			if _, described := paths[path]; described != want {
				t.Errorf("dev %v: %s described = %v, want %v", dev, path, described, want)
			}
		}

		rcpt := newPinRecipient(t)
		if dev {
			// A private address, this recipient's, is refused under --dev, and
			// that rule is the only thing that stops the send: the same
			// instance with the rule lifted delivers it.
			code, out := apiCall(t, h, "POST", "/v1/messages/send-sealed", owner, sealedBody(rcpt.srv.URL, 0, "key"))
			if code != 400 || !strings.Contains(errorText(out), "nvalid recipient URL") {
				t.Errorf("a send to a private address under --dev = %d %v", code, out)
			}
			s.Mode = mode.Local
		}
		_, key := apiCall(t, h, "GET", "/v1/messages/recipient-key?recipient_url="+rcpt.srv.URL, owner, "")
		pub, _ := key["public_key_messages"].(string)
		epoch, _ := key["recipient_epoch"].(float64)
		code, out := apiCall(t, h, "POST", "/v1/messages/send-sealed", owner, sealedBody(rcpt.srv.URL, int(epoch), pub))
		if code != 200 || rcpt.delivered != 1 {
			t.Errorf("dev %v: send = %d %v, delivered %d", dev, code, out, rcpt.delivered)
		}
	}
}

func errorText(out map[string]any) string {
	msg, _ := errorOf(out)["message"].(string)
	return msg
}
