// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
)

// The shared fixture pins what a registration signs, content and site, in the
// form with a signed time and the older one without. The discovery service
// verifies the same file (registration_signature.test.ts there), and the bash
// CLI's requests are compared with it (test_signed_requests.sh).
func TestRegistrationCanonicalBytesMatchTheSharedFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "general", "reference", "contract", "registration-signature.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		PublicKey string `json:"public_key"`
		Cases     []struct {
			Name      string          `json:"name"`
			Kind      string          `json:"kind"`
			Canonical string          `json:"canonical"`
			Request   json.RawMessage `json:"request"`
			Signature string          `json:"signature"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) != 6 {
		t.Fatalf("fixture has %d cases, want 6", len(f.Cases))
	}
	for _, c := range f.Cases {
		var got []byte
		switch c.Kind {
		case "content":
			var r ContentRegisterRequest
			if err := json.Unmarshal(c.Request, &r); err != nil {
				t.Fatal(err)
			}
			got, err = r.CanonicalJSON()
		case "site":
			var p siteRegistrationPayload
			if err := json.Unmarshal(c.Request, &p); err != nil {
				t.Fatal(err)
			}
			got, err = marshalCanonical(p)
		default:
			t.Fatalf("%s: unknown kind %q", c.Name, c.Kind)
		}
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.Canonical {
			t.Errorf("%s:\n got: %s\nwant: %s", c.Name, got, c.Canonical)
		}
		if ok, err := signing.VerifySignature(got, []byte(f.PublicKey), c.Signature); err != nil || !ok {
			t.Errorf("%s: the fixture's signature does not verify: %v", c.Name, err)
		}
	}
}

// Two registrations a moment apart must not carry the same time: the service
// takes the later one, and refuses one that is not later.
func TestARegistrationIsSignedAtThisMoment(t *testing.T) {
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Truncate(time.Millisecond)
	first, err := NewContentRegistration(priv, "pub.polis.tag", "https://a.example/tags/t/x", "v", "a.example", map[string]interface{}{"tag": "t"}, AgentMarker{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	second, err := NewContentRegistration(priv, "pub.polis.tag", "https://a.example/tags/t/x", "v", "a.example", map[string]interface{}{"tag": "t"}, AgentMarker{})
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, first.Timestamp)
	if err != nil || at.Before(before) || time.Since(at) > time.Minute {
		t.Errorf("signed at %q, want now: %v", first.Timestamp, err)
	}
	if first.Timestamp >= second.Timestamp {
		t.Errorf("the second request (%s) is not later than the first (%s)", second.Timestamp, first.Timestamp)
	}
	canonical, err := first.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := signing.VerifySignature(canonical, pub, first.Signature); err != nil || !ok {
		t.Errorf("the signature does not cover the request: %v", err)
	}
}
