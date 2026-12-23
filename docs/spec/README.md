# The polis specification

*the index of what is normative*

This is the list of documents a second implementation of polis is built from. A document listed here as **normative**
says what an implementation MUST do to interoperate; everything else in these docs explains, guides or describes one
implementation, and where it disagrees with a normative document, the normative document wins. Where a normative
document and the reference implementation disagree, that is a defect in one of them: report it.

**Stability, in one line:** every signed format is frozen forever; everything else may change before 1.0. The whole
statement is [stability.md](stability.md).

## Conventions

The keywords MUST, MUST NOT, REQUIRED, SHOULD, SHOULD NOT, RECOMMENDED and MAY are used as in
[RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174) when, and only
when, they appear in capitals. The documents in *Site documents* below use them throughout. The Signet specifications
were written before this index and state their requirements in prose, most of them marked ⛔: read a ⛔ sentence that says
what an implementation does as a MUST. Some ⛔ marks record history or advice to polis's own maintainers instead, and
some requirements there carry no mark; turning them into MUST and SHOULD is still to do.

Every normative document is written from what the reference implementation reads and writes, never from what it might
one day do. The reference implementation is the Go code in `cli-go/pkg/`.

## Where to start

- **Verifying what a site signed:** [signing base](../signet/spec/signing-base.md), then the
  [test vectors](../signet/spec/test-vectors.json), then [key history](../signet/spec/key-history.md).
- **Reading a site:** [`.well-known/polis`](well-known-polis.md), [`index.jsonl`](index-jsonl.md),
  [frontmatter](frontmatter.md), [object identity](object-identity.md).
- **Taking part in the network** (registering, commenting, being blessed): the
  [discovery service requests](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) (not yet a specification, below), then
  [witnesses](../signet/spec/witness.md) and the [policy grammar](../general/reference/policy-grammar.md).

## The documents

### Site documents — what a site publishes and how a reader finds it

| Document | What it specifies | Status | Stability |
|---|---|---|---|
| [`.well-known/polis`](well-known-polis.md) | the identity document: its members, which are required, how a pointer resolves, the addresses that are fixed, and how a discovery service's document differs | normative | may change before 1.0 |
| [`index.jsonl`](index-jsonl.md) | the content index: where it is, its lines and members, what `current_version` hashes, who writes it | normative | may change before 1.0 |
| [Post and comment frontmatter](frontmatter.md) | the frontmatter block, every field of a post and a comment, the `author` field, where the body starts and how it is hashed | normative | field set may change before 1.0; signed bytes frozen |
| [Object identity](object-identity.md) | the one address of a post or comment, to reply to, deduplicate on and cache under; moved posts; the legacy-address mapping | normative | may change before 1.0 |
| [Stability](stability.md) | what is frozen, versioned and changeable, and what 1.0 means | normative | — |

### Signed formats — Signet

| Document | What it specifies | Status | Stability |
|---|---|---|---|
| [Signing base](../signet/spec/signing-base.md) | the exact bytes every signature covers, for all eight signed shapes, the signature envelope, and how a verifier reports | normative | **frozen** |
| [Test vectors](../signet/spec/test-vectors.json) | byte-exact inputs, signing bases, keys and signatures for every type a site signs and a key handover. The messages-key signature and a discovery service's signatures are pinned in their own pages, not here | normative | **frozen** |
| [Key history](../signet/spec/key-history.md) | a site's published key chain, the rotation message, and how an old signature resolves to the key that made it | normative | signed bytes **frozen**; the chain's container is part of `.well-known/polis` |
| [Witnesses](../signet/spec/witness.md) | every signature a discovery service makes, and the witness set a site carries | normative | signed bytes **frozen** |
| [Licence](../signet/spec/license.md) | the signed licence and the terms block in frontmatter | normative | signed bytes **frozen** |
| [Attestation](../signet/spec/attestation.md) | the attestation record, the follow file and the blessing list | normative | signed bytes **frozen** |
| [Custody](../signet/spec/custody.md) | the actor registry and its countersignature | normative | signed bytes **frozen** |
| [Delegation](../signet/spec/delegation.md) | the grant, the in-signature agent marker, and live-grant resolution | normative | signed bytes **frozen** |
| [did:web](../signet/spec/did-web.md) | the polis `did:web` profile | normative | may change before 1.0 |

### Other protocol documents

| Document | What it specifies | Status | Stability |
|---|---|---|---|
| [Direct-message format](../../cli-go/pkg/dm/FORMAT.md) · [delivery protocol](../../cli-go/pkg/dm/PROTOCOL.md) | the bytes of an encrypted message, the messages key, and delivery between sites | normative | the messages-key signature **frozen**; the rest may change before 1.0 |
| [Discovery service requests](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) · [with an agent's marker](../signet/spec/delegation.md) | the signed payloads for registering a site, registering content, deciding a blessing and telling the service about a key rotation, and the signed headers of a private read. ⚠️ Not yet a specification of its own: these pages describe the service, and there are no test vectors for these requests | informative | may change before 1.0 |
| [Policy grammar](../general/reference/policy-grammar.md) | inbound policy rules and their layers | normative | may change before 1.0 |
| [Site API](../api/developer/site-api.md) | `/v1`, as each site describes it at `/v1/openapi.json` | the served description is normative | versioned, and may change before 1.0 |

### Informative, not normative

[Content system](../general/concepts/content-system.md) (the reference implementation's file layout and `bundle.json`),
the [command reference](../cli/user/command-reference.md), the concept pages, guides, recipes and handbook tours. They
explain and they are kept true, but an implementation is not required to match them.

## Custom content types are unsigned

⚠️ **A content type declared by a bundle other than `pub.polis.core` has no signed form yet.** The signing base is a
closed list of eight shapes, all of them core types, and there is no generic rule for signing a type outside it. A
custom type's files are therefore **unsigned**: a reader MUST treat them as unsigned, and MUST NOT verify one by
guessing which family it belongs to. Bundles can declare new types, and those types can be rendered, listed and served;
they cannot yet be signed. A generic signing rule for declared types would be an addition to the signing base, and it
would arrive as a new, announced version of it.

## What isn't specified yet

These are needed to build some parts of polis, and no normative document holds them yet. Until one does, the reference
implementation is the only statement of them.

- **Requests to a discovery service.** Registering a site, registering content (which is also a comment's blessing
  request), deciding a blessing, unpublishing, telling the service about a key rotation or a branch, sending a stream
  event, and the signed headers of a private read. The payloads are shown in the
  [discovery service's API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md), and four of them, with their golden bytes, in
  [delegation §5.3](../signet/spec/delegation.md). ⚠️ They are written with different escaping from signed files:
  [delegation §5](../signet/spec/delegation.md) says how. There are no test vectors for them.
- **The tag file's rules.** [The signing base](../signet/spec/signing-base.md) gives its signed fields; its path, the
  rules for a tag's name and what it may tag are only in the reference code (`cli-go/pkg/tag`).
- **A comment's life end to end**, from writing it to its entry in the post author's blessing list. The parts are here
  (frontmatter, object identity, the blessing list, the discovery service's requests); the sequence is described only in
  [the content system](../general/concepts/content-system.md).
- **The version history beside each post** (`.versions/`): published, read by `polis extract`, and not specified.
- **An agent with its own key** (delegation's mode B): reserved, not specified.
- **Signing a custom content type**: see above.

## What conformance means

polis is a set of documents other software can produce and check, not a certification. An implementation interoperates
when what it writes is accepted by the reference reader and what the reference writer produces is accepted by it, and
the cheapest proof is that it reproduces the [test vectors](../signet/spec/test-vectors.json) and gets the reference
verifier's answer on a live site ([verify a site](../signet/recipes/05-verify-a-site.md)).

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
