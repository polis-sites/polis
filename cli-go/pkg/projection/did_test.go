// SPDX-License-Identifier: AGPL-3.0-only

package projection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/did"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
)

// A site's did.json names its display website as alsoKnownAs only while the
// two are linked both ways: the website's confirmation names the site (the
// projection is issued only then) and the site's live record names the
// website. Authorising the website rewrites the document; withdrawing it
// writes back exactly the document a site with no display website publishes.
func TestDIDDocumentNamesAConfirmedDisplayWebsite(t *testing.T) {
	if site.DisplayAliases == nil {
		t.Fatal("site.DisplayAliases is unset: pkg/attestation no longer tells did.json about display websites")
	}
	s := newSite(t)
	const host = "alice.polis.pub"
	if err := site.PublishDIDDocument(s.Site, host); err != nil {
		t.Fatal(err)
	}
	read := func() []byte {
		b, err := os.ReadFile(filepath.Join(s.Site.Dir(), ".well-known", "did.json"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := read()

	// Byte-identical to the document with no display website, built by did alone.
	var wk struct {
		PublicKey string `json:"public_key"`
	}
	raw, _ := os.ReadFile(filepath.Join(s.Site.Dir(), ".well-known", "polis"))
	_ = json.Unmarshal(raw, &wk)
	pub, err := signing.ParsePublicKey([]byte(wk.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := did.Build(host, pub)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(plain) {
		t.Fatalf("a site with no display website publishes a different did.json:\n%s\nwant\n%s", before, plain)
	}
	if strings.Contains(string(before), "alsoKnownAs") {
		t.Fatal("alsoKnownAs with no display website")
	}

	// A website that has not confirmed: nothing issued, nothing named.
	d := displays{"vdibart.com": serves(string(ConfirmationFor(source))), "nope.example": serves(string(ConfirmationFor("https://bob.polis.pub")))}
	if _, _, err := Add(context.Background(), s, d.client(), "nope.example"); err == nil {
		t.Fatal("an unconfirmed website was authorised")
	}
	if got := read(); string(got) != string(before) {
		t.Errorf("an unconfirmed website changed did.json:\n%s", got)
	}

	// Confirmed and authorised: named.
	if _, _, err := Add(context.Background(), s, d.client(), "vdibart.com"); err != nil {
		t.Fatal(err)
	}
	var doc did.Document
	if err := json.Unmarshal(read(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.AlsoKnownAs) != 1 || doc.AlsoKnownAs[0] != "https://vdibart.com" {
		t.Errorf("alsoKnownAs = %v, want [https://vdibart.com]", doc.AlsoKnownAs)
	}
	if stale, _, err := site.DIDDocumentNeedsWrite(s.Site, host); err != nil || stale {
		t.Errorf("did.json after the add is stale (%v, %v): Medic would rewrite it", stale, err)
	}

	// Withdrawn: the plain document again, byte for byte.
	if _, err := Remove(s, "vdibart.com"); err != nil {
		t.Fatal(err)
	}
	if got := read(); string(got) != string(before) {
		t.Errorf("after withdrawing, did.json is\n%s\nwant\n%s", got, before)
	}
}
