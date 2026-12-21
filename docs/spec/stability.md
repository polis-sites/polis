# Stability — what is frozen, what is versioned, what can change

*for implementers, and anyone deciding whether to build on polis before 1.0*

*For* [Developers](../README.md#building-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Spec](../README.md#kinds-of-page) — *See also* [spec](../signet/spec/signing-base.md) · [reference](../api/developer/reference.md)

polis is at version 0.x and releases often. This page says which parts of it that number tells you nothing about,
because they do not change, and which parts it does.

**The promise is about signatures, and only signatures.** Everything signed is frozen. Everything else may change before
1.0, and this page says so plainly rather than implying more.

## 1 Frozen: every signed format

These never change, in any version:

- **The signing base, `pub.polis.signing-base.v1`**, and the bytes it covers for every signed shape: the two Markdown
  types (post, comment) and the six canonical-JSON types (licence, follow file, tag file, blessing list, attestation,
  actor registry), including each type's field order and escaping ([signing base](../signet/spec/signing-base.md)).
- **The signature envelope**: Ed25519 in the SSH signature format, namespace `file` for everything a site's key signs, hash `sha512`
  ([signing base §3](../signet/spec/signing-base.md)).
- **The other signed messages**: the key-rotation handover message ([key history](../signet/spec/key-history.md)), the
  messages-key block's signature ([delivery protocol](../../cli-go/pkg/dm/PROTOCOL.md)), and the discovery service's
  signatures, witness records and its own key handover, under namespace `pub.polis.ds.key-handover`
  ([witnesses](../signet/spec/witness.md)).
- **The byte-exact test vectors** for the eight shapes and the key-rotation message
  ([`test-vectors.json`](../signet/spec/test-vectors.json)); the others' bytes are pinned in their own pages. A vector that
  verifies today verifies forever.

What "frozen" means, precisely:

1. **A signature that verifies under this specification verifies under every later one.** Old artifacts are cached on
   other people's sites and in archives their authors cannot reach, and most were made by keys on other people's
   machines, so nothing can be re-signed.
2. **No covered byte is ever reinterpreted.** A change that would alter the bytes a signature covers is not made, even if
   it is an improvement.
3. **v1 is never retired**, and carries no version marker. A future signing base announces itself in a signed field.
4. **Verifiers are tolerant.** A verifier that meets a signed field it does not recognise reports the artifact as
   `unknown`, never `invalid` ([signing base §6.1](../signet/spec/signing-base.md)). That is what lets a later writer add
   a signed field without every deployed verifier calling good files forged.

## 2 Versioned: where a version number tells you something

- **The site API, `/v1`**, described at `/v1/openapi.json`, with the version a site serves named in its
  [`.well-known/polis`](well-known-polis.md) `api` member. ⚠️ **The `v1` in the path is a name, not yet a promise:**
  before 1.0, `/v1` may still change, and the description it serves is the contract for that site at that time.
- **Versioned field sets inside signed artifacts**: a licence's `v` and `profile`, an actor registry's `v`. A new version
  of one of these is a new value, never a new meaning for an old one, because the old one is signed.
- **The signing base's own name**, `pub.polis.signing-base.v1`, which exists so that a v2 could ever be defined.

## 3 May change before 1.0

Everything not listed in §1 may change before 1.0. In particular:

- [`.well-known/polis`](well-known-polis.md): its members, the fixed addresses it does not yet point to, and how
  pointers are spelled. (A writer never drops the key members; that is a rule about writers, not a stability promise.)
- [`index.jsonl`](index-jsonl.md): its location, members and order.
- [Post and comment frontmatter](frontmatter.md): which fields new files carry, their order and layout. A file already
  written keeps verifying (§1); a file written next year may carry fields this year's reader has not seen, and readers
  are required to ignore them.
- [Object identity](object-identity.md): the address layout and the legacy mapping.
- The site API (`/v1`), the discovery service's API, and the agent tools generated from them.
- **Request signatures**: what a site signs to authenticate a request, to a discovery service (registering, rotating,
  relationships, stream events, admin calls) or to another site (the direct-message delivery headers). They belong to the
  API they authenticate and may change with it. They are not among the signed formats of §1.
- The CLI's commands, flags and `--json` output; the rendered HTML, shapes and themes; the hosted service's behaviour.

The rules these documents already impose on readers (ignore what you do not recognise, follow pointers, do not assume
order) are there so that most of these changes do not break a careful reader. They are not a guarantee that none will.
Changes are recorded in the release notes, and a release that needs action says so at the top.

## 4 What 1.0 means

**1.0 is when the unsigned documents are declared stable**: `.well-known/polis`, `index.jsonl`, the frontmatter field set,
object identity and the `/v1` API join the signed formats under a stability promise of their own. No date or trigger for
that is set, and this page will say what the promise is when it is made. Until then, the only promise is §1.

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
