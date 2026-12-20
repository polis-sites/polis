// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// A post or comment keeps its `published:` when it is edited, and is re-signed
// by whichever key is current at the edit. So its claimed signing times are
// `updated:` (Go writers), else the last version-history entry (the bash CLI
// writes no `updated:`), then `published:` — and after a second rotation the
// verifier must try the time of the edit, not the time of the first version.

// signedWith signs a post or comment the way publish does, with the given
// frontmatter lines between `title:` and `current-version:`. An entry in
// versions becomes a `version-history:` child `- sha256:<x> (<ts>)`.
func signedWith(t *testing.T, priv []byte, body string, lines []string, versions []string, isComment bool) string {
	t.Helper()
	canonical := signing.CanonicalizeContent(body)
	hash := SHA256Hex([]byte(canonical))

	head := "---\ntitle: Test\n"
	for _, l := range lines {
		head += l + "\n"
	}
	if isComment {
		head += "type: comment\n"
	}
	tail := fmt.Sprintf("current-version: sha256:%s\n", hash)
	if len(versions) > 0 {
		tail += "version-history:\n"
		for i, ts := range versions {
			tail += fmt.Sprintf("  - sha256:%064d (%s)\n", i, ts)
		}
	}
	unsigned := head + tail + "---"
	sig, err := signing.SignContent([]byte(signing.CanonicalizeContent(unsigned+"\n\n"+canonical)), priv)
	if err != nil {
		t.Fatal(err)
	}
	author := ""
	if isComment {
		author = "author: alice.example\n"
	}
	return head + tail + author + "signature: " + extractSigBase64(sig) + "\n---\n\n" + canonical
}

// The chain these tests share: k0 from genesis, k1 from 2026-06-01, k2 from
// 2026-09-01, k3 from 2026-11-01.
const (
	epoch1At = "2026-06-01T00:00:00Z"
	epoch2At = "2026-09-01T00:00:00Z"
	epoch3At = "2026-11-01T00:00:00Z"
)

type rotatedThrice struct {
	dir   string
	keys  []kp
	chain *site.KeyHistoryBlock
}

func threeRotations(t *testing.T) rotatedThrice {
	t.Helper()
	keys := []kp{genKey(t), genKey(t), genKey(t), genKey(t)}
	dir := khSite(t, keys[0], true)
	for i, at := range []string{epoch1At, epoch2At, epoch3At} {
		khRotate(t, dir, "alice.polis.pub", keys[i], keys[i+1], at)
	}
	chain, note := ResolvingChain(loadChain(t, dir), "alice.polis.pub", keys[3].pub)
	if chain == nil {
		t.Fatalf("setup: the chain must be usable: %s", note)
	}
	return rotatedThrice{dir: dir, keys: keys, chain: chain}
}

// ⭐ THE BUG: published in epoch 0, edited (re-signed) in epoch 1, then the
// site rotated again. Resolving by `published:` alone tries k0 and fails.
func TestAnEditedPostVerifiesAfterTheNextRotation(t *testing.T) {
	r := threeRotations(t)
	for _, isComment := range []bool{false, true} {
		typ := signing.TypePost
		if isComment {
			typ = signing.TypeComment
		}
		edited := signedWith(t, r.keys[1].priv, "Edited after the first rotation.\n",
			[]string{"published: 2026-03-10T00:00:00Z", "updated: 2026-07-01T12:00:00Z"},
			[]string{"2026-03-10T00:00:00Z", "2026-07-01T12:00:00Z"}, isComment)
		res := VerifyContentWithHistory(edited, []byte(r.keys[3].pub), r.chain, typ)
		if res.Signature != SigValid {
			t.Fatalf("comment=%v: an edited artifact must verify through its `updated:`: %v", isComment, res.SigError)
		}
		if res.Key.Source != KeyRetired || *res.Key.Epoch != 1 || res.Key.ClaimedSigningTime != "2026-07-01T12:00:00Z" {
			t.Errorf("comment=%v: it must report epoch 1 and the claim that resolved it, got %+v", isComment, res.Key)
		}
	}
}

// The bash CLI's republish writes no `updated:`; its only record of the
// re-signing time is the new version-history entry, inside the signature.
func TestABashEditedPostVerifiesThroughItsVersionHistory(t *testing.T) {
	r := threeRotations(t)
	edited := signedWith(t, r.keys[1].priv, "Edited by the bash CLI.\n",
		[]string{"published: 2026-03-10T00:00:00Z"},
		[]string{"2026-03-10T00:00:00Z", "2026-07-01T12:00:00Z"}, false)
	res := VerifyContentWithHistory(edited, []byte(r.keys[3].pub), r.chain, signing.TypePost)
	if res.Signature != SigValid || *res.Key.Epoch != 1 || res.Key.ClaimedSigningTime != "2026-07-01T12:00:00Z" {
		t.Fatalf("a post edited without `updated:` must verify through its last version-history entry: %s %v %+v", res.Signature, res.SigError, res.Key)
	}
}

// One post per epoch, each published in epoch 0 and last edited in its own
// epoch, all verified against the site's current key k3's chain.
func TestEditsInEveryEpochVerifyAfterThreeRotations(t *testing.T) {
	r := threeRotations(t)
	editedAt := []string{"2026-04-01T00:00:00Z", "2026-07-01T00:00:00Z", "2026-10-01T00:00:00Z", "2026-12-01T00:00:00Z"}
	for epoch, at := range editedAt {
		post := signedWith(t, r.keys[epoch].priv, fmt.Sprintf("Edit in epoch %d.\n", epoch),
			[]string{"published: 2026-03-10T00:00:00Z", "updated: " + at}, nil, false)
		res := VerifyContentWithHistory(post, []byte(r.keys[3].pub), r.chain, signing.TypePost)
		if res.Signature != SigValid || res.Key.Epoch == nil || *res.Key.Epoch != epoch {
			t.Errorf("epoch %d: an edit signed in its own epoch must verify against that epoch's key: %s %v %+v", epoch, res.Signature, res.SigError, res.Key)
		}
	}
	// And the unedited original, by k0.
	orig := signedWith(t, r.keys[0].priv, "Never edited.\n", []string{"published: 2026-03-10T00:00:00Z"}, []string{"2026-03-10T00:00:00Z"}, false)
	if res := VerifyContentWithHistory(orig, []byte(r.keys[3].pub), r.chain, signing.TypePost); res.Signature != SigValid || *res.Key.Epoch != 0 {
		t.Errorf("an unedited post resolves by its `published:` exactly as before: %s %v", res.Signature, res.SigError)
	}
}

// ⛔ Every claim is held to its window: a retired key cannot reach past its
// retirement through any of the times an artifact claims.
func TestARetiredKeyClaimingOnlyTimesAfterItsRetirementFails(t *testing.T) {
	r := threeRotations(t)
	forged := signedWith(t, r.keys[0].priv, "k0, after it was retired.\n",
		[]string{"published: 2026-07-01T00:00:00Z", "updated: 2026-12-01T00:00:00Z"},
		[]string{"2026-07-01T00:00:00Z", "2026-12-01T00:00:00Z"}, false)
	res := VerifyContentWithHistory(forged, []byte(r.keys[3].pub), r.chain, signing.TypePost)
	if res.Signature != SigInvalid {
		t.Fatalf("a retired key claiming only times after its retirement must fail, got %s", res.Signature)
	}
	msg := res.SigError.Error()
	for _, want := range []string{"none of its claimed signing times", "`updated:` 2026-12-01T00:00:00Z: inside the current key's window", "`published:` 2026-07-01T00:00:00Z: epoch 1's key does not verify it"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the reason must name each claim and why it failed (%q), got %q", want, msg)
		}
	}
}

// A malformed claim is skipped, never an error of the walk: the next claim
// still resolves.
func TestAMalformedUpdatedFallsThroughToTheNextClaim(t *testing.T) {
	r := threeRotations(t)
	post := signedWith(t, r.keys[0].priv, "Odd updated line.\n",
		[]string{"published: 2026-03-10T00:00:00Z", "updated: last tuesday"}, nil, false)
	res := VerifyContentWithHistory(post, []byte(r.keys[3].pub), r.chain, signing.TypePost)
	if res.Signature != SigValid || *res.Key.Epoch != 0 || res.Key.ClaimedSigningTime != "2026-03-10T00:00:00Z" {
		t.Fatalf("a malformed `updated:` must fall through to `published:`: %s %v %+v", res.Signature, res.SigError, res.Key)
	}
}

// The order is the plan's: `updated:` first, else the last version-history
// entry, then `published:`. Only one of the first two is ever offered.
func TestSigningClaimsOrder(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"updated wins over version-history", signedWith(t, genKey(t).priv, "x\n", []string{"published: A", "updated: B"}, []string{"A", "C"}, false), []string{"updated:=B", "published:=A"}},
		{"last version-history entry", signedWith(t, genKey(t).priv, "x\n", []string{"published: A"}, []string{"A", "C", "D"}, false), []string{"version-history:=D", "published:=A"}},
		{"published only", signedWith(t, genKey(t).priv, "x\n", []string{"published: A"}, nil, false), []string{"published:=A"}},
	}
	for _, c := range cases {
		var got []string
		for _, cl := range MarkdownSigningClaims(c.content) {
			got = append(got, cl.Field+"="+cl.Time)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: claims %v, want %v", c.name, got, c.want)
		}
	}
	// A body line that merely looks like a version entry is not one.
	body := signedWith(t, genKey(t).priv, "  - sha256:abc (2030-01-01T00:00:00Z)\n", []string{"published: A"}, nil, false)
	if got := MarkdownSigningClaims(body); len(got) != 1 {
		t.Errorf("only the frontmatter's version-history is read, got %+v", got)
	}
}

// ⭐ The same-second case: genesis, a post and the rotation all in one second.
// Epoch 0's window is zero-width (valid_from == valid_until), so only the
// boundary rule reaches it. The chain is still valid, and validate WARNS.
func TestASignatureInAZeroWidthWindowVerifiesAndValidateWarns(t *testing.T) {
	k0, k1 := genKey(t), genKey(t)
	dir := khSite(t, k0, true)
	created := "2026-03-03T05:35:09Z" // khSite's `created`, which is genesis's valid_from
	post := signedAt(t, k0.priv, "Signed in the second the site was made.\n", created, false)
	khRotate(t, dir, "alice.polis.pub", k0, k1, created)
	if err := site.PublishDIDDocument(storage.At(dir), "alice.polis.pub"); err != nil {
		t.Fatal(err)
	}

	chain, note := ResolvingChain(loadChain(t, dir), "alice.polis.pub", k1.pub)
	if chain == nil {
		t.Fatalf("a chain with a zero-width window is still valid and usable: %s", note)
	}
	if got := site.ZeroWidthWindows(chain); len(got) != 1 || got[0].Epoch != 0 {
		t.Fatalf("setup: epoch 0 must be zero-width, got %+v", got)
	}
	res := VerifyContentWithHistory(post, []byte(k1.pub), chain, signing.TypePost)
	if res.Signature != SigValid || *res.Key.Epoch != 0 {
		t.Fatalf("a post signed in a zero-width window must verify by the boundary rule: %s %v", res.Signature, res.SigError)
	}

	path := filepath.Join(dir, oldPostRel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(post), 0644); err != nil {
		t.Fatal(err)
	}
	c := checkByID(t, RunLocal(dir), "identity.key_history")
	if c.Outcome != OutcomeWarning || len(c.Findings) != 1 || !strings.Contains(c.Findings[0], "epoch 0 (2026-03-03T05:35:09Z) has a zero-width window") {
		t.Errorf("validate must WARN about a zero-width window, never fail or pass silently: %+v", c)
	}
	if p := checkByID(t, RunLocal(dir), "content.posts"); p.Outcome != OutcomePassed {
		t.Errorf("the post in the zero-width window must pass content.posts: %+v", p)
	}
	if st := ChainValidity(chain, "alice.polis.pub"); !st.OK || !strings.Contains(st.Message, "zero-width window") {
		t.Errorf("Judge's chain status stays OK and says so: %+v", st)
	}
}
