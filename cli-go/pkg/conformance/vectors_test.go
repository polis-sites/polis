// SPDX-License-Identifier: AGPL-3.0-only

package conformance

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/polis-sites/polis/cli-go/pkg/actor"
	"github.com/polis-sites/polis/cli-go/pkg/attestation"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/following"
	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	"github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/sitecheck"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
	"github.com/polis-sites/polis/cli-go/pkg/tag"
)

// vectorsPath is the published file. It is public: docs/ ships.
const vectorsPath = "../../../docs/signet/spec/test-vectors.json"

// updateEnv regenerates the published file instead of comparing against it.
const updateEnv = "POLIS_UPDATE_TEST_VECTORS"

// generator is the generator string every vector carries. It is fixed so the
// vectors do not move with each release.
const generator = "polis-cli-go/0.67.0"

// ---------- the document ----------

type document struct {
	Title       string            `json:"title"`
	About       []string          `json:"about"`
	Spec        []string          `json:"spec"`
	BaseVersion string            `json:"signing_base_version"`
	Envelope    envelope          `json:"envelope"`
	Keys        []keyDoc          `json:"keys"`
	Vectors     []vector          `json:"vectors"`
	Handover    handover          `json:"key_handover"`
	Differences map[string]string `json:"differences_from_rfc8785"`
}

type envelope struct {
	Algorithm string   `json:"algorithm"`
	Format    string   `json:"format"`
	Namespace string   `json:"namespace"`
	Hash      string   `json:"hash"`
	Preimage  []string `json:"preimage"`
	Note      string   `json:"note"`
}

type keyDoc struct {
	Name      string `json:"name"`
	Label     string `json:"seed_label"`
	Seed      string `json:"ed25519_seed_hex"`
	PublicKey string `json:"public_key"`
	Raw       string `json:"ed25519_public_key_hex"`
}

type vector struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Family string `json:"family"`
	Note   string `json:"note"`
	Key    string `json:"key"`

	// Fields is the input of a JSON-family vector: the signable fields as a
	// reader sees them, before any escaping.
	Fields json.RawMessage `json:"fields,omitempty"`
	// File is the input of a markdown vector: the published file, signature
	// line included.
	File string `json:"file,omitempty"`

	SigningBase       string `json:"signing_base"`
	SigningBaseSHA512 string `json:"signing_base_sha512_hex"`
	Preimage          string `json:"sshsig_preimage_hex"`
	Ed25519Signature  string `json:"ed25519_signature_hex"`
	Signature         string `json:"signature"`
	StoredSignature   string `json:"stored_signature"`
	ContentHash       string `json:"content_hash,omitempty"`
	Expect            string `json:"expect"`
}

type handover struct {
	Note       string          `json:"note"`
	Domain     string          `json:"domain"`
	PublicKey  string          `json:"public_key"`
	History    json.RawMessage `json:"public_key_history"`
	Resolution []resolution    `json:"resolution"`
}

type resolution struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Note     string `json:"note"`
	SignedBy string `json:"signed_by"`

	File        string          `json:"file,omitempty"`
	Fields      json.RawMessage `json:"fields,omitempty"`
	Signature   string          `json:"signature,omitempty"`
	SigningBase string          `json:"signing_base"`

	Expect             string `json:"expect"`
	KeySource          string `json:"key_source,omitempty"`
	Epoch              *int   `json:"epoch,omitempty"`
	ClaimField         string `json:"claim_field,omitempty"`
	ClaimedSigningTime string `json:"claimed_signing_time,omitempty"`
}

// ---------- keys ----------

type testKey struct {
	name  string
	label string
	seed  []byte
	priv  ed25519.PrivateKey
	pem   []byte
	pub   string // OpenSSH form, as .well-known/polis publishes it
}

// newKey derives a throwaway key from a public label. ⛔ Anyone can rebuild the
// private half, which is the point: these keys belong to no site.
func newKey(t *testing.T, name string) *testKey {
	t.Helper()
	label := "polis test vector key: " + name
	seed := sha256.Sum256([]byte(label))
	priv := ed25519.NewKeyFromSeed(seed[:])
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	pemBytes := pem.EncodeToMemory(block)
	pub, err := signing.PublicKeyFor(pemBytes)
	if err != nil {
		t.Fatalf("public key for %s: %v", name, err)
	}
	return &testKey{name: name, label: label, seed: seed[:], priv: priv, pem: pemBytes, pub: strings.TrimSpace(string(pub))}
}

func (k *testKey) doc() keyDoc {
	return keyDoc{
		Name:      k.name,
		Label:     k.label,
		Seed:      hex.EncodeToString(k.seed),
		PublicKey: k.pub,
		Raw:       hex.EncodeToString(k.priv.Public().(ed25519.PublicKey)),
	}
}

func (k *testKey) sign(t *testing.T, base []byte) string {
	t.Helper()
	sig, err := signing.SignContent(base, k.pem)
	if err != nil {
		t.Fatalf("sign with %s: %v", k.name, err)
	}
	return sig
}

// ---------- the envelope, restated independently ----------

func sshString(b []byte) []byte {
	out := make([]byte, 4, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	return append(out, b...)
}

// preimage is the SSHSIG pre-image as docs/signet/spec/signing-base.md §3 states
// it. It is rebuilt here from the spec, not taken from pkg/signing, and
// rawSignature checks Ed25519 accepts it: so the hex published for it is
// evidence that the spec's description of the envelope is right.
func preimage(base []byte) []byte {
	sum := sha512.Sum512(base)
	out := []byte("SSHSIG")
	out = append(out, sshString([]byte("file"))...)
	out = append(out, sshString(nil)...)
	out = append(out, sshString([]byte("sha512"))...)
	return append(out, sshString(sum[:])...)
}

func readString(t *testing.T, b []byte) ([]byte, []byte) {
	t.Helper()
	if len(b) < 4 {
		t.Fatalf("SSHSIG blob truncated")
	}
	n := binary.BigEndian.Uint32(b)
	if int(n) > len(b)-4 {
		t.Fatalf("SSHSIG blob truncated")
	}
	return b[4 : 4+n], b[4+n:]
}

// rawSignature unpacks the 64 Ed25519 bytes from an armoured SSHSIG.
func rawSignature(t *testing.T, armoured string) []byte {
	t.Helper()
	block, _ := pem.Decode([]byte(armoured))
	if block == nil || block.Type != "SSH SIGNATURE" {
		t.Fatalf("not an SSH SIGNATURE block")
	}
	b := block.Bytes
	if !bytes.HasPrefix(b, []byte("SSHSIG")) {
		t.Fatalf("no SSHSIG magic")
	}
	b = b[6+4:]              // magic, version
	for i := 0; i < 4; i++ { // public key, namespace, reserved, hash
		_, b = readString(t, b)
	}
	sigBlob, _ := readString(t, b)
	keyType, rest := readString(t, sigBlob)
	if string(keyType) != "ssh-ed25519" {
		t.Fatalf("signature type %q", keyType)
	}
	raw, _ := readString(t, rest)
	return raw
}

// stored is a signature as the markdown family stores it: the base64 body with
// the armour and newlines removed.
func stored(armoured string) string {
	var out []string
	for _, line := range strings.Split(armoured, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

// readable undoes encoding/json's HTML escaping inside string values, so a
// vector's `fields` shows the characters a reader typed while its
// `signing_base` keeps the escapes that were signed. It walks the bytes as
// JSON: an escaped backslash is copied through untouched.
func readable(raw []byte) json.RawMessage {
	repl := map[string]string{`\u003c`: "<", `\u003e`: ">", `\u0026`: "&"}
	var out []byte
	inString := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			out = append(out, c)
			continue
		}
		switch c {
		case '"':
			inString = false
			out = append(out, c)
		case '\\':
			if i+6 <= len(raw) {
				if r, ok := repl[string(raw[i:i+6])]; ok {
					out = append(out, r...)
					i += 5
					continue
				}
			}
			out = append(out, raw[i], raw[i+1])
			i++
		default:
			out = append(out, c)
		}
	}
	return out
}

func hash256(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// makeVector fills in everything derived from a signing base and a signature,
// and checks the envelope independently of pkg/signing.
func makeVector(t *testing.T, v vector, k *testKey, base []byte, sig string) vector {
	t.Helper()
	pre := preimage(base)
	raw := rawSignature(t, sig)
	if !ed25519.Verify(k.priv.Public().(ed25519.PublicKey), pre, raw) {
		t.Fatalf("%s: the spec's pre-image does not verify; the envelope description is wrong", v.Name)
	}
	sum := sha512.Sum512(base)
	v.Key = k.name
	v.SigningBase = string(base)
	v.SigningBaseSHA512 = hex.EncodeToString(sum[:])
	v.Preimage = hex.EncodeToString(pre)
	v.Ed25519Signature = hex.EncodeToString(raw)
	v.Signature = sig
	v.StoredSignature = stored(sig)
	if v.Family == "markdown" {
		// The markdown family stores the bare body; the JSON families store
		// the PEM block as is.
	} else {
		v.StoredSignature = sig
	}
	v.Expect = "valid"
	return v
}

// ---------- markdown ----------

func bodyHash(body string) string {
	return hash256([]byte(signing.CanonicalizeContent(body)))
}

// markdownFile signs an unsigned draft the way the publish and comment paths
// do — canonicalize the draft, sign it, then write the final frontmatter with
// the signature (and, for a comment, the author) added — and returns the final
// file and the base it signed. finalize receives the stored signature.
func markdownFile(t *testing.T, k *testKey, draft string, finalize func(sig string) string, typ signing.ObjectType) (string, []byte, string) {
	t.Helper()
	base := signing.CanonicalizeContent(draft)
	sig := k.sign(t, []byte(base))
	file := finalize(stored(sig))
	if got := signing.MarkdownSigningBase(file, typ); got != base {
		t.Fatalf("the verifier's signing base differs from the signer's:\n got: %q\nwant: %q", got, base)
	}
	return file, []byte(base), sig
}

func postDraft(title, published, updated, body, extra string) (string, func(string) string) {
	h := bodyHash(body)
	head := "---\ntitle: " + title + "\npublished: " + published + "\n"
	if updated != "" {
		head += "updated: " + updated + "\n"
	}
	head += "generator: " + generator + "\ncurrent-version: " + h + "\nversion-history:\n  - " + h + " (" + published + ")\n" + extra
	draft := head + "---\n\n" + body
	return draft, func(sig string) string {
		return head + "signature: " + sig + "\n---\n\n" + body
	}
}

func mustVerifyMarkdown(t *testing.T, name, file string, k *testKey, typ signing.ObjectType) {
	t.Helper()
	res := sitecheck.VerifyContent(file, []byte(k.pub), typ)
	if res.Signature != sitecheck.SigValid {
		t.Fatalf("%s: the verifier reports %s: %v", name, res.Signature, res.SigError)
	}
	if res.Hash != sitecheck.HashValid {
		t.Fatalf("%s: current-version does not match the body (%s)", name, res.Hash)
	}
}

// ---------- building it ----------

func build(t *testing.T) []byte {
	alice := newKey(t, "alice-1")
	alice2 := newKey(t, "alice-2")
	bob := newKey(t, "bob")
	operator := newKey(t, "operator")
	judge := newKey(t, "judge")

	var vectors []vector

	// --- post ---
	{
		body := "A body line can begin `signature:` and still verify:\n\nsignature: not-the-frontmatter-one\n\nMarkdown is signed as written: fish & chips <3, never escaped.\n"
		licence := "license:\n  v: pub.polis.license.v1\n  profile: pub.polis.license.reserved/1\n  train-ai: n\n  search: y\n  terms: https://alice.example/license\n  asserted: 2026-08-27T14:02:00Z\n"
		draft, finalize := postDraft("Hello, World", "2026-08-27T14:02:00Z", "", body, licence)
		file, base, sig := markdownFile(t, alice, draft, finalize, signing.TypePost)
		mustVerifyMarkdown(t, "post", file, alice, signing.TypePost)
		vectors = append(vectors, makeVector(t, vector{
			Name:   "post",
			Type:   "pub.polis.post",
			Family: "markdown",
			Note:   "Only the column-0 frontmatter `signature:` line is removed. The body line beginning `signature:`, the indented licence children and the `&`/`<` in the body stay exactly as written: the markdown family does no escaping. A post's `author:`, had it one, would be inside the base.",
			File:   file,
		}, alice, base, sig))
	}

	// --- comment ---
	{
		body := "Agreed, and the indented children above are signed too.\n"
		h := bodyHash(body)
		published := "2026-08-28T09:15:00Z"
		pre := "---\ntitle: Re: Hello, World\ntype: comment\npublished: " + published + "\n"
		post := "generator: " + generator + "\nin-reply-to:\n  url: https://alice.example/posts/20260827/hello.html\n  root-post: https://alice.example/posts/20260827/hello.html\ncurrent-version: " + h + "\nversion-history:\n  - " + h + " (" + published + ")\n"
		draft := pre + post + "---\n\n" + body
		file, base, sig := markdownFile(t, bob, draft, func(sig string) string {
			return pre + "author: https://bob.example\n" + post + "signature: " + sig + "\n---\n\n" + body
		}, signing.TypeComment)
		mustVerifyMarkdown(t, "comment", file, bob, signing.TypeComment)
		vectors = append(vectors, makeVector(t, vector{
			Name:   "comment",
			Type:   "pub.polis.comment",
			Family: "markdown",
			Note:   "A comment (`type: comment` or an `in-reply-to:` block) drops `author:` as well as `signature:`: the author line is written after signing.",
			File:   file,
		}, bob, base, sig))
	}

	// --- licence: the escaped-character case ---
	{
		f := &license.File{
			Type: license.TypeName,
			Terms: &license.Terms{
				V:           license.SchemaVersion,
				Profile:     license.ProfileReserved,
				TrainAI:     license.Disallow,
				Search:      license.Allow,
				AIInput:     license.Disallow,
				Attribution: license.AttributionRequired,
				Terms:       "https://alice.example/license?ref=a&b",
				Contact:     "https://alice.example/license",
				Asserted:    "2026-08-27T14:02:00Z",
			},
			Created:   "2026-08-27T14:02:00Z",
			Updated:   "2026-08-27T14:02:00Z",
			Generator: generator,
		}
		base, err := license.CanonicalJSON(f)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(base, []byte(`a\u0026b`)) {
			t.Fatalf("the licence vector no longer shows the escape: %s", base)
		}
		f.Signature = alice.sign(t, base)
		if ok, err := license.Verify(f, []byte(alice.pub)); !ok || err != nil {
			t.Fatalf("licence does not verify: %v", err)
		}
		v := makeVector(t, vector{
			Name:   "license-escaped-ampersand",
			Type:   "pub.polis.license",
			Family: "canonical-json",
			Note:   "The escaped-character case. `fields` shows the `&` the author typed; the signing base carries `\\u0026`, because Go's encoding/json escapes `<`, `>` and `&` inside the signed bytes. Write the raw `&` and the digest differs.",
			Fields: readable(base),
		}, alice, base, f.Signature)
		v.ContentHash = hash256(base)
		vectors = append(vectors, v)
	}

	// --- follow file ---
	{
		f := &following.FollowingFile{
			Version: generator,
			Following: []following.FollowingEntry{
				{URL: "https://bob.example", AddedAt: "2026-08-28T09:15:00Z", SiteTitle: "Bob's Notes", AuthorName: "Bob"},
				{URL: "https://carol.example", AddedAt: "2026-11-23T12:00:00Z", Agent: "Claude Desktop", Grant: "https://alice.example/content/pub.polis.core/attestation/20261123T120000Z-0123456789abcdef.json"},
			},
		}
		base, err := following.CanonicalJSON(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := following.Sign(f, alice.pem); err != nil {
			t.Fatal(err)
		}
		if st, err := following.Verify(f, []byte(alice.pub)); st != following.StatusValid {
			t.Fatalf("follow file: %s %v", st, err)
		}
		vectors = append(vectors, makeVector(t, vector{
			Name:   "follow-file",
			Type:   "pub.polis.follow",
			Family: "canonical-json",
			Note:   "`version` holds the generator string. The second entry carries the agent marker (`agent`, `grant`); the first, which has none, omits both rather than writing empty strings.",
			Fields: readable(base),
		}, alice, base, f.Signature))
	}

	// --- follow file, empty ---
	{
		f := &following.FollowingFile{Version: generator}
		base, err := following.CanonicalJSON(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := following.Sign(f, alice.pem); err != nil {
			t.Fatal(err)
		}
		if st, err := following.Verify(f, []byte(alice.pub)); st != following.StatusValid {
			t.Fatalf("empty follow file: %s %v", st, err)
		}
		vectors = append(vectors, makeVector(t, vector{
			Name:   "follow-file-empty",
			Type:   "pub.polis.follow",
			Family: "canonical-json",
			Note:   "An empty list is `[]`, never `null`.",
			Fields: readable(base),
		}, alice, base, f.Signature))
	}

	// --- tag ---
	{
		tf := &tag.TagFile{
			Tag:       "reading",
			Targets:   []tag.TagTarget{{URI: "https://bob.example/posts/20260828/notes.html", Added: "2026-08-29T10:00:00Z"}},
			Created:   "2026-08-29T10:00:00Z",
			Updated:   "2026-08-29T10:00:00Z",
			Generator: generator,
		}
		base, err := tag.CanonicalJSON(tf)
		if err != nil {
			t.Fatal(err)
		}
		tf.Signature = alice.sign(t, base)
		if st, err := tag.Verify(tf, []byte(alice.pub)); st != tag.StatusValid {
			t.Fatalf("tag: %s %v", st, err)
		}
		v := makeVector(t, vector{
			Name:   "tag",
			Type:   "pub.polis.tag",
			Family: "canonical-json",
			Note:   "`current_version` is `sha256:` over the signing base and sits outside it.",
			Fields: readable(base),
		}, alice, base, tf.Signature)
		v.ContentHash = hash256(base)
		vectors = append(vectors, v)
	}

	// --- blessing list ---
	{
		bc := &metadata.BlessedComments{
			Version: generator,
			Comments: []metadata.PostComments{{
				Post: "https://alice.example/posts/20260827/hello.html",
				Blessed: []metadata.BlessedComment{{
					URL:       "https://bob.example/comments/20260828/re-hello.html",
					Version:   "sha256:0000000000000000000000000000000000000000000000000000000000000000",
					BlessedAt: "2026-08-30T08:00:00Z",
				}},
			}, {
				Post: "https://alice.example/posts/20260901/second.html",
			}},
		}
		base, err := metadata.CanonicalBlessedJSON(bc)
		if err != nil {
			t.Fatal(err)
		}
		if err := metadata.SignBlessed(bc, alice.pem); err != nil {
			t.Fatal(err)
		}
		if st, err := metadata.VerifyBlessed(bc, []byte(alice.pub)); st != metadata.StatusValid {
			t.Fatalf("blessing list: %s %v", st, err)
		}
		vectors = append(vectors, makeVector(t, vector{
			Name:   "blessing-list",
			Type:   "blessed.json",
			Family: "canonical-json",
			Note:   "The blessing list (`blessed.json`). A post with nothing blessed carries `\"blessed\":[]`, never `null`. Entry order is the author's and is not sorted.",
			Fields: readable(base),
		}, alice, base, bc.Signature))
	}

	// --- attestation ---
	{
		r := &attestation.Record{
			Type:      attestation.TypeName,
			Issuer:    "https://judge.example",
			Predicate: "pub.polis.attestation.integrity",
			Subject: attestation.Subject{
				Type: attestation.SubjectIdentity,
				ID:   "https://alice.example",
			},
			Payload:   map[string]string{"result": "pass", "vantage": "https://judge.example", "note": "<checked> & passed"},
			Asserted:  "2026-08-29T11:00:00Z",
			Generator: generator,
		}
		base, err := attestation.CanonicalJSON(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Signature = judge.sign(t, base)
		if st, err := attestation.Verify(r, []byte(judge.pub)); st != attestation.StatusValid {
			t.Fatalf("attestation: %s %v", st, err)
		}
		v := makeVector(t, vector{
			Name:   "attestation",
			Type:   "pub.polis.attestation",
			Family: "canonical-json",
			Note:   "`payload` is the one map: its keys sort by byte, whatever order they were written in. Its `note` shows `<`, `>` and `&` escaped in the base. These bytes pin the format, not a meaningful observation.",
			Fields: readable(base),
		}, judge, base, r.Signature)
		v.ContentHash = hash256(base)
		vectors = append(vectors, v)
	}

	// --- actor registry: countersignature, then the file ---
	{
		reg := &actor.Registry{
			V:        actor.SchemaVersion,
			Operator: "operator.example",
			Actors: []actor.Entry{{
				Domain:          "judge.example",
				Authority:       actor.AuthorityOperator,
				ExpectedActions: []string{"pub.polis.attestation.integrity"},
			}},
			Asserted:  "2026-09-05T14:02:00Z",
			Generator: generator,
		}
		entryBase, err := actor.EntryCanonicalJSON(reg, &reg.Actors[0])
		if err != nil {
			t.Fatal(err)
		}
		cs, err := actor.Countersign(reg, &reg.Actors[0], judge.pem)
		if err != nil {
			t.Fatal(err)
		}
		reg.Actors[0].Countersignature = cs
		if st, err := actor.VerifyCountersignature(reg, &reg.Actors[0], []byte(judge.pub)); st != actor.StatusValid {
			t.Fatalf("countersignature: %s %v", st, err)
		}
		entryVector := makeVector(t, vector{
			Name:   "actor-registry-countersignature",
			Type:   "pub.polis.actor",
			Family: "canonical-json",
			Note:   "An entry's `countersignature`, made by the listed actor's own key over the entry's fields with the registry's `v` and `operator` first. `asserted` and `generator` are not in it.",
			Fields: readable(entryBase),
		}, judge, entryBase, cs)
		if entryVector.StoredSignature != cs {
			t.Fatalf("countersignature storage moved")
		}

		base, err := actor.CanonicalJSON(reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := actor.Sign(reg, operator.pem); err != nil {
			t.Fatal(err)
		}
		if st, err := actor.Verify(reg, []byte(operator.pub)); st != actor.StatusValid {
			t.Fatalf("registry: %s %v", st, err)
		}
		vectors = append(vectors, entryVector, makeVector(t, vector{
			Name:   "actor-registry",
			Type:   "pub.polis.actor",
			Family: "canonical-json",
			Note:   "The registry file, signed by the operator's key. The entry's countersignature is inside this base, so it cannot be stripped without breaking the file's signature.",
			Fields: readable(base),
		}, operator, base, reg.Signature))
	}

	// --- key handover ---
	const domain = "alice.example"
	const created = "2026-08-01T00:00:00Z"
	const rotatedAt = "2026-09-01T12:00:00Z"
	rotation, err := discovery.MakeKeyRotationCanonicalJSON(domain, alice.pub, alice2.pub, rotatedAt)
	if err != nil {
		t.Fatal(err)
	}
	transition := alice.sign(t, rotation)
	vectors = append(vectors, makeVector(t, vector{
		Name:   "key-rotation",
		Type:   "key-rotation",
		Family: "key-rotation",
		Note:   "The handover message the OLD key signs. Unlike the JSON families its keys ARE alphabetical, and it is serialised without HTML escaping; it is the same message the discovery service verifies. The signature is the new entry's `transition_sig` in `key_handover.public_key_history`.",
		Fields: readable(rotation),
	}, alice, rotation, transition))

	chain := rotatedChain(t, domain, created, alice, alice2, transition, rotatedAt)
	if err := site.VerifyChain(chain, domain); err != nil {
		t.Fatalf("the handover chain does not verify: %v", err)
	}
	resolving, note := sitecheck.ResolvingChain(chain, domain, alice2.pub)
	if resolving == nil {
		t.Fatalf("the chain is not usable to resolve keys: %s", note)
	}
	chainJSON, err := json.Marshal(chain)
	if err != nil {
		t.Fatal(err)
	}

	h := handover{
		Note:      "A site that rotated from alice-1 to alice-2. `public_key` is what .well-known/polis publishes now; `public_key_history` is published beside it. Each case is an artifact a verifier holding only these two values must resolve: try the current key first, then the retired key the chain names for the artifact's claimed signing time (`updated:`, else the last version-history entry, then `published:`), held to that key's window; the rotation's own second belongs to both keys.",
		Domain:    domain,
		PublicKey: alice2.pub,
		History:   readable(chainJSON),
	}

	type mdCase struct {
		name, note        string
		signer            *testKey
		published, update string
		lastVersion       string
		expect            string
		source, field     string
		claimed           string
		epoch             int
	}
	cases := []mdCase{
		{name: "signed-before-rotation", note: "Signed by alice-1 inside its window: the current key fails, the chain names epoch 0 for `published:`, and it verifies.",
			signer: alice, published: "2026-08-15T10:00:00Z", expect: "valid", source: "retired", field: "published:", claimed: "2026-08-15T10:00:00Z", epoch: 0},
		{name: "signed-in-the-rotation-second", note: "Signed by alice-1 claiming the rotation's own second, which ends epoch 0's window and begins epoch 1's: the boundary second belongs to both keys.",
			signer: alice, published: rotatedAt, expect: "valid", source: "retired", field: "published:", claimed: rotatedAt, epoch: 0},
		{name: "retired-key-after-its-window", note: "Signed by alice-1 claiming a time after it was retired: the claim lands on the current key's window, so no retired key applies and it is invalid.",
			signer: alice, published: "2026-09-02T00:00:00Z", expect: "invalid"},
		{name: "re-signed-with-updated", note: "Re-signed by alice-1 with an `updated:` inside its window: `updated:` is tried first and resolves epoch 0.",
			signer: alice, published: "2026-08-10T09:00:00Z", update: "2026-08-25T16:30:00Z", expect: "valid", source: "retired", field: "updated:", claimed: "2026-08-25T16:30:00Z", epoch: 0},
		{name: "re-signed-with-version-history", note: "Re-signed by alice-1 by a writer that writes no `updated:` (the bash CLI): the last version-history entry is the re-signing time.",
			signer: alice, published: "2026-08-10T09:00:00Z", lastVersion: "2026-08-26T08:00:00Z", expect: "valid", source: "retired", field: "version-history:", claimed: "2026-08-26T08:00:00Z", epoch: 0},
		{name: "signed-by-the-current-key", note: "Signed by alice-2 after the rotation: the current key verifies on the first try and the chain is not consulted.",
			signer: alice2, published: "2026-09-10T08:00:00Z", expect: "valid", source: "current", epoch: 1},
	}
	for _, c := range cases {
		body := "Case " + c.name + ".\n"
		var draft string
		var finalize func(string) string
		if c.lastVersion != "" {
			// Two versions: the first at published, the second at lastVersion.
			first := bodyHash("An earlier body.\n")
			hh := bodyHash(body)
			head := "---\ntitle: " + c.name + "\npublished: " + c.published + "\ngenerator: " + generator + "\ncurrent-version: " + hh + "\nversion-history:\n  - " + first + " (" + c.published + ")\n  - " + hh + " (" + c.lastVersion + ")\n"
			draft = head + "---\n\n" + body
			finalize = func(sig string) string { return head + "signature: " + sig + "\n---\n\n" + body }
		} else {
			draft, finalize = postDraft(c.name, c.published, c.update, body, "")
		}
		file, base, _ := markdownFile(t, c.signer, draft, finalize, signing.TypePost)
		res := sitecheck.VerifyContentWithHistory(file, []byte(alice2.pub), resolving, signing.TypePost)
		r := resolution{Name: c.name, Type: "pub.polis.post", Note: c.note, SignedBy: c.signer.name, File: file, SigningBase: string(base), Expect: c.expect}
		switch c.expect {
		case "valid":
			if res.Signature != sitecheck.SigValid || res.Key == nil {
				t.Fatalf("%s: expected valid, got %s: %v", c.name, res.Signature, res.SigError)
			}
			if string(res.Key.Source) != c.source || res.Key.Epoch == nil || *res.Key.Epoch != c.epoch || res.Key.ClaimedSigningTime != c.claimed {
				t.Fatalf("%s: resolved %+v", c.name, *res.Key)
			}
			epoch := c.epoch
			r.KeySource, r.Epoch, r.ClaimField, r.ClaimedSigningTime = c.source, &epoch, c.field, c.claimed
		case "invalid":
			if res.Signature != sitecheck.SigInvalid {
				t.Fatalf("%s: expected invalid, got %s", c.name, res.Signature)
			}
		}
		h.Resolution = append(h.Resolution, r)
	}

	// A JSON-family artifact through the same walk: a tag file's claim is its
	// `updated`.
	{
		tf := &tag.TagFile{
			Tag:       "before-rotation",
			Targets:   []tag.TagTarget{{URI: "https://bob.example/posts/20260828/notes.html", Added: "2026-08-20T10:00:00Z"}},
			Created:   "2026-08-20T10:00:00Z",
			Updated:   "2026-08-20T10:00:00Z",
			Generator: generator,
		}
		base, err := tag.CanonicalJSON(tf)
		if err != nil {
			t.Fatal(err)
		}
		tf.Signature = alice.sign(t, base)
		st, retired, err := tag.VerifyWithHistory(tf, []byte(alice2.pub), resolving)
		if st != tag.StatusValid || retired == nil || retired.Epoch != 0 {
			t.Fatalf("tag through the handover: %s %v %v", st, retired, err)
		}
		epoch := 0
		h.Resolution = append(h.Resolution, resolution{
			Name: "tag-signed-before-rotation", Type: "pub.polis.tag", SignedBy: alice.name,
			Note:   "The JSON families use the same walk with their one signing time: for a tag file or a licence `updated`, for an attestation `asserted`. The follow file and blessing list carry none and verify against the current key only.",
			Fields: readable(base), Signature: tf.Signature, SigningBase: string(base),
			Expect: "valid", KeySource: "retired", Epoch: &epoch, ClaimField: "updated", ClaimedSigningTime: tf.Updated,
		})
	}

	keys := []keyDoc{alice.doc(), alice2.doc(), bob.doc(), operator.doc(), judge.doc()}
	doc := document{
		Title: "polis signed-artifact test vectors",
		About: []string{
			"Byte-exact vectors for a second, independent implementation of polis. For each signed type: the input, the exact signing-base bytes, a public key and a signature that verifies. `key_handover` adds a key rotation and the artifacts a verifier must resolve through it.",
			"Generated by the reference implementation's own signing and verifying code (cli-go/pkg/conformance), and a test fails when this file and that code disagree.",
			"Every key is a THROWAWAY derived from a public label (ed25519 seed = SHA-256 of `seed_label`), so its private half is public. It belongs to no site. Never trust it.",
			"Ed25519 signatures are deterministic: from `ed25519_seed_hex` and `signing_base` an implementation must reproduce `ed25519_signature_hex` exactly.",
			"Every value is a JSON string: decoded, `signing_base` is the exact bytes signed (UTF-8). A markdown base ends with exactly one newline; a JSON base ends with none.",
			"Scope: the types a site signs, and its key handover. A discovery service's own signatures (its responses and the witness records it issues) are not here: witness.md pins their exact bytes.",
		},
		Spec:        []string{"signing-base.md", "key-history.md", "witness.md"},
		BaseVersion: signing.BaseVersion,
		Envelope: envelope{
			Algorithm: "Ed25519",
			Format:    "SSHSIG (ssh-keygen -Y sign -n file)",
			Namespace: "file",
			Hash:      "sha512",
			Preimage: []string{
				`"SSHSIG" (6 bytes, not length-prefixed)`,
				`string("file")`,
				`string("")`,
				`string("sha512")`,
				`string(sha512(signing_base))`,
				`where string(x) is a big-endian uint32 length followed by x`,
			},
			Note: "Ed25519 signs `sshsig_preimage_hex`, not the signing base. `signature` is the armoured SSHSIG. `stored_signature` is how the artifact stores it: the markdown family keeps the base64 body on one line with the armour removed; the JSON families keep the armoured block. The public key inside the SSHSIG blob is metadata and not covered: verify against the site's published key.",
		},
		Keys:     keys,
		Vectors:  vectors,
		Handover: h,
		Differences: map[string]string{
			"key_order":       "Not sorted. Each JSON type's fields appear in a fixed sequence stated per type in signing-base.md §5.3 (Go struct declaration order). The one map (an attestation's `payload`) does sort its keys by byte. The key-rotation message is the exception: its keys are alphabetical.",
			"html_escaping":   "`<`, `>` and `&` inside strings are written `\\u003c`, `\\u003e`, `\\u0026` (Go encoding/json's default). RFC 8785 writes them raw. The key-rotation message does not escape them.",
			"absent_fields":   "Optional fields are omitted when empty, never `\"\"` or `null`; an empty list is `[]`.",
			"numbers":         "No field in these signing bases is a number, so RFC 8785's number serialisation never arises.",
			"why":             "The format is what production signed before it was written down. Thousands of artifacts are signed with keys on their authors' machines and cannot be re-signed, so changing the bytes to RFC 8785 would invalidate every one of them.",
			"markdown_family": "Posts and comments are not JSON: their base is the canonicalized markdown file minus the type's unsigned frontmatter lines, with no escaping (signing-base.md §4).",
		},
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rotatedChain records the rotation through the real writer on a scratch site
// and returns the chain it published.
func rotatedChain(t *testing.T, domain, created string, from, to *testKey, transition, at string) *site.KeyHistoryBlock {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".well-known"), 0o755); err != nil {
		t.Fatal(err)
	}
	wk, _ := json.Marshal(map[string]string{"version": generator, "public_key": from.pub, "created": created})
	if err := os.WriteFile(filepath.Join(dir, ".well-known", "polis"), wk, 0o644); err != nil {
		t.Fatal(err)
	}
	s := storage.At(dir)
	if _, err := site.WriteGenesisKeyHistory(s); err != nil {
		t.Fatal(err)
	}
	if err := site.RecordKeyRotation(s, to.pub, transition, at, ""); err != nil {
		t.Fatal(err)
	}
	chain, err := site.LoadKeyHistory(s)
	if err != nil || chain == nil {
		t.Fatalf("load chain: %v", err)
	}
	return chain
}

// ---------- the tests ----------

// TestPublishedVectorsMatchTheCode is what keeps the published vectors true:
// it rebuilds every vector from the signing and verifying code and fails on any
// difference from the file.
//
// ⛔ If an existing vector's signing_base or signature moved, the format broke —
// every published artifact of that type stopped verifying. Put the code back.
// Regenerate (POLIS_UPDATE_TEST_VECTORS=1) only for a vector you added or a
// change to its prose.
func TestPublishedVectorsMatchTheCode(t *testing.T) {
	got := build(t)
	if os.Getenv(updateEnv) == "1" {
		if err := os.WriteFile(vectorsPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatalf("read %s: %v (%s=1 writes it)", vectorsPath, err, updateEnv)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from what the code produces.\n%s\nIf only prose or a new vector changed, regenerate with %s=1; if an existing signing_base or signature moved, the signed format changed: fix the code.",
			vectorsPath, firstDifference(want, got), updateEnv)
	}
}

func firstDifference(want, got []byte) string {
	wl, gl := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("line %d:\n file: %s\n code: %s", i+1, w, g)
		}
	}
	return "(no line differs; whitespace at the end)"
}

// TestPublishedVectorsVerifyAsPublished reads the file as a stranger would and
// checks each signature against its stated key and signing base with only the
// envelope, so the file is self-consistent independently of how it was built.
func TestPublishedVectorsVerifyAsPublished(t *testing.T) {
	data, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	keys := map[string]keyDoc{}
	for _, k := range doc.Keys {
		seed, _ := hex.DecodeString(k.Seed)
		if len(seed) != ed25519.SeedSize {
			t.Fatalf("%s: seed is %d bytes", k.Name, len(seed))
		}
		sum := sha256.Sum256([]byte(k.Label))
		if !bytes.Equal(seed, sum[:]) {
			t.Errorf("%s: seed is not SHA-256 of its label", k.Name)
		}
		pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
		if hex.EncodeToString(pub) != k.Raw {
			t.Errorf("%s: public key does not follow from the seed", k.Name)
		}
		keys[k.Name] = k
	}
	if len(doc.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	types := map[string]bool{}
	for _, v := range doc.Vectors {
		types[v.Type] = true
		k, ok := keys[v.Key]
		if !ok {
			t.Fatalf("%s: unknown key %q", v.Name, v.Key)
		}
		raw, _ := hex.DecodeString(k.Raw)
		pre := preimage([]byte(v.SigningBase))
		if hex.EncodeToString(pre) != v.Preimage {
			t.Errorf("%s: sshsig_preimage_hex is not the pre-image of signing_base", v.Name)
		}
		sig, _ := hex.DecodeString(v.Ed25519Signature)
		if !ed25519.Verify(ed25519.PublicKey(raw), pre, sig) {
			t.Errorf("%s: ed25519_signature_hex does not verify", v.Name)
		}
		if ok, err := signing.VerifySignature([]byte(v.SigningBase), []byte(k.PublicKey), v.Signature); !ok || err != nil {
			t.Errorf("%s: signature does not verify against %s: %v", v.Name, k.Name, err)
		}
	}
	for _, want := range []string{"pub.polis.post", "pub.polis.comment", "pub.polis.license", "pub.polis.follow", "pub.polis.tag", "blessed.json", "pub.polis.attestation", "pub.polis.actor", "key-rotation"} {
		if !types[want] {
			t.Errorf("no vector for %s", want)
		}
	}
	if !strings.Contains(string(data), `\\u0026`) || !strings.Contains(string(data), `\\u003c`) {
		t.Errorf("the vectors no longer include an escaped-character case")
	}
	if len(doc.Handover.Resolution) == 0 {
		t.Errorf("no key-handover resolution cases")
	}
}
