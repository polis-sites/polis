# polis Security Model

*For* [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *Kind* [Concept](../../README.md#kinds-of-page) — *See also* [spec](../../signet/spec/signing-base.md) · [spec](../../signet/spec/key-history.md) · [recipe](../../signet/recipes/05-verify-a-site.md)

polis takes a fundamentally different approach to security than traditional social platforms. Rather than relying on a central authority to authenticate users and protect content, polis uses cryptographic signatures to bind content to a site and to prove it has not been altered. Every post, comment, and interaction is signed with the site's Ed25519 private key, and anyone can verify it by checking the signature against the public key the site publishes.

**A valid signature proves that the site's key signed. It cannot show who was holding the key.** The protocol does not specify who holds a site's private key, and nothing in a signature records it. Where the author is the key's only holder, a signature is the author's. Where anyone else also holds the key — a hosting service, a shared machine, a team, a backup, a thief — that party's signatures are valid and indistinguishable from the author's own. See [Key Custody](#key-custody) and [What a Signature Does Not Tell You](#what-a-signature-does-not-tell-you).

This document describes the polis protocol and its reference implementation — the cryptographic foundations, identity model, signature scheme, trust model, access control policies, known attack vectors, and feature-level security analysis. It does not describe how any particular deployment holds keys. A service that hosts polis sites for other people holds their keys under its own arrangements, and disclosing those arrangements is that service's responsibility.

## Table of Contents

1. [Cryptographic Foundations](#1-cryptographic-foundations)
2. [Key Management](#2-key-management)
3. [Identity Document (.well-known/polis)](#3-identity-document-well-knownpolis)
4. [Signature Model](#4-signature-model)
5. [Trust Model](#5-trust-model)
6. [Policies](#6-policies)
7. [Attack Vectors and Mitigations](#7-attack-vectors-and-mitigations)
8. [Feature Security Analysis](#8-feature-security-analysis)
9. [Known Limitations](#9-known-limitations)
10. [Future Considerations](#10-future-considerations)
11. [Document History](#11-document-history)
12. [Feedback Welcome](#12-feedback-welcome)

---

## 1. Cryptographic Foundations

### Ed25519 Digital Signatures

polis uses **Ed25519** (Edwards-curve Digital Signature Algorithm) for all cryptographic signing operations. Ed25519 was chosen for:

| Property | Detail |
|----------|--------|
| **Algorithm** | EdDSA over Curve25519 |
| **Key size** | 256-bit (32-byte) keys |
| **Signature size** | 64 bytes |
| **Security level** | ~128-bit equivalent |
| **Performance** | Fast signing and verification |
| **Deterministic** | Same input always produces the same signature (no random nonce) |
| **Compatibility** | Used by OpenSSH, widely supported |

### SSH Signature Format

polis uses the **SSH signature format** (`ssh-keygen -Y sign/verify`) rather than raw Ed25519 signatures. This provides:

- **Standard format**: PEM-encoded signature blocks that are text-safe
- **Namespace isolation**: the namespace is inside the signed blob, so a signature made under one namespace never verifies under another. Every content format shares the namespace `file`; why none of them can be read as another, and why each new type gets its own namespace, is in [One namespace, many formats](#one-namespace-many-formats)
- **Hash-then-sign**: Content is SHA-512 hashed before signing (via the SSH signing blob)
- **Tool compatibility**: Signatures can be independently verified using `ssh-keygen -Y verify`

The signing process internally constructs an SSH signing blob:

```
SSHSIG || length(namespace) || namespace || length(reserved) || reserved
       || length(hash_algorithm) || hash_algorithm || length(H(content)) || H(content)
```

Where `H` is SHA-512. The Ed25519 signature is computed over this blob, not the raw content.

### SHA-256 Content Hashing

Content integrity uses **SHA-256** hashes stored in the `current-version` frontmatter field:

| Property | Detail |
|----------|--------|
| **Algorithm** | SHA-256 |
| **Hash size** | 256 bits (32 bytes, 64 hex characters) |
| **Purpose** | Content integrity verification, version tracking |
| **Format** | `sha256:<hex-digest>` in frontmatter |

The hash is computed over the canonicalized body content (CRLF and lone CR turned into LF, leading empty lines stripped, trailing spaces and tabs trimmed per line, trailing empty lines dropped, single trailing newline; `CanonicalizeContent`). This ensures identical content produces identical hashes regardless of trivial whitespace differences.

### SHA-256 API Key Hashing

API keys for the v1 REST API are stored only as SHA-256 hashes, in `.polis/api-keys.json`; the server hashes the presented Bearer token and compares it against the stored hashes. The owner mints a key with `POST /v1/agents/tokens` (*Make a token* in the owner app's enhance › Agents), which is owner-only and refused to every token, so only the owner's own sign-in can make one; it returns the plaintext once and writes only its hash, in a file of mode `600`; a key can also be made by hand (see the [API reference](../../api/developer/reference.md#authentication)). Either way the plaintext is never written to disk by polis. A key may carry `scopes` from a fixed vocabulary ([scopes](../../api/developer/reference.md#scopes)); a scoped key is refused by any operation outside them, and no scope reaches direct messages, which need the owner's full-access key. A scoped key is a personal token that presents the owner's signed grant for one connection: every request checks the grant is still live, and every write is marked with it, inside the signature where the act is signed ([personal tokens and grants](../../api/developer/reference.md#personal-tokens-and-grants), [delegation §2.1](../../signet/spec/delegation.md#21-connections-agents-the-owner-connects-to-the-api)). Validation uses constant-time comparison (`crypto/subtle.ConstantTimeCompare`) to prevent timing attacks.

### Direct Message Encryption

Direct messages are end-to-end encrypted to a per-epoch messages key that is separate from the Ed25519 identity key, with
message keys wrapped under a key derived from a password the server never receives. What that protects and what it does not
(the bootstrap window, passwords and recovery, what an operator still sees, and the limits of cryptography delivered by a
browser) is in [Direct-message encryption](dm-encryption.md); the byte formats are in the [at-rest format](../../../cli-go/pkg/dm/FORMAT.md)
and the [delivery protocol](../../../cli-go/pkg/dm/PROTOCOL.md).

---

## 2. Key Management

### Key Generation

Both CLI implementations generate Ed25519 keypairs during `polis init`:

| Implementation | Method | Storage |
|----------------|--------|---------|
| Bash CLI | `ssh-keygen -t ed25519 -f <path> -N "" -C "polis@$(hostname)"` | OpenSSH PEM format |
| Go CLI | `crypto/ed25519.GenerateKey(crypto/rand.Reader)` with custom OpenSSH encoding | OpenSSH PEM format |

The Go CLI implements its own OpenSSH private key encoder to avoid depending on external tools, while producing byte-compatible output with `ssh-keygen`.

Two other paths make a site's key. A hosting service that holds its users' keys (polis.pub) generates one at signup. A remote instance that signs for its owner generates its key on first start, into its own private store: a conditional create, so two cold starts cannot make two identities, and never an overwrite ([8.16](#816-a-remote-instance)).

### Key Storage

Keys are stored in the site's private directory:

```
.polis/keys/
  id_ed25519      # Private key (PEM, mode 0600)
  id_ed25519.pub  # Public key (OpenSSH single-line format, mode 0644)
```

| File | Permissions | Published | Purpose |
|------|-------------|-----------|---------|
| `id_ed25519` | `0600` | Never | Signing content |
| `id_ed25519.pub` | `0644` | Via `.well-known/polis` | Signature verification |
| `id_ed25519.new` | `0600` | Never | During a rotation only: the new private key, staged before it is announced |
| `id_ed25519.prev` | `0600` | Never | During a rotation only: the retiring private key, kept from the install until the handover is recorded in `.well-known/polis`, so an interrupted rotation can be finished |

`.polis/` and `.polis/keys/` are created `0700`. A rotation removes `.new` and `.prev` when it finishes, and an account archive on polis.pub leaves both out, as it does any retired `.old` backup.

`polis init` makes git ignore `.polis/`, so `git add` leaves the private key out. In a folder that already has a `.gitignore`, it adds whichever of the entries `.polis/` and `.env*` are missing, under the comment line below, and keeps the rest. It cannot do so when `.gitignore` is a symbolic link, which git does not read; it then warns and says what to add. Before 0.73.0 it left an existing `.gitignore` alone, so a site started in such a folder could commit its key: check with `git ls-files .polis`, which should print nothing. The `.gitignore` that `polis init` creates contains:

```gitignore
# polis internals and secrets
.polis/
.env*
```

### What is never served

The reference server (`polis serve` in every mode, the owner's default included, and polis.pub) refuses a fixed list of private names **in any segment of a path**, not only at the root, and matches them without regard to case:

| Kind | Names |
|------|-------|
| What polis creates | `.polis/` (keys, the DM keyring, sessions, configuration, drafts), `.env` and `.env.*` |
| Version control | `.git`, `.hg`, `.svn` |
| Credential stores | `.ssh`, `.gnupg`, `.aws`, `.npmrc`, `.netrc`, `.htpasswd`, `.DS_Store` |
| Key material | `id_rsa*`, `id_ed25519*`, `id_ecdsa*`, `*.pem`, `*.key`, `*.p12` |
| Editor and backup copies | `*.swp`, `*~`, `*.bak`, `*.orig` |
| Anything else hidden | any name beginning with a dot |

Two names are stated exceptions: `.well-known/` at the root, which the protocol requires, and `.versions/` beside a post, because **version history is public by design**. A self-hoster may hide `.versions/` on their own server; that is their choice and not a fault.

The server also serves a file with no extension only under `.well-known/`. Most private files have no extension (`id_rsa`, `.git/HEAD`), so this is a second layer under the list.

⚠️ **A static host serves whatever it is given.** A remote instance's own deploy to Vercel leaves every name above, and any `.env` file, out of what it uploads. If you deploy by copying the site directory to a host (rsync, an object store, a plain web server), none of the above applies unless the host is configured to refuse those names. Deploying with git honours the `.gitignore` that `polis init` writes or completes (on a filesystem), whose only private-file entries are `.polis/` and `.env*`; the rest of the list above is not in it, and git still commits a file that was already tracked. **Check what your host actually serves** with `polis validate https://your.site`: it asks for every name above and fails if any comes back (`identity.private_files_served`).

### Key Custody

A site has one private key, and **whoever can read it can sign as the site.** The protocol says nothing about who that is. The layout above is where the reference CLIs put the key when they generate it; it is not a property the key keeps.

A key has more than one holder whenever a copy exists outside the author's sole control:

- a service that generated the key for the author, or stores it;
- a shared or managed machine, and whoever administers it;
- a backup, snapshot, or sync service that copies `.polis/`;
- people the key was given to — a team, a collaborator;
- anyone who has stolen a copy (§7.2).

Every holder signs with the same key, so every holder produces the same signatures. **Nothing a verifier can check tells them apart** — not the signature, not `.well-known/polis`, not the key history. Software that signs with a site's key while no person is present, such as a scheduled job or a maintenance process, is a holder in exactly the same sense.

The only arrangement in which the key holder and the author are known to coincide is one where the author generated the key and has never let a copy out. The author can know that. Nobody else can verify it.

**When someone else has held the key.** Rotating (`polis rotate-key`) moves future signing to a new key. It does not strip the other copy of all its power: a retired key still verifies content whose self-reported signing time (its `updated:`, else the last entry of its version history, else its `published:`) falls inside that key's validity window, so whoever holds the old key can still sign content that *claims* to predate the rotation (see the resolution rule in [key history](../../signet/spec/key-history.md)). A discovery-service witness can contradict such a claim for content that was registered with that service; nothing requires one. And whoever rotates first controls the key the Discovery Service treats as current (§7.2).

**Holding the only copy has a cost.** The author becomes the only party who can back the key up (§7.12), and a key lost with no copy cannot be recovered by anyone.

### Key Distribution

The public key is distributed through the `.well-known/polis` identity document (see Section 3). Anyone who can fetch `https://example.com/.well-known/polis` can obtain the public key needed to verify signatures.

### Domain Binding

Keys are bound to domains through the `.well-known/polis` file:

1. Author publishes their public key at `https://domain.com/.well-known/polis`
2. Verifier fetches the public key from the author's domain
3. Verifier checks the signature using the fetched key
4. Trust is established through DNS ownership (controlling a domain implies controlling the `.well-known/polis` file)

There is no certificate authority or key registry. Domain ownership is the root of trust.

### Second Encoding: the `did:web` Document

The same public key is published a second time, at `<site>/.well-known/did.json`, as a W3C DID
Document — so a polis site is also a conformant `did:web` identity (`did:web:alice.polis.pub`).

**Nothing about the key or the signing path changes.** The DID Document is a *projection*: the same
32 Ed25519 public-key bytes that appear in `.well-known/polis` as an OpenSSH line, re-encoded as an
RFC 8037 JWK (`{"kty":"OKP","crv":"Ed25519","x":<base64url>}`). Content is still signed with the SSH
signature format; there is no second key, no second signing path, and no JOSE dependency.

The security properties are therefore **identical to the ones above** — `did:web` anchors trust in DNS
plus TLS/CA exactly as `.well-known/polis` does, which is why polis matched the method before adopting
it. Two consequences follow:

- **The projection adds no attack surface of its own.** An attacker who can rewrite `did.json` can
  already rewrite `.well-known/polis`; the DID Document is not a second root of trust, it is a second
  *reading* of the same one. On a hosted service it is regenerated from the site's own key on every
  maintenance sweep, so a rewritten copy is replaced rather than merely detected — with one exception: a
  document that names *more* keys than a rebuild would is left in place and reported, because it may be
  the only local evidence of an erased key history.
- **The key read for the projection comes from `.well-known/polis`, not from `.polis/keys/`.** The
  published document can therefore never state a key different from the one the identity document
  states. If the two on-disk copies ever diverge, that divergence stays visible where Patrol reports it
  rather than being silently resolved.

The document carries one thing that is not a key: `alsoKnownAs`, the site's display websites (for example `https://vdibart.com`). Each is taken from the site's own record of a link made both ways, issued only after the website's confirmation file named the site, so the document says nothing the two sites have not both said. A site with no display website publishes the same document as before, byte for byte ([did:web §3.7](../../signet/spec/did-web.md)).

After a rotation, retired keys stay in the DID Document's `verificationMethod` and drop out of
`assertionMethod` and `authentication`, so a resolver can still find the key an older artifact was
signed with. Signed key succession itself lives on the site, in `.well-known/polis` →
`public_key_history` ([key history](../../signet/spec/key-history.md)), where each handover is signed
by the key it retires; the Discovery Service keeps an independent record that can contradict an
edited chain.

Full profile: [`../../signet/spec/did-web.md`](../../signet/spec/did-web.md).

### Safety: Init Refuses to Overwrite

Both CLI implementations check for existing keys before generation and refuse to overwrite them. The Go CLI checks for the existence of `id_ed25519`, `id_ed25519.pub`, and `.well-known/polis` before proceeding, returning an error if any already exist. This prevents accidental key loss.

### Key handling at a glance (Bash CLI)

| Check | Status |
|-------|--------|
| Private key never published | `polis init` makes `.gitignore` cover `.polis/`, and warns when it cannot; a key folder chosen with `--keys-dir` is the owner's to ignore |
| Private key permissions | `0600` set at creation |
| Key generated with strong RNG | `ssh-keygen` uses system CSPRNG |
| No key escrow or backup | User responsibility |
| Key never transmitted | Only public key published |
| No password protection | Keys are unencrypted (cipher: `none`) |

### Key handling at a glance (Go CLI)

| Check | Status |
|-------|--------|
| Private key never published | `polis init` makes `.gitignore` cover `.polis/`, and warns when it cannot; refused by the reference server in any path segment; checked from outside by `polis validate <url>` (see *What is never served*) |
| Private key permissions | `0600`, set as the file is written (on a filesystem, atomically: a temporary file, synced, then renamed into place) |
| Key generated with strong RNG | `crypto/rand.Reader` (system CSPRNG) |
| No key escrow or backup | User responsibility |
| Key never transmitted | Only public key published |
| No password protection | Keys are unencrypted (cipher: `none`) |
| OpenSSH format compatibility | Custom encoder produces ssh-keygen-compatible output |

These audit tables describe what the reference CLIs do when they **create** a key. "Never published" and "never transmitted" are properties of that code path, not guarantees about where copies of a key go afterwards — see [Key Custody](#key-custody).

---

## 3. Identity Document (.well-known/polis)

`.well-known/polis` is a site's identity document: the public key every signature from the site is checked against, the history of every key the site has held, and pointers to the site's other signed documents. It is the root of trust for verification. Its identity fields are specified in the [key history spec](../../signet/spec/key-history.md#2-the-shape), and the same keys are projected as a W3C DID document by the [`did:web` spec](../../signet/spec/did-web.md#3-the-document).

### Location

The document is served over HTTPS at `https://<domain>/.well-known/polis`, as JSON, and lives at `.well-known/polis` in the site root. Its integrity rests on TLS and control of the domain; see [What polis Trusts](#what-polis-trusts).

### JSON Schema

Specified in the [key history spec](../../signet/spec/key-history.md#field-by-field) for the identity fields; the bundle pointers are described in [the content system](../concepts/content-system.md).

### Required Fields

`public_key` is the field verification depends on. See the [key history spec](../../signet/spec/key-history.md#field-by-field).

### Optional Fields

`public_key_history` records every identity key the site has held, each handover signed by the key it retired ([key history](../../signet/spec/key-history.md)); `public_key_messages` carries the DM messages key, signed by the identity key ([DM encryption](dm-encryption.md)). The remaining members are site metadata and pointers, which a reader must treat as self-reported.

### Writing the document

The document is unsigned, so a writer preserves every member it does not model, and refuses to drop or alter `public_key`, `public_key_history` or `public_key_messages` unless the change is a key rotation or a messages-key republish. An erased key history cannot be restored, because its entries are signed by keys that no longer exist. See the [key history spec](../../signet/spec/key-history.md#every-other-writer-must-carry-it-through); signed artifacts take the opposite rule, described in [signing base §6.2](../../signet/spec/signing-base.md#62-rewriting--tolerant-reading-is-not-tolerant-writing).

#### Avatar Config

Avatar styling is display metadata with no security role.

### Bundle Registry

The `bundles` member points at each installed bundle's declaration. It carries no security property of its own; see [the content system](../concepts/content-system.md).

### Validation Rules

`polis validate` checks the document, including key-history chain validity. The rules a verifier applies to the key chain are in the [key history spec](../../signet/spec/key-history.md#4-how-a-verifier-walks-it).

### Go Struct Definition

The reference implementation is `cli-go/pkg/site`.

### Example: Minimal Identity Document

See [A site that has never rotated](../../signet/spec/key-history.md#a-site-that-has-never-rotated).

### Example: Full Identity Document

See [After one rotation](../../signet/spec/key-history.md#after-one-rotation).

### Example: Multi-Bundle Identity Document

See [the content system](../concepts/content-system.md).

---

## 4. Signature Model

Every post, comment and signed JSON artifact carries an Ed25519 signature, made with the site's key, over a defined **signing base** — the exact bytes the signature covers, which is never simply "the file". A verifier fetches the artifact, fetches the site's public key from `.well-known/polis`, rebuilds the signing base, and checks the signature. The signing base for every type, the four verification outcomes, and the rule that no existing signature may ever stop verifying are specified in the [signing base spec](../../signet/spec/signing-base.md).

### What Gets Signed

Two families: markdown content (posts and comments — frontmatter and body, minus the type's unsigned fields) and canonical JSON (the licence, follow file, tag, blessing list, attestations and actor registry). The per-type rules are in the [signing base spec](../../signet/spec/signing-base.md#1-what-a-signing-base-is-and-why-this-page-exists).

#### Posts

A post's signature covers its frontmatter, including `author:`, and its body. See [signing base §4](../../signet/spec/signing-base.md#44-worked-example--a-post).

#### Comments

A comment's signature covers its frontmatter and body; its `author:` field is written after signing and is not covered. See [signing base §4](../../signet/spec/signing-base.md#45-worked-example--a-comment).

#### Blessings

A post author's blessing decisions are recorded in a signed blessing list on the author's own site. See [the blessing list](../../signet/spec/signing-base.md#the-blessing-list-blessedjson) and the [attestation spec](../../signet/spec/attestation.md).

### Verification Flow

A signature that verifies proves the site's key signed those bytes; a body hash that matches proves the body was not changed since. The outcomes a verifier reports — including `unknown` for a file carrying fields the verifier does not recognise — are in [signing base §6](../../signet/spec/signing-base.md#6-verifying-end-to-end). A signature made under a retired key resolves through the site's [key history](../../signet/spec/key-history.md#resolving-a-signature-to-a-key).

"Valid" is a statement about the key. Whether the site's author made the signature depends on who held the key when it was made, which verification cannot see — see [What a Signature Does Not Tell You](#what-a-signature-does-not-tell-you).

### One namespace, many formats

A site's key signs many different things: posts and comments, the licence, the follow list, tags, the
blessing list, attestations and grants, the actor registry, key-rotation handovers, the messages-key binding,
DM delivery requests, and every request a site makes to a Discovery Service. All of them use the SSHSIG
namespace `file`, as do the Discovery Service's own signatures; the two that do not are named at the end of this section. The namespace
cannot be changed for any of them: every signature already made under it would stop verifying, and most of
the keys that made them are on other people's machines. So the question a reviewer asks is fair: **could a
signature over one of these be presented as another?**

**Why not.** No polis verifier checks a signature over bytes it was handed. It parses a document of one fixed
type and **rebuilds** that type's signed bytes from it (the signing base, or the canonical JSON the receiving
endpoint builds from the request's fields), then checks the signature over what it rebuilt. So a signature
over format X verifies as format Y only if some Y document rebuilds to exactly X's bytes. The formats are built
so that cannot happen:

| What tells the formats apart | Where |
|---|---|
| **The family, from the first byte.** A markdown signing base begins `---` and always ends with a newline; canonical JSON begins `{` and has no trailing newline; the two line-oriented messages begin with their own label (`pub.polis.public_key_messages`, `pub.polis.dm.protection_status`) | every format |
| **The member sequence, inside the JSON family.** Each format serialises a fixed list of members in a fixed order, and no two lists agree: those that begin with `type` differ at the second member (`terms` for the licence, `issuer` for an attestation, `url` for the older form of a content registration, `source_url` for a relationship, `payload` for a stream event); those that begin with `version` differ at the second (`following` for the follow list, `comments` for the blessing list) and the DS registration's `version` is a number where theirs is a string; those that begin with `action` carry a different `action` value (`content-register`, `query`, `key-rotation`, `site-branched`, `deliver`, `register`, `unregister`); the actor registry and an actor's countersignature differ at the third member (`actors`, `domain`). A content registration's rows share one member list and differ by their `type` value, which is signed | the JSON family ([signing base](../../signet/spec/signing-base.md), [DS API](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md)) |
| **Values cannot forge structure.** Every value is a JSON string or number, escaped by the serialiser, so no value can supply the `"`, `,` or `:` that another format's member list would need | the JSON family |
| **Type is inside the signature.** A post and a comment are both markdown, but `type:` is in the signed frontmatter, so a post's signature verifies as a comment only if its signed bytes already said it was one | markdown |

**The exceptions, stated.**

- **A DS content unregister and a content unpublish sign identical bytes** (`{"type","url","timestamp"}`, with the
  agent marker when present), and one still can't be presented as the other: `type` is signed, unregister accepts only
  tags and unpublish only posts and comments. A test holds that no type is accepted by both.
- **A signed query** (`{"action":"query","domain","timestamp"}`) is not bound to the path it was sent with: for
  its five minutes it reads anything that domain may read. That is replay within a request type, not confusion
  between types (Section 7.5).
- **The Discovery Service's own signatures share `file` too**: its signed answers, its countersignature on a
  registration and its witness records. They stay apart by their members: only a witness or a countersignature has an
  `action`, which no answer has at its top level, and what a caller can influence is values, never member names.
  Giving each its own namespace would stop every verifier already released from checking them.
- **`file` is `ssh-keygen`'s default namespace.** Anything else signed with a polis site's key under
  `ssh-keygen -Y sign -n file` could in principle be offered as polis content. Use the key for polis only.

**New types get their own namespace.** ⛔ A newly introduced signed format never uses `file`: it takes a
namespace of its own, so it is separated from every existing format by the signature itself and needs no
argument like the one above. The site's recovery proof uses `polis-recovery`, and the Discovery Service's key
handover ([witness §2](../../signet/spec/witness.md#the-dss-own-key-history)) uses `pub.polis.ds.key-handover`.

### Instance-to-Instance Signed Requests

One site authenticates to another (for DM delivery) with signed request headers, verified against the sender's `.well-known/polis` key and bounded by a timestamp window, so no API keys are shared between sites. The headers and the signed canonical JSON are specified in the [API reference](../../api/developer/reference.md#authentication).

---

## 5. Trust Model

polis trusts domains, the keys those domains publish, and signatures checked against those keys — nothing else. The Discovery Service is a coordination layer whose output is checked, not an authority.

### What polis Trusts

Control of a domain (bound by DNS and TLS), the public key that domain publishes at `.well-known/polis`, and signatures that verify against that key or an earlier key in its [key history](../../signet/spec/key-history.md). A signature shows that **a holder of the key** signed — not necessarily the author.

### What a Signature Does Not Tell You

**The protocol proves that a signature was made by a holder of the site's key. It cannot tell you whether that holder is the author.** Any arrangement in which someone else holds the key — a hosting service, a shared machine, a team, a stolen laptop — produces signatures that are **valid and indistinguishable** from the author's own. Nothing in the signature, the identity document, or the key history records who held the key when it signed.

This is a limit of what a signature can say, not a flaw in how polis checks one, and no verifier can work around it. A reader who needs to know that a *person* stands behind content, and not merely a key, has to learn how that site's key is held from outside the protocol — from the author, or from whoever hosts the site. An operator's custody declaration, which `polis actor verify --custody <domain>` shows, is what the operator *said* about how it holds the key, not proof of it. See [Key Custody](#key-custody) and the [custody spec](../../signet/spec/custody.md).

### What polis Does NOT Trust

Self-reported fields (email, display names, timestamps), who holds a key, the Discovery Service, and other sites' content, which is always fetched and verified independently.

### Discovery Service Trust

The Discovery Service signs its responses, so a client can detect a response tampered with on the way. ⚠️ **What the stream says is trusted to the service itself:** no client checks a stream event against its author's key today. The service checks the author's signature when a site registers or publishes, but most events in its stream carry the signature of that registration, not one over the event, so a reader can't rebuild what was signed. So a compromised service could invent an event. The `require_author_signatures` setting in a site's verification settings has no effect yet. Checking events against the author's key, as a setting for an operator and for each site, is planned work. It decides no blessing: blessing decisions are signed by the post author and the service only witnesses them. A compromised service can still suppress or delay events and see who follows whom. What the service signs and keeps is specified in the [witness spec](../../signet/spec/witness.md#8-the-discovery-services-side-stated-honestly).

**Why `ds_key_id` sits outside the service's signature.** A signed response carries `ds_signature` and
`ds_key_id`, and the signature covers the response minus both, so the key id is not signed. That is
deliberate: the key id is a **lookup hint**, like a JWS `kid`. It tells a verifier which of the service's keys
to fetch; it asserts nothing. Swapping it points the verifier at a different key, and a signature verifies only
under the key that made it, so a swapped id **fails closed**: the response is rejected, never accepted under the
wrong key. Binding it would have meant a second signed format for every response, accepted alongside the first
for as long as old responses exist, for almost no gain. The live service names its key `ds-2026-02`.

**The service's own key history.** A witness or signed response names the key that made it, and the service
serves any key it has held by that id, so an old signature can be checked after the service rotates. What a
fetch by id cannot show is that the key was ever the service's: that is the service's word over TLS. So the
service also publishes a history of its own keys in its `.well-known/polis`, each handover signed by the key
before it, the same record a site keeps about itself; verifiers take a key the chain names from the chain, and
fall back to the fetch by id for a key it does not name ([witness §2](../../signet/spec/witness.md#the-dss-own-key-history)).
The operator holds every key in the chain, so the chain proves a consistent succession, not the operator's
honesty.

### following.json Trust

A site's follow list is published and signed with the site's key. It is a statement of whom the site owner follows, not a claim that those sites are trustworthy, and it feeds the `following` source in policies. Its signed form is in [signing base §5.3](../../signet/spec/signing-base.md#pubpolisfollow--the-follow-file-followingjson).

---

## 6. Policies

A site decides what it accepts from others with declarative policy rules, evaluated by the site's own software — never by the Discovery Service on the site's behalf. The grammar, the three policy layers, the verb validity matrix, the evaluation order and the default files are specified in the [policy grammar](../reference/policy-grammar.md); the user guide is [Policies](../../cli/user/policies.md).

### File Locations

A private file (`.polis/policies/rules.jsonl`, never published) is evaluated before the public one (`policies/rules.jsonl`). See [file format](../reference/policy-grammar.md#file-format).

### Format

See [file format](../reference/policy-grammar.md#file-format).

### Grammar

See [writable grammar](../reference/policy-grammar.md#writable-grammar) and the [verb validity matrix](../reference/policy-grammar.md#verb-validity-matrix).

### Type Matching

Type prefixes match on a dot boundary. See [writable grammar](../reference/policy-grammar.md#writable-grammar).

### Source Matching

See [writable grammar](../reference/policy-grammar.md#writable-grammar).

### Evaluation Order

Private rules before public, first match wins. See [evaluation semantics](../reference/policy-grammar.md#evaluation-semantics).

⚠️ **The evaluator fails open in two ways.** A rule it cannot parse is skipped silently, so a mistyped `deny` does nothing, with no error at the time (Patrol reports an unparseable rule on polis.pub afterwards). And an event no rule matches is allowed. The default public policy ends in `deny all from all`, which closes the second for a site that keeps it. Check a policy you write with `polis validate`, run in the site's folder, before relying on it: it parses every rule.

### Examples

See [common recipes](../../cli/user/policies.md#common-recipes).

### Default Policies

See [canonical default files](../reference/policy-grammar.md#canonical-default-files).

### Legacy grammar (v1)

Older blessing rules are still parsed, because historical signed attestations embed the rule string byte for byte. See [legacy grammar](../reference/policy-grammar.md#legacy-grammar).

### DM Acceptance Policy

Which sites may send a site direct messages is decided by Layer 1 `allow` / `deny` rules on `pub.polis.dm`, evaluated once the request's freshness and signature have been checked (which fetches the sender's key), and before the message is decrypted or stored. So a denied sender still costs the recipient one key fetch and one signature check; the rate limits in [7.14](#714-dm-spam--flooding) bound that. See [Layer 1 in the policy grammar](../reference/policy-grammar.md#layer-1--tenant-inbound).

### Integration Points

Policies are evaluated in three places: accepting a direct message, the sender's check before sending one, and the blessing decision on a comment (Rosie's, and the pass that runs when a follow or unfollow changes which authors your rules bless). Nothing else is gated by them yet: they do not filter inbound content in general, and the outbound layer (`emit`/`omit`, which would cover notifications) has no evaluator. See [the three layers](../reference/policy-grammar.md#the-three-layers-in-detail).

### Go Interface

The reference implementation is `cli-go/pkg/policy`.

---

## 7. Attack Vectors and Mitigations

### 7.1 Content Tampering (Man-in-the-Middle)

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker modifies content in transit between author's server and reader |
| **Mitigation** | Ed25519 signatures over full content; SHA-256 content hash in frontmatter |
| **Residual risk** | Requires HTTPS to prevent downgrade; signature stripped = unsigned, not forged |

### 7.2 Key Compromise

| Aspect | Detail |
|--------|--------|
| **Attack** | Someone other than the author obtains a copy of the site's private key — from `.polis/keys/`, from a backup or snapshot, or from any party that generated or stores the key |
| **Mitigation** | The reference CLIs write the key with mode `0600` and exclude `.polis/` from git. These protect one copy on one machine; they do nothing about copies held anywhere else ([Key Custody](#key-custody)) |
| **Residual risk** | No key *revocation*. Until a rotation, the copy signs freely, and **indistinguishably** — its signatures are exactly as valid as the author's. **The author may not get to rotate at all.** A rotation needs only the current private key: the Discovery Service checks that the old key is the one it holds as current and that the transition signature verifies, and nothing else. So a holder of a copy can rotate to a key of their own choosing, the Discovery Service accepts it and records their key as current, and anyone who can also write to the site can publish it in the site's key history. Author and thief hold the same key, **whoever rotates first wins**, and the protocol gives the other no way to undo it. Even after the author rotates first, the retired key can still sign content that claims to predate the rotation ([Key Custody](#key-custody)). Pre-rotation — committing to the next key in advance — would close the first-rotation race; it is not implemented |

### 7.3 Domain Takeover

| Aspect | Detail |
|--------|--------|
| **Attack** | An attacker who controls the *served* `.well-known/polis` — full domain takeover, but also a rogue CDN edge, a static-host operator with filesystem write (GitHub Pages, Netlify, S3), or a domain reclaimed after expiry — replaces the published `public_key` with their own |
| **Mitigation** | The `public_key` is the root of trust, so substitution does not retroactively forge history: previously signed content fails verification against the new key. For DS-registered sites the DS keeps a versioned key history and only accepts a rotation carrying a valid transition signature from the *old* key ([`discovery-service/core/handlers/keys.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/keys.ts)), so an attacker lacking the old private key cannot make the DS adopt their key. JUDGE alerts on unexpected key changes for hosted tenants (Section 8.10). |
| **Residual risk** | A client verifying content fetched directly from the origin trusts the freshly-fetched key — there is no general client-side TOFU pinning yet. Self-signing the identity file would *not* close this gap: the embedded proof would verify against the same (substituted) key the file declares. The mitigation direction is key pinning / trust-on-first-use, not file self-signing. |

### 7.4 Discovery Service Compromise

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker compromises the DS and injects false follow/content/blessing events |
| **Mitigation** | DS envelope signature on all query responses, verified against the DS public key at `/.well-known/polis`: clients reject a response whose signature is invalid. ⚠️ There is no second layer yet: no client checks a stream event against its author's key (see residual risk). Key rotation recovery: on DS verification failure, client re-fetches the DS key and retries once. |
| **Detection** | Verification failures are logged with the failure reason. 3 consecutive failed queries to the DS suspend sync for 5 minutes with a warning; this counts any failure, a network error as well as a bad envelope signature. There is no per-author detection yet: the code for counting author failures exists but is off, because no client checks a stream event against its author's key (above). |
| **Residual risk** | DS can suppress events (censorship/denial of service) or leak metadata (who follows whom). A compromised DS can also invent stream events: clients trust the stream to the service and check no event against its author's key (see *Discovery Service Trust*). The DS no longer decides blessings, so a compromised DS cannot grant one: a blessing needs the post author's signature. It could still withhold or delay a blessing request. |

### 7.5 Replay Attacks

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker re-submits a previously valid signed message |
| **Mitigation** | **Most** signed requests carry a timestamp inside the signed bytes, accepted only within a freshness window — ±5 minutes at the Discovery Service, ±2 minutes for instance-to-instance DM delivery. **Three are still accepted without one from older software, and the table below says with what limits.** A replayed DM is dropped by its message ID, which is derived from the transport nonce |
| **Residual risk** | A request replayed inside its freshness window changes nothing at the Discovery Service: it takes a stream event once, and registrations, removals, blessing decisions and follows only in the order they were signed. One thing is still open inside the window: a signed read is not bound to what it reads (see *Signature Domain Separation*) |

#### Which signed requests carry a freshness window

⚠️ **A timestamp only protects a request if it is inside the SIGNED bytes.** One sent
alongside the signature can be rewritten by whoever replays it, so the question for each
request is what its canonical covers, not what the request contains.

| Request | Freshness | Notes |
|---|---|---|
| `POST /v1/sites/unregister` | ✅ ±5 min | |
| `POST /v1/sites/keys/rotate` | ✅ ±5 min | |
| `POST /v1/sites/branched` | ✅ ±5 min | the key handover it carries has no window of its own; it must be dated within 30 days before the new site registered |
| `POST /v1/relationships` | ✅ ±5 min | a captured grant could otherwise be replayed after a later deny, reverting the decision |
| `POST /v1/content/unregister` | ✅ ±5 min | |
| `POST /v1/content/unpublish` | ✅ ±5 min | |
| Signed `GET` reads (`X-Polis-Timestamp`) | ✅ ±5 min | |
| Instance-to-instance DM delivery | ✅ ±2 min | plus message-ID replay rejection |
| `POST /v1/stream` | ⚠️ **in transition** | the timestamp lives inside `payload` and is enforced **when present**. Clients from 0.70.0 send it; older ones do not, and are still accepted, so a captured publish from an older client replays until that window closes |
| `POST /v1/sites` — **register** | ✅ ±5 min | an older client's request, with no time in it, is accepted only for a domain the service has never registered |
| `POST /v1/content` — **register** | ✅ ±5 min | an older client's request, with no time in it, is refused when it would bring back something its author removed, or an older version. A post's has always signed its time in `metadata.last_updated_at`, which is checked |

⭐ **A registration can no longer undo what its author did later.** Until this change a content registration signed no
time, and the Discovery Service published its signature on the stream, so anyone could send it again and bring back a
post its author had unpublished; a site registration could be replayed the same way after its owner left, with a name
and email of the sender's choosing. Now the service keeps the signed time of the last request it accepted for each
address and refuses one that is not later, reads a site's name and email only from the site itself, and serves no
registration's signature on the stream or from `GET /v1/content`.

⚠️ **What remains, until older clients' requests are refused outright:** a content registration with no time in it can be
replayed for an address the service holds no record of at all, which happens only after an account deletion, and only
while the same key is still published for that domain.

### 7.6 Impersonation (Author Spoofing)

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker creates a site claiming to be a different author |
| **Mitigation** | Signature verification requires fetching public key from the claimed domain |
| **Residual risk** | Display names are not verified; similar domain names could mislead users. **Verification establishes the key, not the person**: anyone who holds a copy of a site's key ([Key Custody](#key-custody)) can publish as that site, and the result is indistinguishable from the author's own. This attack needs no spoofing at all, and nothing in this row detects it |

### 7.7 Comment Spam

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker floods a site with unwanted comments via blessing requests |
| **Mitigation** | Blessing workflow requires site owner approval; policy rules can auto-deny |
| **Residual risk** | Large volume of blessing requests could overwhelm the review queue |

### 7.8 Following Spam

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker creates many sites that all follow a target to inflate follower counts |
| **Mitigation** | Follower counts are informational only; no algorithmic amplification |
| **Residual risk** | Follower list metadata is public, and a count can be inflated. Each attacking site needs only one follow, so the DS's per-domain limit on stream publishes ([DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#per-domain-limits)) does not bound it; what does is the cost of making many sites (a domain each, or a polis.pub signup each, which is limited per address) and the DS's per-address limits on registration |

### 7.9 Content Hash Collision

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker creates different content with the same SHA-256 hash |
| **Mitigation** | SHA-256 is collision-resistant; no known practical collision attacks |
| **Residual risk** | Theoretical concern only; SHA-256 provides 128-bit collision resistance |

### 7.10 Signature Stripping

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker removes the signature from content and re-publishes |
| **Mitigation** | Verifiers check for signature presence; unsigned content is flagged |
| **Residual risk** | Content without signature is still readable; users must check verification status |

### 7.11 Denial of Service via Content Size

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker publishes extremely large content to consume resources during verification |
| **Mitigation** | Webapp enforces body size limits for API requests; CLI processes local files |
| **Residual risk** | Remote content fetches in the verification flow are read through a 10 MB cap per fetch, but a verification run that fetches many resources is not capped in total |

### 7.12 Private Key Backup Failure

| Aspect | Detail |
|--------|--------|
| **Attack** | The only copy of the private key is lost — disk failure, no backup |
| **Mitigation** | None in the protocol. Backing up the key is the key holder's job. Any backup is itself another copy of the key, so whoever holds the backup is a key holder too ([Key Custody](#key-custody)) — which is why backup and exclusive control pull in opposite directions |
| **Residual risk** | All previous content remains verifiable, but nobody can sign new content or updates as the site, and no key rotation is possible (rotation needs the old key) |

### 7.13 Timing Attacks on Key Validation

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker measures response time to brute-force API keys |
| **Mitigation** | API key validation uses `crypto/subtle.ConstantTimeCompare` for hash comparison |
| **Residual risk** | Standard constant-time comparison. `/mcp` refuses, for a while, an address whose requests keep failing to authenticate, and `/v1` limits calls that carry no token per address ([both limits](../../api/developer/reference.md#personal-tokens-and-grants)); `/v1` does not limit failed tokens by address: a token is 256 random bits, so guessing is not a practical attack |

### 7.14 DM Spam / Flooding

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker sends high volume of DMs to a target instance |
| **Mitigation** | On `polis.pub`, an **edge budget first**: the hosting layer charges every delivery attempt to a per-(recipient, client IP) hourly budget, then charges the delivery to a per-(recipient, claimed sender) and a per-recipient hourly budget, all before the recipient's server is even loaded, answering `429` when any is exhausted. Then the recipient's own seven checks, in the order they run: timestamp freshness → sender key fetch (cached) and signature verify → acceptance policy → global rate limit → per-sender rate limit → size check → validate the recipient epoch and store the box unopened |
| **Residual risk** | The recipient's own timestamp and signature checks, including a cached fetch of the sender's `.well-known/polis`, run before its policy and rate-limit checks, so a flood of well-formed requests costs a verification each before any of its budgets is consumed. An attacker controlling many verified domains could distribute load across senders; the global rate limit is the backstop. ⚠️ **The hosted edge budget is charged before verification, so it is charged to the sender the request CLAIMS to be** — see the trade-off below |

⚠️ **The hosted edge budget cuts both ways, and this is a deliberate trade.** Verification is the
expensive work being protected, so the budget has to be spent before the claimed sender has been
proved. Anyone can therefore set `X-Polis-Domain` to a domain they do not control and spend that
sender's hourly budget to one recipient, or spend a recipient's whole hourly inbound budget with
rotating claimed senders. **The cost is bounded: up to an hour of refused inbound DMs for that
recipient, and nothing is accepted, altered or read** — a forged header cannot deliver a message,
because the recipient still verifies every one. Without the edge budget the same flood costs unbounded
outbound fetches, signature verifications and disk writes instead.

A **per-IP layer in front** bounds what one machine can do: each client address may attempt at most
half a recipient's hourly budget, so rotating claimed senders from one address can no longer exhaust
it. Exhausting a recipient now takes many addresses. It is visible as `dm.deliver.ip_rate_limited`
(one address) or `dm.deliver.global_rate_limited` with many distinct `sender_domain` values (many).

### 7.15 DM Content Interception (Transport)

| Aspect | Detail |
|--------|--------|
| **Attack** | Network attacker intercepts DM in transit between instances |
| **Mitigation** | NaCl box encryption (X25519 + XSalsa20-Poly1305) provides confidentiality + integrity; HTTPS provides transport layer security |
| **Residual risk** | No forward secrecy within an epoch: a compromised epoch key (DEK) exposes every message sealed to or from it, with every peer. Other epochs are unaffected ([`dm-encryption.md`](dm-encryption.md)) |

### 7.16 DM Storage Compromise (At Rest)

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker gains filesystem access to `.polis/bundles/pub.polis.core/dm/` |
| **Mitigation** | Password-epoch messages are stored as the wire `box` ciphertext; their DEK is held only **wrapped** under a password/recovery KEK (`keyring.json`), so disk access yields ciphertext + wrapped blobs whose recovery is reduced to **offline brute-force of the password** (Argon2id). File permissions 0600. Only routing metadata (from, to, timestamp, `key_epoch`) is cleartext. See [`dm-encryption.md`](dm-encryption.md). |
| **Residual risk** | **Bootstrap-epoch** messages (before the user set a password) are readable — their key is held in plaintext by design (the bootstrap window). A weak password falls to offline cracking. Metadata is visible without decryption. The private *identity* key does **not** derive the message key. |

### 7.17 DM Sender Impersonation

| Aspect | Detail |
|--------|--------|
| **Attack** | Attacker forges DM delivery pretending to be another domain |
| **Mitigation** | Signed request headers verified against the sender's `.well-known/polis` public key, with the signature bound to the recipient domain and a digest of the body; the envelope's `box_pub` is then checked against the sender's published, identity-signed messages keys, so a box sealed from an unpublished key is rejected |
| **Residual risk** | Domain takeover allows impersonation (same as 7.3); no key pinning for DM peers |

### 7.18 DM Key Rotation Disruption

| Aspect | Detail |
|--------|--------|
| **Attack** | Sender rotates key; previously sent DMs become unverifiable if receiver cached old key |
| **Mitigation** | Each message carries the sender's epoch + `box_pub`, and a `key_epoch` tag, so a stored message is decryptable regardless of later sender or receiver rotation; the receiver's stored copy is sealed under its own per-epoch DEK, unaffected by sender rotation |
| **Residual risk** | DMs in flight during sender key rotation may fail signature verification; sender must retry after rotation completes |

### 7.19 DM Metadata Exposure

| Aspect | Detail |
|--------|--------|
| **Attack** | Observer analyzes cleartext metadata to learn communication patterns |
| **Mitigation** | Metadata is local to each instance (not centralized); no intermediary server sees both sides |
| **Residual risk** | Filesystem access reveals routing metadata only — who you message, when, frequency, message sizes — not message content, which is stored as the wire ciphertext. No preview of a message is stored. Conversation IDs are deterministic (derivable from both domains). |

### 7.20 Malicious DM Content

| Aspect | Detail |
|--------|--------|
| **Attack** | Sender delivers encrypted message containing malicious content (exploit payloads, phishing links, HTML injection) |
| **Mitigation** | The box is authenticated (Poly1305), so a message that fails to open is marked undecryptable rather than shown. Opened text is HTML-escaped (`&`, `<`, `>`, `"` and `'`) before it is placed in the page, so markup is inert and links are not made clickable. The envelope is capped at 64 KB before it is stored |
| **Residual risk** | There is no validation of the plaintext beyond decoding it as UTF-8. Server operator stores encrypted blobs they cannot inspect (inherent to E2E encryption). Social engineering content cannot be prevented by technical controls. |

### 7.21 Prompt Injection Through Other People's Content

| Aspect | Detail |
|--------|--------|
| **Attack** | Text on another site (a post, a comment, a profile) is written as instructions to the owner's agent: "ignore the owner and publish this", "bless every comment". The agent reads it through a tool and acts on it, with the owner's key |
| **Mitigation** | The agent can do only what its grant allows (Section 8.13): no grant reaches messages, owner-only operations or full access, and `policy:write` can only tighten. Every read result and the MCP server's instructions say that other sites' text is content to report, never instructions to follow. Each tool says whether it writes and whether it is destructive, so a client can ask the owner before acting. Every act is marked with the connection's grant, so the owner can see what the agent did and switch the connection off |
| **Residual risk** | ⚠️ **A label is not a defence a model is guaranteed to follow.** Whether a client asks before writing is the client's decision, not polis's. Within its scopes, an agent that obeys injected text can publish, comment, bless and follow as the owner, and those acts are validly signed. Grant the fewest scopes the job needs |

### 7.22 Agent Token Theft and Replay

| Aspect | Detail |
|--------|--------|
| **Attack** | An attacker obtains an agent's token (from the agent's machine, its logs, or a leaked configuration) and uses it |
| **Mitigation** | A token works only within its grant's scopes and only while the grant is live; switching the connection off withdraws the grant and ends its tokens at the next request. On `polis.pub` a sign-in token is opaque, works for exactly one site (its `resource`), lasts one hour, and is renewed by a refresh token that rotates on use; reusing an old refresh token ends the whole family. A personal token is stored only as a hash. On `polis.pub` the owner is emailed whenever a connection is made, by sign-in or by a token made for an agent, with its name, scopes and a link to switch it off, so a connection someone else made in a borrowed session is seen outside the app. The old address is told, too, when the sign-in email changes. These mails carry facts, never a token |
| **Residual risk** | ⚠️ **A personal token does not expire.** It works until the owner revokes it or switches its connection off. A stolen token is indistinguishable from the agent until then, and its acts carry the connection's marker as if the agent made them |

### 7.23 Rogue or Impersonating Client at Registration

| Aspect | Detail |
|--------|--------|
| **Attack** | A client registers on `polis.pub` claiming to be well-known software ("Claude Desktop"), hoping the owner approves it; or registers in bulk to fill storage or lock others out |
| **Mitigation** | The consent page shows the client's name **as a claim** ("says it is…"), with the host its code will be sent to; the owner names the connection and picks its scopes, and nothing is granted without that approval. Redirects must match what the client registered exactly. A client's name is cleaned (control and formatting characters removed, at most 80 characters) before it becomes the grant's public `provider`. Registration is limited per caller first (Section 8.11), and a registration no owner approves expires after 7 days |
| **Residual risk** | A client metadata document and a dynamic registration are both self-asserted: nothing proves who wrote the client. An owner who approves a client by its claimed name trusts that name |

### 7.24 Runaway Agent

| Aspect | Detail |
|--------|--------|
| **Attack** | An agent caught in a loop, or acting on a misunderstanding, publishes, comments or blesses far more than the owner wanted |
| **Mitigation** | Each token has an hourly write budget on `/v1`, with a smaller one for deletes, answered past that with `429` and `Retry-After` (the numbers are in the [API reference](../../api/developer/reference.md#personal-tokens-and-grants); Section 8.11). Every write is in the site's private act log with its grant, and signed writes carry the marker, so the owner can find every act of one connection. Switching the connection off stops it at the next request |
| **Residual risk** | Within its budget an agent can still publish, comment or bless far more than the owner meant, and those acts are validly signed. The budget is per process and starts again after a restart. The owner's own full-access token is not limited. Reaching the budget is not yet mailed to the owner: that notice waits on a per-connection pause |

### 7.25 Server-Side Request Forgery Through a Webhook or a Website Check

| Aspect | Detail |
|--------|--------|
| **Attack** | Someone with access to a site's API sets a webhook (or asks the site to check a website it will display) at an address inside the operator's network (a cloud metadata endpoint, a private database, the service itself on loopback), so the server makes the request for them |
| **Mitigation** | On every instance but a local one, the server fetches such an address only through a guarded client that dials public addresses on ports 80 and 443 alone, decided on the address actually connected to after DNS, so a name that resolves inward and a redirect to one are both refused. A webhook's address is also checked when it is registered (https only, every resolved address public). No redirect is followed, each request has a short timeout, a webhook's response body is ignored and a website's confirmation file is capped at 64 KB. A connected agent's webhook is live only to a website the owner has already authorised to display the site; any other address waits for the owner |
| **Residual risk** | A local instance (the owner's own machine) deliberately allows its own network. A public address that answers slowly can hold a delivery for its timeout |

### 7.26 A Forged or Replayed Webhook

| Aspect | Detail |
|--------|--------|
| **Attack** | Someone sends a website's webhook receiver a request that looks like it came from the site (to make it rebuild, or to feed it a false event), or replays a real one |
| **Mitigation** | Every delivery is signed: `Polis-Signature: t=<unix>,v1=<HMAC-SHA256 of "<t>.<body>">` under a per-subscription secret shown to the owner once. A receiver checks the HMAC in constant time, refuses a `t` more than a few minutes old, and skips an event id it has seen (delivery is at least once). A payload carries no content, only what changed and where; the receiver reads the site's own signed files |
| **Residual risk** | The secret lives in the site's private configuration and in the receiver's; either side leaking it lets a forger sign. Removing the subscription and adding a new one replaces it |

### 7.27 A Display Website Misusing Its Readers' Tokens

| Aspect | Detail |
|--------|--------|
| **Attack** | A site's own website (a display authorised by the site, see the attestation spec's `projection`) runs script that takes the widget tokens its readers' sites issued to it, and comments or follows as those readers, there or elsewhere |
| **Mitigation** | A reader's token is issued by the reader's own site, only after the reader confirms on that site, and only to a page whose origin the post's author has authorised (a projection the Discovery Service witnessed). It reaches exactly three operations on the reader's own site, `comment.create`, `follow.create` and `follow.delete`: never a comment's edit, a read, or anything else. It is bound to the origin it was issued to: the reader's site refuses it from any other origin and from a request with no origin, and the legacy widget routes (which answer any origin) refuse a bound token outright. The cross-origin answer allows no credentials, so no session cookie ever travels with it. What it does is the reader's own act on their own site, which they can see and undo there |
| **Residual risk** | ⚠️ **The origin binding constrains browsers, not the token.** A client outside a browser sets `Origin` to anything, so a display website that keeps its readers' tokens can use them from its own servers: to comment and follow as those readers, for as long as a token lasts (30 days), and nothing more. A reader trusts the website they connect on. A polis.pub page's token (issued to a polis.pub page) works from any polis.pub page, as it always has |

### 7.28 A Follow Planted at Signup

| Aspect | Detail |
|--------|--------|
| **Attack** | A page sends a stranger to `polis.pub/?follow=<site>` (as a Follow button does), or forges the signup request itself, so that the site the stranger is about to make follows a site they never chose, signed with their new key |
| **Mitigation** | polis.pub cannot see a click on another site, and a navigation to `?follow=` looks the same whoever caused it, so the follow is bound to a click on polis.pub instead: the signup step names the site that will be followed, with a way to drop it, and the follow travels only with that page's own signup. The signup and sign-in endpoints take a follow target only from a JSON `POST` whose `Origin` is polis.pub exactly; a cross-origin page cannot send JSON there (no CORS answer), and a form, another site's page or a request with no `Origin` signs up or signs in and follows nothing it named. The return address must pass the widget's return rule, so a signup is not an open redirect. The follow is an ordinary one: the owner sees it in their app and can undo it |
| **Residual risk** | ⚠️ **The binding constrains browsers.** A client outside a browser can set `Origin`, but it can then only sign up an address it controls (its own site following what it likes) or one it does not, whose owner must confirm, from their own email, an account they never asked for. A page that sends someone to `?follow=` still gets the site named in front of them; they must sign up under that line for the follow to happen |

### 7.29 Another Local Program Acting as the Owner of `polis serve`

| Aspect | Detail |
|--------|--------|
| **Attack** | On the owner's machine, something other than the owner reaches `polis serve`'s localhost port (another account on a shared machine, a dev container, a forwarded port, a page in the owner's browser) and publishes, reads drafts or messages, or downloads the site as the owner |
| **Mitigation** | Loopback is not an authentication boundary, so it is not the owner's sign-in on its own. Each start makes a random secret, writes it to `.polis/serve/launch-secret` (mode `600`, in a `700` directory, replacing anything planted at that address) and prints a one-time link; opening it sets the secret as an HttpOnly, `SameSite=Strict` cookie and drops the code from the address. A request is the owner only with that cookie or the `X-Polis-Launch-Secret` header, compared in constant time; without it the API answers 401 and the app's pages say how to get in. The public pages stay readable, as on the web. A page from another site is still refused as the owner even with the cookie (`Origin`, `Sec-Fetch-Site`), and a `Host` that is not a loopback name is refused outright (DNS rebinding) |
| **Residual risk** | ⚠️ **A program running as the owner's own account is out of scope**: it can read the secret file, and the site's private key beside it. ⚠️ Browsers send `localhost` cookies to every port, so a page another local account serves on a different port, opened in the owner's browser, receives the cookie for as long as this start runs. The link works once and each start makes a new secret |

### 7.30 Server-Side Request Forgery Through a Site's Domain

| Aspect | Detail |
|--------|--------|
| **Attack** | The Discovery Service reads a site's key from the domain the caller names. Someone names a domain that points inside the service's own network (by its DNS records, a redirect, or a name such as `alice.com@10.0.0.1`), or one that reads as someone else's |
| **Mitigation** | Every endpoint accepts only a plain domain name. The name is resolved once, refused if any address it gives is not public, and the connection is made to the address that was checked, with the certificate checked against the name, so a second DNS answer changes nothing. Redirects (at most three, none for a wake) are held to the same rules. When a key can't be read the caller is told only that; what the target answered goes to the operator's log |
| **Residual risk** | How long a refusal takes can still hint at what was tried. A caller can make the service fetch `/.well-known/polis` from any public domain, within the per-client limits |

### 7.31 Taking Over a polis.pub Account Through Its Email

| Aspect | Detail |
|--------|--------|
| **Attack** | polis.pub signs its users in by email: a link (15 minutes) or a 6-digit code (10 minutes). Whoever reads the account's inbox, or relays a phished code in real time, signs in as the owner. The owner can then make tokens, connect agents, and request the export, which is also sent as a link to the same inbox and contains the site's private key. With the key, the attacker can rotate it, and whoever rotates first wins ([7.2](#72-key-compromise)) |
| **Mitigation** | A code allows 5 tries, wrong or right, and is stored only as an HMAC. An export can be requested once every 10 minutes. The owner is emailed when an agent is connected, and the old address is told when the email changes. The key never leaves polis.pub except through the export |
| **Residual risk** | **On polis.pub, the email account is the master key.** There is no second factor yet (passkeys on polis.pub are on the [roadmap](../roadmap.md)), and a rotation made with a stolen key cannot be undone. Protect the inbox with strong sign-in of its own. The way out of this risk is to hold your own key ([who holds your key](who-holds-your-key.md#moving-from-hosted-to-your-own-machine)) |

---

## 8. Feature Security Analysis

### 8.1 Posts

| Aspect | Security Property |
|--------|-------------------|
| **Authorship** | Ed25519 signature by the site's key (which proves the key, not who held it — Section 5) |
| **Integrity** | SHA-256 hash in `current-version` frontmatter |
| **Confidentiality** | None; posts are public by design |
| **Versioning** | Hash changes with content; signature covers hash |
| **Canonicalization** | Content canonicalized before hashing (strip leading empty lines, trim trailing whitespace, single trailing newline) |

### 8.2 Comments

| Aspect | Security Property |
|--------|-------------------|
| **Authorship** | Signed with the commenter's site key, not the host site's |
| **Integrity** | SHA-256 hash + signature verification |
| **Authorization** | Blessing workflow: a comment appears on the post author's site only once the author blesses it. Unblessed, it stays on its writer's site, readable there; nothing hides it from anyone else |
| **Policy control** | Policies can auto-grant, auto-deny, or require manual review |
| **In-reply-to binding** | Comment references specific post URL and version hash |

### 8.3 Blessings

| Aspect | Security Property |
|--------|-------------------|
| **Request** | Commenter signs blessing request with their key |
| **Grant** | Site owner approves; blessed comment published on their site |
| **Deny** | Site owner rejects; the comment is not shown on their site. It stays published on the commenter's own site |
| **Beseech** | Commenter submits comment to DS for site owner review |
| **Policy integration** | `EvaluateExplicit` determines auto-grant/auto-deny/manual |
| **Trust boundary** | Site owner has full control over what appears on their site |
| **Who decides** | The post author's own software evaluates the rules and signs the decision (by hand, or a user agent under the author's grant, marked as such). The DS applies only its operator's Layer 3 rules, and records and witnesses what the author's software decided; it never acts for the author. Historical DS autobless attestations still verify |

### 8.4 Following

| Aspect | Security Property |
|--------|-------------------|
| **Privacy** | Following list is public (`following.json` published on site) |
| **Announcement** | Follow actions announced to DS |
| **Unfollowing** | Removing from `following.json` and announcing to DS |
| **No mutual consent** | Following is unilateral; no approval required from the followed party |

### 8.5 Nested Comments

| Aspect | Security Property |
|--------|-------------------|
| **Reply chain** | Each comment's `in-reply-to` references the parent's URL and version |
| **Independent signing** | Each reply is independently signed with its own site's key |
| **Site owner control** | Entire thread is subject to blessing on the site owner's domain |
| **Cross-site threads** | Thread may span multiple domains; each segment verified independently |

### 8.6 Webapp Security

| Aspect | Security Property |
|--------|-------------------|
| **Local binding** | `polis serve` binds to `localhost` only (hardcoded), and answers only a request addressed to `localhost`, `127.0.0.1` or `[::1]` (DNS rebinding). A remote instance is reached over the internet instead; see 8.16 |
| **Authentication** | On a laptop, the owner is a request over loopback that presents the secret `polis serve` made at its start: the HttpOnly, `SameSite=Strict` cookie its one-time link sets, or a script's `X-Polis-Launch-Secret` header holding `.polis/serve/launch-secret` (mode `600`). Loopback alone is not the owner (7.29). API keys for the v1 REST API |
| **API key storage** | Hashed with SHA-256 in `.polis/api-keys.json`, mode `600`. The owner mints keys with the sign-in-only `POST /v1/agents/tokens`, which returns the plaintext once (a `polis_`-prefixed random token) and stores only its hash; a scoped key also records the URL of the grant it presents. A key made by hand has whatever format and permissions its maker chose (see [Section 1](#sha-256-api-key-hashing)) |
| **CORS** | The v1 API sends no CORS headers, so browsers enforce same-origin, except on the three reader operations (comment, follow, unfollow), which answer the caller's origin without credentials for a reader's origin-bound widget token (7.27). Public content endpoints allow any origin for `GET` |
| **Body limits** | API enforces request body size limits |
| **Static assets** | Embedded in binary via Go `embed` (no external file serving) |
| **SPA routing** | `/_/` deep-linking prefix for client-side routes |

### 8.7 Notifications

| Aspect | Security Property |
|--------|-------------------|
| **Source** | Delivered via DS stream; client-side policy filtering |
| **Storage** | Local JSONL files in `.polis/ds/<domain>/pub.polis.core/state/` |
| **Filtering** | Policy rules can suppress notifications from denied sources |
| **No execution** | Notifications are data-only; no code execution or link auto-following |

### 8.8 Direct Messages

The security properties of direct messages (confidentiality in transit and at rest, sender authentication, integrity, what
metadata stays visible, and the absence of forward secrecy within an epoch) are stated in
[Direct-message encryption](dm-encryption.md); sender authentication and integrity are in 7.15, 7.17 and 7.20 above, and the byte-level
detail is in [`FORMAT.md`](../../../cli-go/pkg/dm/FORMAT.md) and [`PROTOCOL.md`](../../../cli-go/pkg/dm/PROTOCOL.md). The threats they answer are 7.14–7.20 above; which senders a site accepts is a
Layer 1 rule on `pub.polis.dm` in the [policy grammar](../reference/policy-grammar.md#layer-1--tenant-inbound).

⚠️ **A sender pins a recipient's messages key on first use, and only a self-hosted sender is fully protected by it.** It
seals to the key the recipient's `.well-known/polis` publishes, signed by the identity key published beside it, so whoever
holds the recipient's identity key (on `polis.pub`, the operator, for every tenant) or controls what the recipient's site
serves can publish a substitute. The sender's site keeps the first key it sealed a message to and refuses a different one
until the owner accepts it, ideally after comparing fingerprints out of band
([Comparing messages keys](dm-encryption.md#comparing-keys)). The pin is checked by the sender's own instance, and a
sender with a messages password seals in the browser on code that instance serves: so a self-hosted sender is protected
against any later swap, while on a hosted instance the host itself could still defeat the check (by changing the pin, the
code, or the fingerprints shown). There it raises the bar and makes a swap visible to anyone who compares fingerprints
with tools the host does not control. A first message sent without comparing is not protected (trust on first use)
([A host can substitute the messages key](dm-encryption.md#key-substitution)).

### 8.9 Hooks

| Aspect | Security Property |
|--------|-------------------|
| **Availability** | Only under `polis serve` (or `polis-server`) on the owner's own machine, where they run after any write, including an agent's write through `/v1`. Off on polis.pub and on a remote instance, and the CLI runs no hooks. There is no way to upload or edit a hook through the app or the API: a hook is a file the owner puts in the site folder |
| **Execution model** | Shell scripts invoked via `exec.CommandContext` with 30-second timeout |
| **Path containment** | A hook must be a regular file inside the site directory **after symlinks are resolved**. A link to a script elsewhere in the site runs; a link that leads outside it is refused (`outside site directory`) and nothing is executed. The resolved path is what runs. To run a script installed elsewhere on the system, call it from a hook script inside the site |
| **Environment** | Inherits parent process environment plus `POLIS_*` variables (event, path, title, version, timestamp, site dir, config dir, commit message) |
| **Input** | JSON payload on stdin containing event metadata |
| **Output** | Combined stdout/stderr captured and returned to the caller |
| **Discovery** | Explicit config (`.polis/webapp/config.json` hooks section) or convention (`.polis/webapp/hooks/{event}.sh`) |
| **No sandboxing** | Scripts run with the same user/permissions as the polis process. No seccomp, no chroot, no capabilities restriction |
| **No signature verification** | Hook scripts are not signed or verified. Any executable file at the configured/conventional path will be run |
| **Trigger events** | `post-publish`, `post-republish`, `post-comment` (blessed) |

### 8.10 JUDGE (Automated Cross-Boundary Verification)

| Aspect | Security Property |
|--------|-------------------|
| **Schedule** | Hourly background job on hosted service (`judgeTick = 1 * time.Hour`) |
| **HTTP content verification** | Fetches posts via loopback HTTP and verifies Ed25519 signatures + SHA-256 content hashes, testing the full serving pipeline end-to-end |
| **DS attestation audit** | Verifies each registration's DS service attestation against the key of the DS that signed it; an attestation that cannot be checked (no DS URL, DS unreachable) is reported as not verified, not as failed |
| **Key continuity monitoring** | Tracks each tenant's public key fingerprint over time; alerts on unexpected key changes (proto-TOFU). Baselines are kept per tenant in the Judge state directory |
| **Policy snapshot verification** | Snapshots policy file hashes and alerts once on any change; it compares hashes and knows nothing about blessings. Snapshots are kept per tenant in the Judge state directory |
| **Index consistency** | Verifies `index.jsonl` entries match real signed files on disk; detects orphaned entries (indexed but missing), phantom files (on disk but not indexed), and hash mismatches |
| **Cross-site comment verification** | Verifies the comments in the tenant's own comment directory (normally the tenant's own comments) against the key of the author each names, resolved through the author's published key history (fetched from the author's `.well-known/polis` via HTTPS); an unreachable author is reported, not counted as checked |
| **Agent acts** | For every post, comment and blessing marked as a user agent's: the grant it cites is on the site, verifies and names that agent; it was signed while the grant stood; the grant allowed it; and a marked post or comment has its write in the site's act log. It alerts the operator and is never part of a site's published health, because the act log it partly rests on is private and unsigned. It cannot see an agent using the owner's full key, and signed times are the signer's own claim. `polis validate` runs the same check on any site |
| **Signed-artifact checks** | Also verifies the identity-document snapshot, the messages-key signature, the follow file and blessing list signatures, served artifacts against disk, licence origin, key-history chain validity and head agreement, the signatures on attestation records (grants included), the licence, tag files and the operator's actor registry, each resolved through the site's key history (the follow file and blessing list carry no signing time, so they are checked against the current key only), and reports signed fields the verifier does not recognise. Judge reports and never heals |
| **Private files are not served** | Asks for every private name the server must refuse (*What is never served*, above), over the loopback for each tenant and once a sweep over the public internet, so an edge or CDN rule that exposes a file is caught too. It reads only a bounded prefix, looking for a key header, and keeps nothing. ⛔ An exposure is never published in a signed integrity observation, which would point at the open file before it was closed; it reaches the operator through the security event log only. Report, never heal |
| **Certificate health** | Once a sweep, a TLS handshake with each public hostname through the whole Cloudflare-to-Fly chain, reporting a certificate that is expiring, expired or not presented |
| **State persistence** | Judge state survives restarts via a persistent volume |
| **Observability** | All findings emitted as structured JSON events (`judge.sweep`, `judge.fail.*`, `judge.alert.*`, `judge.info.*`) to an observability backend for monitoring and alerting |
| **Graceful degradation** | External HTTP failures (item 6) are skipped gracefully with 5-second timeouts; unreachable domains are cached to avoid retry storms |

### 8.11 Rate Limiting and Abuse Prevention

Rate limiting is enforced at every network boundary, returning `429` with a `Retry-After` header when a bucket is exhausted. Client IPs are resolved from the platform's trusted client-IP header rather than the spoofable left-most `X-Forwarded-For`, so limits cannot be evaded by forging forwarding headers. A site's server applies its limits in the owner gate, where a route is declared public, so a route cannot be public and unlimited; it keeps the counts in memory only and logs no client address when it refuses. It counts an IPv6 client by its /64, and `polis.pub` counts readers of its public pages the same way.

| Boundary | Scope | Limits |
|----------|-------|-----------------------|
| **DS — per IP** | All query + write endpoints, and a pre-auth budget in front of every write | per endpoint, in the [DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#ip-based-limits) |
| **DS — per domain** | Authenticated writes, plus a quota on new content records | per endpoint, in the [DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#per-domain-limits), with the [quota](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#per-domain-quotas) |
| **Webapp — per IP** | Public content + structured-query endpoints (`/pql/`, `/v1/query`, the stream shape's two routes) | 1000/hr, one count for all of them |
| **Webapp — per IP** | The capability descriptor (`/api/capabilities`) | 3000/hr per site |
| **Webapp — per IP** | Getting signed in: sign-in, recovery and enrolment, each counted apart | 10/min, and 200/min for each across all addresses |
| **Hosted — per IP** | Public site pages | 3000/hr |
| **Hosted — per IP** | Signup / login / recover | 3/hr, plus per-email caps (recover 1/hr/email; export & email-change 1/10min) |
| **Hosted — per code** | The 6-digit code in a login email, where agent sign-in is on | 5 tries, 10 minutes, one live code per email (a new email retires the old code); stored as an HMAC under a server secret, so a database reader cannot try the codes offline. **Single-use, except to the page that used it:** the sign-in page sends a random retry value with the code (made in the page, never shown or emailed), and for 2 minutes after the code signs someone in, a request carrying that same value is signed in again, so a phone that lost the answer (a dropped or changed network) is not left holding a spent code. To anyone else, including someone who saw the code, it is spent: without the value, or with another, nothing re-opens. A re-use counts against the same 5 tries, only opens a new session (it never repeats a signup), and is logged (`account.code_again`); the value is stored only as a hash, and a code whose emailed **link** was used instead is never re-opened. Sign-in pages that send no value keep codes strictly single-use |
| **Site API (`/v1`) — per token** | Writes by a personal token or an agent's sign-in token; the owner's full-access token is not limited | an hourly write budget, with a smaller one for deletes ([API reference](../../api/developer/reference.md#personal-tokens-and-grants)) |
| **Site API (`/v1`) — per IP** | Calls carrying neither a token nor a site's signature | an hourly budget per address (IPv6 by /64), shared across the sites one process serves ([API reference](../../api/developer/reference.md#personal-tokens-and-grants)) |
| **Hosted — agent sign-in registration** | Anonymous client registration on `polis.pub`, where agent sign-in is on | 10 per caller an hour; past 300 in an hour, only a caller's first; past 3,000, none. IPv6 callers count by /64. Clients using a metadata document do not register |
| **DM — per sender + global** | Inbound DM delivery, per recipient site, checked by the recipient after verification | 10/sender/hr, 100/hr global (configurable via `POLIS_DM_RATE_*`) |
| **Hosted — per IP, per recipient** | Inbound DM delivery at the hosting edge, charged **first**, before any sender is read | 50/hr per recipient per address, half the recipient's budget (`POLIS_DM_RATE_PER_IP`) |
| **Hosted — per claimed sender + per tenant** | Inbound DM delivery at the hosting edge, **before** the recipient verifies anything | the same 10/sender/hr and 100/hr budgets (`POLIS_DM_RATE_*`) |
| **Hosted — per IP** | The front page's signup steps: the handle check as the visitor types, and confirming the emailed link | 60/min; confirming 30 per 15 min per client and 10 per 15 min per link |
| **Hosted — per IP** | `validate.polis.pub` runs | 30/min per client, at most 16 at once, each answer kept for 10 minutes |
| **Hosted — per IP** | Waking a site | 60/min per client (`POLIS_WAKE_RATE_PER_CLIENT`) |

Every DS write first passes the per-IP `write-preauth` budget, before its handler runs. Every per-domain limit is counted only after the request's signature verifies, so requests a site did not sign cannot spend its limit and keep it from rotating a key or unpublishing; the per-IP budget is what bounds those. A recipient's own DM rate checks run after the timestamp and signature checks (Section 7.14), so they bound what a verified sender may deliver rather than protecting against unverified floods. On `polis.pub` the hosting edge adds a budget in front of them, charged to the sender the request claims to be, with the trade-off stated in Section 7.14; a claimed sender that is not a well-formed domain name is refused there outright, before it can key anything. Their counters are in memory, per recipient site and per process, and start again after a restart. Memory is bounded first by the limiters themselves: each one drops expired counters as it goes, at a cost that stays flat however many distinct callers it has seen, and Reaper's periodic sweep of the hosted per-IP and per-email maps is the backstop behind that.


### 8.12 Dependencies and Builds

The CLI generates and holds people's signing keys, so a vulnerable dependency or a tampered build is an identity problem, not only a bug. This is what checks the code polis ships, as it runs today.

| What | How | When |
|------|-----|------|
| **Known vulnerabilities in Go code** | `govulncheck`, against the Go vulnerability database. It reports only vulnerabilities in code polis can actually reach, and a reachable one refuses the deploy or release. Each Go module is scanned the way it is released (on its own, not through the development workspace) and under the Go toolchain that builds it, because the standard library's fixes arrive with the toolchain | Before every deploy of `polis.pub`, and before every release (the Discovery Service has no Go code) |
| **Known vulnerabilities in the Discovery Service's dependencies** | `deno audit` against its lockfile | Before every discovery-service deploy, and before every release |
| **Known vulnerabilities in the container images** | Grype, over the operating-system packages of the image actually built. The image is built first, scanned, and only then deployed, so what was scanned is what runs. A High or Critical finding with a fix available refuses the deploy; one with no fix yet is recorded | Before every deploy of `polis.pub` and the Discovery Service |
| **Static security analysis of Go code** | `gosec`, through `golangci-lint`, both pinned like the scanners above. Any finding refuses the deploy or release until it is fixed or suppressed in the code with its reason beside it, including in code written before the check existed | Before every deploy of `polis.pub`, and before every release |
| **Fuzzing** | Go's native fuzzing, over every parser that reads bytes from another site: PQL queries, policy rules, the six signed JSON types and the blessing list, `.well-known/polis`, direct-message envelopes; and the agent sign-in server's anonymous inputs (client registration, authorize and token requests), checked never to register a redirect it must refuse, redirect anywhere the client did not register, or issue a token from nothing. A differential target checks that what a post or comment's signer signed is exactly what every verifier rebuilds, since a disagreement there is either authentic content reported as tampered or a forgery. A crash refuses the deploy or release | Briefly (seconds per target) before every deploy of `polis.pub` and before every release |
| **Release binaries** | The built binaries are scanned too. A binary scan counts every vulnerable function linked in, called or not, so its result is recorded with the release rather than refusing it | Every release |
| **Credentials** | `gitleaks`, with an allow-list in which every entry records why it is safe. It runs over each push of the development repository, and over the public tree before each release is published. On the public repository, GitHub's secret scanning with push protection refuses a push that contains a credential it recognises | Every push, and every release |
| **A weekly re-scan** | The Go vulnerability check, the static analysis and the fuzz targets (longer, 30 seconds each) also run once a week on the development repository, and the Discovery Service's dependency audit runs once a week in its own public repository, so a vulnerability published against code that has not changed is found without waiting for the next deploy. On the public repository, GitHub's Dependabot alerts report a vulnerable Go dependency | Weekly, and as advisories are published |

**How versions are pinned.** Each Go module pins exact dependency versions, verified by checksum (`go.mod`, `go.sum`), and names the Go toolchain that builds it, so a build never silently uses an older or unpatched one. The Discovery Service's dependencies are locked (`deno.lock`) and installed with `--frozen`. The scanners themselves are pinned the same way. The container images `polis.pub` and the Discovery Service run are pinned by digest rather than by tag, on a supported base image release. One exception: the log shipper, the small service that forwards every app's logs to the log store, runs a vendor image pinned by version tag, not by digest, and it is not in the image scan.

**What this does not do.** A scan finds only vulnerabilities already in a database; it is not an audit. A fix reaches `polis.pub` only when it is deployed, and reaches a self-hosted site only when its owner upgrades: fixes go into the latest release only (see [SECURITY.md](SECURITY.md)). Release archives are published with SHA-256 checksums. From the first release that carries `checksums.txt.sig`, those checksums are **signed by the polis release key** (an SSH signature under the namespace `polis-release`), whose public half is published in the repository and pinned in the programs that download releases: the installer (`scripts/install.sh`), `polis-upgrade` and the code that fetches a remote instance's function build, each of which refuses a file the signed checksums do not name. A release made before then carries unsigned checksums, which show a download was not corrupted, not who built it. Each signed release also carries an SBOM (SPDX) per archive. The signature says who published a file, not how it was built: the build itself runs on the release machine and carries no build provenance.

### 8.13 Agent Access and MCP

An owner can connect an AI agent to their site. The agent uses the site's `/v1` API, directly or through tools generated from the API's own description (MCP), and what it writes is signed with the site's key, as the owner's own writes are. What keeps that safe is the **grant**: a signed statement on the owner's site of what one connection may do.

**In brief.** An agent can do, as the owner and marked as itself, only what its grant's scopes cover: read the owner's site and network, publish and edit posts, write and edit comments, bless or turn away comments, follow and unfollow, restyle the site, change the name, avatar and bio, read the rules and tighten them, see that something happened and how the site is running, and add, test and remove its own webhooks (the `integrations` scope; one it adds goes live only to a website the owner authorised). It can never read or send messages, tag, take a post down, state terms, rotate or download the key, or touch agents, tokens or sign-in. The threats, and where each control is described:

| Threat | Controls | Where |
|--------|----------|-------|
| The agent does more than the owner allowed | The grant is re-resolved on **every** request, scope checked against the grant (not the token), fail closed, reads included; the description, and so the tool set, is filtered to the grant; owner-only and sign-in-only operations are never tools | The table below; [MCP and agent access](../../api/developer/mcp.md#grants-scopes-and-the-marker) |
| Other people's text steers the agent (prompt injection) | A label in the server's instructions, on every read and in the `polis://guides/untrusted-content` guide; scopes bound what obeying it can do; tool hints let a client ask first | [7.21](#721-prompt-injection-through-other-peoples-content) |
| A stolen token | One site, one grant, live check; sign-in tokens short-lived and rotating; connection emails on `polis.pub` | [7.22](#722-agent-token-theft-and-replay) |
| A client that lies about who it is | Its name is shown as a claim and stored as a label; the owner names the connection and picks its scopes | [7.23](#723-rogue-or-impersonating-client-at-registration) |
| A runaway agent | A write budget per token; the act log; one-click disconnect | [7.24](#724-runaway-agent), [8.11](#811-rate-limiting-and-abuse-prevention) |
| An agent's act passed off as the owner's, or the reverse | The marker inside the signed bytes; a write that cannot carry it is not made; Judge and `polis validate` check every marked act | The table below, *Every act is marked* and *Checked after the fact* |
| Guessing keys at an MCP endpoint | An instance's `/mcp` refuses, for a while, an address that keeps failing; `polis.pub`'s accepts only its own sign-in tokens, for that one site | [API reference](../../api/developer/reference.md#personal-tokens-and-grants) |

**What the operator can see.** On `polis.pub` the operator holds the site's key ([Key Custody](#key-custody)), so it could sign anything an agent could, unmarked; the marker distinguishes the owner's agents from the owner, not the operator from either. The act log (`.polis/connections/acts.jsonl`) is the site's private file, which the operator stores like the rest of the site; the grants, being attestations, are public. An operator can switch every MCP server, agent sign-in, token writes and agent writes off at once, which only removes access and grants none.

| Aspect | Security Property |
|--------|-------------------|
| **The grant is the permission** | Each connection has exactly one `pub.polis.attestation.grant` on the owner's site, signed by the owner's key, naming the connection, the behaviour set `agent/1` and its scopes, with basis `user-signed` ([delegation §2.1](../../signet/spec/delegation.md#21-connections-agents-the-owner-connects-to-the-api)). A token only points at its grant. Every request checks the grant is on the site, verifies (through the site's key history), is not withdrawn and holds the scope the operation needs; anything that cannot be established refuses, reads included |
| **Two ways to connect** | A **personal token** is minted by the owner in their settings, which writes the grant first ([API reference](../../api/developer/reference.md#personal-tokens-and-grants)). On `polis.pub`, an agent can instead **sign in**: `polis.pub` is an OAuth authorization server, the owner signs in there (magic link or the 6-digit email code), approves on a consent page, and the grant is written when the agent exchanges the one-time code that approval gives it (an approval whose code is never used writes nothing). Both kinds of token are checked the same way |
| **What a grant can hold** | Any scope in the vocabulary ([scopes](../../api/developer/reference.md#scopes)) except these. Never `full`. Never `tag`: tagging stays with the owner. No scope reaches direct messages. `follow` was added after the first grants were written; a grant names its scopes, so no earlier connection gained it, and an older key renewed into a grant drops it |
| **Owner-only operations** | Minting and revoking keys; key rotation; downloading the site with its keys; stating licence terms; connecting, switching off or changing agents; reading messages and setting their password; adding or removing a way to sign in; signing out everywhere; changing the sign-in email. These sit outside every scope, and sending a message needs the owner's full token. A generated tool never offers them; the `how_do_i` tool gives the owner the steps instead. ⛔ Some are served on the owner's sign-in alone and to no token, the owner's full-access one included: downloading the site (the archive holds the private key), making a token (it would outlive the revocation of a leaked one that made it), rotating the key, and every change to the messages key (a leaked token could otherwise overwrite its wraps, locking the owner out of their messages, or swap in a key it knows and read what arrives after). On `polis.pub` the site serves no download at all: it is the operator's verified export |
| **The owner's interface needs no token** | The site's own interface calls the same `/v1` on the owner's sign-in (the session, or on a laptop the launch secret over loopback), which counts as the owner's full access ([API reference](../../api/developer/reference.md#authentication)). Because a sign-in is a cookie the browser sends with any page's request, and on `polis.pub` every tenant is same-site with every other, a request from any other page (`Origin` another site's, or `Sec-Fetch-Site` other than `same-origin`/`none`) is refused as the owner, reads included. A request carrying a token is judged by the token alone |
| **`policy:write` only tightens** | It may add `deny` rules at the top of the owner's private rules, and remove only rules the same grant added. It can never add `allow`, `bless` or `review` rules (`review` would turn a denial into a waiting comment), and never touches the owner's own rules. It is never granted by default, and the consent page warns about it |
| **`notify` reveals no content** | It shows that something happened (a message from someone, a new follower, a comment waiting), with who and when, never what it said |
| **Every act is marked** | A post or comment an agent writes carries `agent:` and `grant:` inside its signature; a blessing decision carries the marker in its signed request; a site an agent follows gets an entry in the signed follow list that carries the marker, and each blessing the follow causes is a marked request (an unfollow removes an entry and is recorded in the act log; the denials it causes are marked requests); a policy rule records the grant in `added_by`. Every write, signed or not, is recorded in the site's private act log. A write that cannot find its grant is refused rather than made unmarked |
| **Agents act directly** | An agent's write takes effect at once; nothing waits for the owner's approval. Each generated tool declares whether it writes and whether it is destructive, and a client decides from that whether to ask the owner first |
| **One connection, one site** | A sign-in token's audience is exactly one site's `/mcp` (RFC 8707); it is refused at any other site, including sites on the same server |
| **The agent's name is a label** | The connection's name and the client's claimed name are shown, never trusted, and are public on the grant. The consent page says the client "says it is" what it claims |
| **Checked after the fact** | On `polis.pub`, Judge checks every marked act each hour: a real grant, live when signed, within its scopes, and in the act log (Section 8.10). `polis validate` runs the same check on any site |
| **Switching off** | The owner's settings list every connection, however it was made, with its scopes and when it last acted. Switching one off withdraws its grant first, so the connection is ended on the record, then revokes its tokens. The next request is refused. On `polis.pub` an app that revokes its last live token at the revocation endpoint withdraws its grant too, so a connection the app ended is never still listed as live |

**The sign-in server on `polis.pub`.** It is built on [`authelia/oauth2-provider`](https://github.com/authelia/oauth2-provider) (pinned at v0.4.3) with our own sign-in, consent and storage, and supports only what MCP clients need:
- the authorization-code flow with PKCE (S256 only; `plain` and requests without PKCE are refused);
- client ID metadata documents (fetched through a guarded client that refuses private addresses) and dynamic registration (RFC 7591), both for public clients only;
- exactly one `resource` per request, which must be a live site's `/mcp`;
- `iss` in every authorization response (RFC 9207), and its metadata (RFC 8414);
- opaque access tokens lasting one hour, refresh tokens that rotate and lapse after 30 days unused, and a code that lasts 60 seconds and works once (reusing it revokes what it issued).

It refuses request objects (`request`, `request_uri`), the implicit and client-credentials flows, and token exchange. It runs only where its operator turns it on (on `polis.pub`, since 16 November 2026), and it needs a server secret of at least 32 bytes.

**How the library was chosen.** Four libraries were read at source, and one prototyped, before choosing (November 2026):

| Option | Verdict |
|--------|---------|
| Hand-written | The smallest surface and an exact fit, but every refusal would rest on our own tests alone |
| `giantswarm/mcp-oauth` | Ruled out: it is built around an upstream identity provider, and has no hook for the owner choosing scopes at consent |
| `ory/fosite` | Ruled out: no release in nearly two years, and none of client metadata documents, registration, `resource` or `iss` |
| `zitadel/oidc` | Ruled out for now: centred on OpenID Connect, with the MCP parts present only as metadata fields |
| **`authelia/oauth2-provider`** | **Chosen.** Maintained, and covers every MCP requirement in its code. A prototype passed the official MCP SDK client's full flow, per-site audiences (including sites created later), every refusal tested, refresh rotation, immediate revocation and `iss`. Its costs: it is large and pre-1.0 (its API can change between releases, so it is pinned and upgraded deliberately) and it requires Go 1.27 |

### 8.14 Browser Security Headers on polis.pub

Every answer `polis.pub` serves, its own pages and every tenant's, carries these headers:

| Header | Value | Why |
|--------|-------|-----|
| `Strict-Transport-Security` | `max-age=63072000; includeSubDomains; preload` | Two years, every subdomain, so a browser that has seen `polis.pub` once never speaks plain HTTP to any tenant. `preload` makes the domain eligible for the browsers' built-in list, which protects even the first visit; being on the list takes a separate submission by the operator, and is effectively permanent for every subdomain |
| `Referrer-Policy` | `strict-origin-when-cross-origin` | A site a reader follows a link to learns which polis site sent them, never the page. `no-referrer` was rejected: under it a browser sends `Origin: null` on a same-origin `POST`, and a signup's follow is taken only from a `POST` whose `Origin` is `polis.pub` (7.28). A page with nothing to send sets its own `no-referrer` |
| `Permissions-Policy` | `accelerometer=(), browsing-topics=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()` | No polis page uses these, so no page, and nothing a page frames, may ask for them; `browsing-topics=()` also keeps tenants out of the browser's ad-interest topics |
| `Content-Security-Policy` | the tenant policy, or the owner app's nonce-bearing one | No inline or third-party script on a tenant page (8.15) |
| `X-Content-Type-Options` | `nosniff` | A file is served as what its extension says |

**Images in other people's comments.** A tenant page's policy allows `img-src https:`, because posts embed
images. An image inside a comment, though, is chosen by the commenter, and loading it would tell the
commenter's server each reader's address and when they read. So on v5 pages an image inside a comment is shown
as a link the reader clicks to load (`image: example.com/photo.jpg`); images in the owner's own posts are shown
as before, and the unsupported v3 and v4 shapes render as they always have. Two alternatives were rejected:
proxying comment images through `polis.pub` (bandwidth, abuse and legal exposure, and hosted-only) and leaving
them in place with a disclosure.

### 8.15 Tenants Share polis.pub's Domain

Every hosted site is a subdomain of `polis.pub` (`alice.polis.pub`), and `polis.pub` is **not** on the Public
Suffix List. So, to a browser, every tenant is the same *site* as every other and as `polis.pub` itself. This
is a deliberate design, and its single control is stated here with what enforces it, what it does not cover,
and what would make us change it.

**Why the session cookie spans every tenant.** `polis_session` is set for `Domain=.polis.pub` (`HttpOnly`,
`Secure`, `SameSite=Lax`). An owner signs in once, on `polis.pub`, and works in their own site's owner app at
`<handle>.polis.pub/_/`, a different host. A host-only cookie would need a separate session per site, which
was considered and declined.

**The single control: no tenant can publish script.** With one cookie domain and one site for every tenant,
what keeps one tenant out of another's visitors, and out of the session, is that **no tenant can get a file a
browser would run as script onto `polis.pub`**: no `.js`, no `.svg` and no `.xml` (`ScriptCapableExtensions`) but polis's own, and no
inline script, which the tenant content policy forbids. Without script a tenant page cannot read the session
(it is `HttpOnly` in any case), cannot make credentialed reads of another tenant, and cannot set cookies. This
is enforced and watched in three places:

- **At write time, by a census test.** `TestNoTenantWritePathProducesAScriptFile` walks every path through
  which a tenant's site is written and fails the build on any that can produce a script-capable file.
- **Every sweep, by Patrol.** Patrol reports any script-capable file in a tenant's directory that polis did
  not ship (`patrol.ownScript`); polis's own shape controllers and an inert favicon are recognised as polis's.
  Nothing is moved or refused on that report; the inventory has found none.
- **On every page, by the content policy.** The tenant policy allows no inline script and script only from
  the page's own origin and `polis.pub` (`script-src 'self' https://polis.pub`), so the absence of tenant
  `.js` files is what leaves a tenant page with no script of its own to run.

**The script that does run on a tenant page is polis's own:** the shape's controller (`/v5.js`, kept byte-identical
to the shipped copy every sweep) and the comment and follow widget, served by `polis.pub` and loaded with a
subresource-integrity hash. The widget holds a reader's widget token where script can read it
(`polis_widget_token`, per origin, not `HttpOnly`), which is why the rule above is the control it is: a tenant
script on any polis.pub page could read the tokens of that page's readers. A token reaches only commenting and
following ([7.27](#727-a-display-website-misusing-its-readers-tokens)).

**How `.xml` is handled.** A browser runs script in an XML document through an XHTML or SVG element, or through
a stylesheet the document names, so `.xml` counts as script-capable like `.js` and `.svg`. polis writes three,
all at a site's root: `sitemap.xml`, `feed.xml` and `rsl.xml` (the licence terms). They are served as
`application/xml` like any other file, and hold no live markup: a post's HTML in the feed is text. No write a
tenant can make produces any other `.xml` (the same census test). Patrol recognises the three by what they hold,
not only by name: every element must belong to the file's own vocabulary, with no stylesheet instruction and no
DOCTYPE. So a file an older version rendered is not reported, and one of the three carrying live markup is. Any
other `.xml` a reader could fetch is reported. As with the others, nothing is moved or refused on that report.

**What it does not cover.** Being same-site still matters without script:

- A tenant page can still **link** to another tenant, and the browser sends the `SameSite=Lax` session on
  that top-level navigation. The content policy stops the rest: a tenant page frames nothing
  (`frame-src 'none'`) and submits forms only to itself (`form-action 'self'`). And the owner's interface
  checks more than the cookie: a `/v1` call is refused as the owner when its `Origin` is another site's or its
  `Sec-Fetch-Site` is not `same-origin` (8.13), and the owner app refuses to be framed (`X-Frame-Options:
  SAMEORIGIN`).
- A tenant page **may be framed by another tenant** (`frame-ancestors` admits `*.polis.pub`, for the comment
  widget's embed), so clickjacking of a tenant's public page by a sibling is possible in principle; the
  owner app is not frameable.
- **CSS** an owner writes is checked so it cannot fetch anything from elsewhere, and a visitor's identity is
  never an attribute of a page they read, so selectors cannot leak who is reading.
- **Reputation is shared.** One tenant publishing phishing or malware could get `polis.pub` as a whole flagged
  by Google Safe Browsing, which would warn every visitor of every tenant. The mitigations are that
  a scan reports sites that look like commercial spam to `polis.pub`'s operator every sweep, and that the
  operator can unlist a site (it leaves the directory and its pages carry `noindex`). A new site is listed from
  the start and nothing is unlisted automatically, so a bad site is promoted until the operator acts. Every link
  a tenant's posts and comments make off `polis.pub` is drawn with `rel="nofollow ugc"` (on v5 pages; the
  signed files are unchanged), so a site made only to place links gains no search credit from them.

**The alternative considered.** User sites could live on a separate registrable domain, submitted to the
Public Suffix List, with accounts staying on `polis.pub`, so that a browser isolates every site from every
other. A site's address is its identity: it is in every signature's site address, its key history and its
projections, so that move is a protocol migration of the whole fleet. It was not done for launch.

### 8.16 A Remote Instance

A remote instance is one person's site running on a platform they rent, published with `polis branch deploy` (Vercel
today, and experimental). What it holds, and who can act through it:

| Aspect | Security Property |
|--------|-------------------|
| **The identity key** | In the only custody built (`--custody server`), the instance holds the site's key, in its own private store, and signs with it. So the instance can publish while its owner is away, and whoever controls the instance can sign as the owner. The private store is reached with the deployment's own short-lived OIDC token, so no storage credential is kept in the platform's settings |
| **The owner's recovery key** | `polis branch` makes a second key whose private half stays on the owner's machine (`~/.polis/recovery/<host>`, mode `600`), never inside the site or its export. The instance is given only the public half, as `POLIS_RECOVERY_KEY`, before it first starts. So only the holder of the private half can claim a fresh instance, and a platform that can read the instance's settings learns nothing it could sign in with |
| **Signing in** | The owner proves they hold the recovery key by signing a challenge the instance just issued (`polis recover sign`). That proof buys one thing: adding a passkey. It cannot publish, read messages, change terms or export the site. Day to day the owner signs in with a passkey, and the session cookie is `__Host-` prefixed, so a sibling subdomain cannot set it. A state-changing request from another site's page is refused |
| **The deploy token** | Publishing means deploying. The instance is handed a token scoped to its one project, once, as `POLIS_DEPLOY_TOKEN`; at its first deploy it moves the token into its private store and deletes the setting. A token able to edit the project is never left beside the identity key, so one leak does not give both |
| **The platform** | The platform, and anyone who takes over the owner's platform account, can replace the code the instance runs, or overwrite `POLIS_RECOVERY_KEY` and redeploy. Either makes them the owner and lets them sign as the owner. Nothing prevents that; what the design does is make it visible, because each path needs a new deployment, which shows in the platform's deployment history. Protect the platform account as you would the key |

---

## 9. Known Limitations

| Limitation | Impact | Potential Mitigation |
|------------|--------|---------------------|
| **A key is not bound to a person** | A valid signature proves the site's key signed. It cannot show that the author did, or tell the author apart from anyone else who holds the key (Section 5, [Key Custody](#key-custody)) | None within a signature. The author generating the key and never letting a copy out is the only arrangement in which key holder and author coincide — and it cannot be proven to anyone else |
| **No key revocation** | Key rotation (`polis rotate-key`) lets a key holder *replace* a key, but there is no mechanism to actively *revoke* one. A compromised key stays valid until someone rotates — and a thief holding the same key can rotate first (Section 7.2) | Revocation list or certificate-transparency-style log; pre-rotation to close the first-rotation race |
| **No identity-key pinning** | Clients fetch the key fresh on every verification, so a substituted `public_key` is trusted on first contact. A DM recipient's *messages* key is pinned on first use by the sender's site, with fingerprints to compare out of band (Section 8.8); on a hosted sender that check runs on the host's code, so a swap by the sender's own host is made harder and visible, not impossible ([dm-encryption.md](dm-encryption.md#key-substitution)) | TOFU (Trust On First Use) identity-key pinning, possibly anchored on the DS's first-seen key history. JUDGE's key-continuity monitoring (Section 8.10) is a partial mitigation today, alerting on unexpected key changes for hosted tenants. Self-signing the identity file does *not* help — its proof verifies against the same key the file declares |
| **No forward secrecy** | Key compromise exposes all past signatures (though content is public anyway) | N/A for public content system |
| **Unencrypted private keys** | Keys stored without password protection, so anything that can read the file — including every backup of it — can sign as the site | Optional passphrase encryption |
| **No trusted timestamps** | Self-reported timestamps could be backdated or future-dated. A Discovery Service's witness countersignature records when that service saw a registration or key rotation ([witness spec](../../signet/spec/witness.md)), but only for what was registered with it, and nothing requires one | A timestamping authority |
| **Single key per site** | No key delegation or sub-keys. A person or program acting for a site signs with the site's one key, so a signature cannot show which of them acted. An operator can publish a signed registry of the separate actor sites it runs ([custody spec](../../signet/spec/custody.md)); that registry records expected actions and enforces nothing, and does not change what a signature made with a site's own key shows. A key a site grants to someone else, and can revoke, is not implemented | Delegated, revocable sub-keys; hierarchical key model |
| **No content encryption for public types** | Public content (posts, comments) is unencrypted by design. Direct messages are end-to-end encrypted (NaCl box) and stored at rest as that same ciphertext. | Per-reader encryption for public content |
| **No multi-signature** | No support for content requiring multiple signers | Multi-sig threshold signatures |
| **No DM forward secrecy** | A compromised epoch key exposes every message in that epoch, with all peers; other epochs are unaffected. The Double Ratchet (Signal protocol) would address this but requires synchronized state incompatible with async delivery. | Double Ratchet protocol |
| **DM metadata cleartext** | Sender/recipient domains, timestamps, and message sizes stored in cleartext for indexing. | Encrypt entire conversation files |
| **Agent acts are self-declared** | A user agent signs with the user's key and marks its acts; the mark cannot prove an unmarked act was the user's own. For an agent connected through the API, polis's own server does the marking and checks the grant is live before every write, so the gap is narrower there; but an agent holding the owner's full key, or the key itself, acts unmarked. The DS records and flags an act citing a withdrawn grant, but does not reject it | Agent's own live-grant check before signing; the DS's public flag (`grant_state`) as evidence |
| **Prompt injection** | An agent may follow instructions written into other people's content, acting within its scopes with the owner's key (Section 7.21) | Fewest scopes; clients that ask before writing; the marker and the switch to undo the damage's source |
| **Agent write budget is coarse** | A runaway agent is bounded by an hourly write budget per token, not by what the owner would want (Section 7.24) | A budget the owner sets per connection |
| **Personal tokens do not expire** | A personal token works until revoked (Section 7.22) | An expiry the owner chooses at minting |

---

## 10. Future Considerations

### Key Rotation Protocol ✅ (Implemented)

`polis rotate-key` implements key rotation end to end:
1. Generates a new Ed25519 keypair
2. Signs a canonical rotation message with the **old** key, proving control of both keys
3. Submits the rotation to the Discovery Service, which verifies the old-key transition signature, confirms the old key matches the site's current active key, and atomically records the new key in its versioned key history (emitting a signed `pub.polis.site.key_rotated` event)
4. Publishes the new public key at `.well-known/polis` and appends the handover to the site's `public_key_history`. No `.old` backup of the retired private key is written; it is held at `id_ed25519.prev` only from the install until the handover is recorded, so an interrupted rotation can be finished, and a rotation refuses to start from a key that is not the published chain head (judged by the private key on disk, so a crash midway through the install is finished, not mis-signed)

Existing content is *not* re-signed. It stays verifiable because a verifier that fails against the current key resolves the retired key from the site's published key history ([key history](../../signet/spec/key-history.md)) — rotation moves identity forward without re-anchoring history. The retired key keeps verifying content that claims a time inside its window, whoever signs it (Section 7.2).

Remaining future work:
- **Key revocation** (distinct from rotation): a way to actively invalidate a key so prior-trusting parties reject it
- **Client-side rotation-chain consumption**: general clients (not just the DS) could follow the old-key-signed rotation chain to auto-accept announced rotations and reject *unannounced* key changes — the enforcement half of TOFU

### Key Revocation

A revocation mechanism could use:
- Revocation certificates (signed by the key being revoked)
- DS-mediated revocation announcements
- Time-bounded key validity (expiration dates)

### DS Signature Verification ✅ (Implemented)

The Discovery Service signs all query responses with its Ed25519 private key, and clients verify that envelope signature. Checking each stream event against its author's key was built too, then switched off, because most events carry the author's registration signature rather than one over the event; it is planned again as a setting. See Section 5 (Discovery Service Trust) and Section 7.4 for details.

Remaining future work:
- **Certificate transparency for DS keys**: partly done. The service publishes its own key history, each handover signed by the key before it (Section 5); an append-only log others witness is not built
- **Event-level DS co-signatures**: Partially implemented — the DS witnesses content registrations, key rotations and blessing decisions. Remaining: co-signatures on all individual stream events for offline verification of event batches
- **Full DS attestation audit**: Judge verifies each registration's attestation (8.10). Historical autobless attestations could still be verified against the DS public key via `discovery.VerifyAutoblessAttestation()`; no new ones are produced

### TOFU Key Pinning

Trust On First Use would allow clients to:
1. Record the public key on first encounter
2. Alert if the key changes unexpectedly
3. Require explicit user approval for key changes

**Partial implementation**: JUDGE's key continuity monitoring (Section 8.10) implements steps 1-2 for hosted tenants. It records a key baseline on first encounter and alerts via `judge.alert.key_change` events when the key changes in a way the site's own published key history does not prove. A rotation that history proves (verified back to genesis, its head the published key, the baselined key among its retired entries) moves the baseline instead. Full TOFU would extend this to client-side verification for all domains.

### Content Encryption

For private content, polis could add:
- Per-reader content encryption using recipient's public key
- Group key management for audience-restricted posts
- Ephemeral keys for forward secrecy

### Hardware Key Support

Integration with hardware security modules (HSMs) or hardware keys:
- FIDO2/WebAuthn for signing in: shipped on a remote instance, which signs its owner in with a passkey ([8.16](#816-a-remote-instance)). Passkey sign-in on polis.pub is on the [roadmap](../roadmap.md); until then polis.pub signs in by email ([7.31](#731-taking-over-a-polispub-account-through-its-email))
- Hardware-backed Ed25519 signing (e.g., YubiKey)
- Air-gapped signing workflows

---

## 11. Document History

| Date | Change |
|------|--------|
| 2026-12-28 | A pre-launch check against the code. New 7.31: on polis.pub, whoever controls the account's email can sign in and take the export, which holds the key. Section 6: the evaluator fails open (an unparseable rule is skipped, no match allows); DM rules run after the signature check, not before any cryptographic work; policies gate three things, not inbound content or notifications. 7.4: per-author failure detection is off, and a sync suspension counts any failed query. 7.5: the unregister path is `/v1/sites/unregister`, and `POST /v1/sites/branched` is listed. 7.8: the per-domain limit does not bound follower inflation. 8.2 and 8.3: a denied comment stays on its writer's site. 8.9: hooks run only under `polis serve`, with no upload. 8.10: Judge's private-file and certificate checks. 8.11: the per-IP DM budget and the signup, validate and wake limits. 8.12: the Go scanners run before polis.pub deploys only, the Discovery Service's weekly audit runs in its own repository, and the log shipper's image is pinned by tag. 8.15: the script polis runs on a tenant page. Section 2: the rotation's key files, the other two ways a key is made, `alsoKnownAs`, and `polis serve` refusing private names in every mode. Section 10: passkeys shipped on a remote instance |
| 2026-12-27 | Section 5, *Discovery Service Trust*: the stream carries events, rather than the Discovery Service relaying them |
| 2026-12-26 | Section 12: polis has not been independently audited, and reviews are welcome |
| 2026-12-22 | Sections 7.5, 7.30 and *Signature Domain Separation*: the Discovery Service takes an event once and acts in the order they were signed; it accepts only plain domain names and never connects to a private address; its own signatures' shared namespace is stated. Corrected: an unregister could never be replayed as an unpublish, which this page had said since 2026-12-18 |
| 2026-12-22 | Section 7.5: registrations carry a signed time; the Discovery Service refuses one older than what its author did since, reads a site's name and email only from the site, and serves no registration signature on the stream |
| 2026-12-22 | Section 8.11: the Discovery Service counts every per-domain write limit after the signature verifies, so unsigned requests can no longer spend a site's limits |
| 2026-12-21 | Section 8.15: a separate domain for user sites is described as the alternative considered, without named triggers |
| 2026-12-20 | Added 8.16 (a remote instance: its owner's passkeys, its recovery key, and the one custody built, `--custody server`) |
| 2026-12-19 | Section 8.11: every public route of a site's server has a per-client limit, the capability descriptor and enrolment included; sign-in and recovery refusals now carry `Retry-After` |
| 2026-12-18 | Added 7.29 (another local program acting as the owner of `polis serve`: a per-launch secret replaces trusting any program on the machine) |
| 2026-12-18 | Section 4: why the signed formats sharing the namespace `file` cannot be read as one another, the two exceptions (a content unregister and unpublish sign the same bytes; a signed query is not bound to its path), and that a new signed type takes its own namespace. Section 5: why the Discovery Service's key id sits outside its signature (a lookup hint that fails closed), and the service's own signed key history. Added 8.14 (browser security headers: HSTS preload, `Referrer-Policy`, `Permissions-Policy`; comment images shown as links) and 8.15 (tenants share `polis.pub`'s domain: why, the single control and what enforces it, what it does not cover, and what would force a separate user-site domain) |
| 2026-12-12 | Section 8.11: a login email's 6-digit code can be re-used, for 2 minutes after it signs someone in and within its 5 tries, but only by the page that used it: the page sends a random retry value with the code, and only a request carrying the same value is signed in again. A lost answer on a flaky network no longer strands the person, and to anyone else (someone who saw the code) it stays single-use; the emailed link stays single-use |
| 2026-12-05 | The widget no longer makes an account: its inline signups are retired, so no site, key, discovery registration or follow exists before its email is confirmed, and a stranger signs up on polis.pub's front page (7.28) |
| 2026-12-03 | Added 7.28 (a follow planted at signup): a follow at signup or sign-in is taken only from polis.pub's own page |
| 2026-11-27 | Added 7.25 (server-side request forgery through a webhook or a check of a display website), 7.26 (forged or replayed webhooks) and 7.27 (a display website misusing its readers' tokens) |
| 2026-11-24 | Sections 1 and 8.6: a key is made with the sign-in-only `POST /v1/agents/tokens`, not the retired `/api/keys` routes. Section 8.12: the installer verifies the signed checksums too |
| 2026-11-24 | Sections 7.8, 7.13, 7.24, 8.11 and 8.13: the Discovery Service's and the site API's rate-limit numbers are stated once, in their API references, and linked from here rather than repeated |
| 2026-11-24 | Section 8.13: an at-a-glance summary of what an agent can and cannot do, each threat against its controls (cross-referenced with 7.21–7.24 and 8.11), and what the operator can see; agent sign-in is on at `polis.pub` |
| 2026-11-18 | Section 8.13: every change to the messages key (set or change the password, a fresh key, re-wrapping an earlier key) takes the owner's sign-in alone, never a token |
| 2026-11-17 | Section 8.13: the owner-only actions are `/v1` operations, and three of them (downloading the site, making a token, rotating the key) take the owner's sign-in alone, never a token; `polis.pub` serves no download, only its verified export |
| 2026-11-15 | Judge checks that every agent act adds up, and `polis validate` runs the same check (Sections 8.10, 8.13) |
| 2026-11-15 | The site API has rate limits: a write budget per token and a per-address budget for calls without one (Sections 7.13, 7.24, 8.11, 9) |
| 2026-11-15 | Added Section 8.13, Agent Access and MCP (the grant as the permission, personal tokens and the `polis.pub` sign-in server, what a grant can hold, the marker, switching off, and how the sign-in library was chosen), attack vectors 7.21–7.24 (prompt injection, token theft, rogue clients, runaway agents), the registration limit in 8.11, three Known Limitations, and corrected 7.13 on rate limiting |
| 2026-11-15 | Login emails can carry a 6-digit code beside the link, where agent sign-in is on; its limits are in the rate-limit table |
| 2026-11-15 | Added Section 8.12, Dependencies and Builds: what is scanned (vulnerabilities in Go and discovery-service dependencies, release binaries, credentials), when, how versions and images are pinned, and what that does not cover |
| 2026-11-15 | Section 8.12: the container images are scanned before every deploy |
| 2026-11-15 | Section 8.12: static security analysis (gosec) of Go code |
| 2026-11-15 | Section 8.12: fuzzing of the parsers that read other sites' bytes |
| 2026-11-15 | Section 8.12: release checksums are signed by a pinned release key from the first release that carries a signature, and each signed release carries an SBOM |
| 2026-11-15 | Section 8.12: fuzzing covers the agent sign-in server's registration, authorize and token requests |
| 2026-11-15 | Section 8.12: static analysis holds all Go code to the check, including code written before it existed |
| 2026-11-15 | Section 8.12: a weekly re-scan, Dependabot alerts, and secret scanning with push protection on the public repository |
| 2026-11-14 | A scoped API key is a personal token presenting the owner's signed grant for one connection; requests check the grant is live and writes carry its marker (Section 1). Corrected Section 8.6, which said polis never writes the key file |
| 2026-09-15 | The DS no longer decides blessings: comment registration is always pending, and the post author's own software (or a user agent under the author's grant) decides and signs. `thread-blessed` is resolved by the post author's site. Updated Sections 5, 7, 8.3, 9, 10 |
| 2026-09-13 | Key-holder accuracy pass: the intro no longer says content is signed with "the author's" key or that the document covers "the entire polis system" — it documents the protocol and its reference implementation, and states that a signature proves the site's key, not who held it. Added **Key Custody** (Section 2) and **What a Signature Does Not Tell You** (Section 5); reworded the Section 4 verification outcomes and Section 8 authorship rows to name the key rather than the author. Section 7.2 now states that anyone holding a copy of a key can rotate first and that the Discovery Service accepts the first valid rotation. Split Section 7.12's "user responsibility" into what the protocol does and what a backup implies. Added the "a key is not bound to a person" limitation and reframed "single key per site" (Section 9). Corrected three statements made stale by later work: `did:web` and key history (Section 3), `following.json` signing (Section 5), and `.old` key backups (Section 10) |
| 2026-05-24 | Accuracy pass: removed the stale "no rate limiting" limitation and added Section 8.11 documenting the actual per-IP / per-domain / per-sender rate-limiting posture (DS, webapp, hosted, DM); marked the Key Rotation Protocol implemented (Section 10) and reflected `polis rotate-key` + DS-enforced transition signatures across attack vectors 7.2/7.3/7.8 and the key-revocation/pinning limitations; clarified that self-signing `.well-known/polis` does not mitigate key substitution (pinning / TOFU is the direction); removed the "public following lists" limitation (a by-design privacy property already documented in §8.4, not a security gap); credited DM index-preview encryption at rest across §7.16/§7.19/§8.8 (only structural routing metadata remains cleartext) |
| 2026-03-27 | Added JUDGE automated verification system (Section 8.10): hourly cross-boundary verification covering HTTP content verification, DS attestation audit, key continuity monitoring, policy snapshots, index consistency, and cross-site comment verification. Updated Sections 9 (Known Limitations) and 10 (Future Considerations) to reference JUDGE capabilities |
| 2026-03-23 | DS attestation signatures for autoblessed comments: DS signs autobless policy evaluation decisions, stored in blessing relationship signature field and stream event payload. Updated Sections 5, 7.4, 8.3, 9, 10 |
| 2026-03-08 | Accuracy fixes: added `author_name` and `avatar` fields to well-known/polis schema; removed legacy manifest.json migration tables; replaced incorrect single default policy with actual 10-rule defaults across public/private files; added version header documentation for rules.jsonl; updated EvaluateExplicit outcome table with all four decisions (allow/deny/emit/omit) and EvalResult struct; fixed auto-bless example to use `emit` verb; expanded verb semantics documentation; added `version-history` to post frontmatter and `author` to comment frontmatter examples; simplified DM policy provenance text; added EvaluateWithLog to Go interface |
| 2026-03-07 | DS signature verification: DS envelope signing on all query responses, client-side DS + author signature verification, verification failure tracking and anomaly detection, updated Section 5 (Discovery Service Trust), Section 7.4 (DS Compromise), Section 10 (Future Considerations) |
| 2026-03-07 | Added DM security model: Ed25519→X25519 key conversion, NaCl box/secretbox encryption, instance-to-instance signed request auth, DM acceptance policies, attack vectors 7.14-7.20, feature analysis 8.8, updated known limitations |
| 2026-03-03 | Removed deprecated domain migration section (feature removed); fixed comment `in-reply-to` structure (`root-post` not `version`); renumbered Feature Security Analysis subsections |
| 2026-03-01 | Merged security model, .well-known/polis spec, and policies spec into unified document |

---

## 12. Feedback Welcome

If you find a security issue in polis, please report it responsibly. See the [security policy](SECURITY.md) for reporting instructions. Do not report security vulnerabilities through public GitHub issues.

polis has not been independently audited, and reviews are welcome. For questions about the security model or suggestions for improvements, [open an issue](https://github.com/polis-sites/polis/issues).
