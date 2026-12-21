# The identity document — `.well-known/polis`

*for implementers, including anyone writing a second implementation*

*For* [Developers](../README.md#building-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *About* [Identity](../general/README.md#identity) — *Kind* [Spec](../README.md#kinds-of-page) — *Code* [`cli-go/pkg/site/wellknown.go`](../../cli-go/pkg/site/wellknown.go) — *See also* [spec](../signet/spec/key-history.md) · [recipe](../signet/recipes/05-verify-a-site.md)

**Status:** normative. **Stability:** may change before 1.0 (see [stability](stability.md)). The keywords MUST, MUST NOT,
SHOULD, SHOULD NOT and MAY are used as in [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and
[RFC 8174](https://www.rfc-editor.org/rfc/rfc8174) when, and only when, they appear in capitals.

This page is written from what the reference implementation reads and writes (`cli-go/pkg/site/wellknown.go`,
`cli-go/pkg/sitecheck/remote.go`). Where it says what "the reference reader" does, that is a fact about that code, stated
so that a second implementation can agree with it.

## 1 What it is

Every polis site publishes one JSON document at `<base>/.well-known/polis`, where `<base>` is the site's base URL (an
`https` origin with no path: a base URL with a path is not supported, [object identity](object-identity.md#2-the-address-of-an-object)). It names the site's identity key and points at everything else a reader needs.

- It MUST be a single JSON object, UTF-8, served with a 2xx status.
- It is **unsigned**. It is bound to the domain by TLS: fetching it from the domain over `https` is the same act that
  establishes the domain is the domain. Signing it would mean signing with the key it exists to publish. A reader
  MUST fetch it over `https` from the site itself, and MUST NOT accept a copy from anywhere else as the site's key.
- Writers in the reference implementation emit it pretty-printed with two-space indentation, members in byte order of
  their names, and a trailing newline. Readers MUST NOT depend on member order or whitespace.

## 2 Members

| Member | Type | Presence | Meaning |
|---|---|---|---|
| `public_key` | string | **REQUIRED** | The site's current Ed25519 identity key in OpenSSH public-key form, `ssh-ed25519 <base64> [comment]`. Every signature the site makes verifies against this key or a key in `public_key_history` |
| `version` | string | written always | The **generator** that last wrote the file: `polis-cli-go/<version>` or `polis-cli/<version>`, where `<version>` is a release number that may carry a build suffix (`0.73.0+8714de42a` on polis.pub). Readers MUST treat it as opaque. ⚠️ It is not a schema version: this document has none |
| `author_name` | string | written always | Display name. MAY be empty |
| `created` | string | written always | RFC 3339 UTC timestamp of `polis init`. Fixed thereafter |
| `site_title` | string | OPTIONAL | Display title |
| `email` | string | OPTIONAL | A contact address. Historically the author identity of comments; see [frontmatter §3](frontmatter.md#3-comment-frontmatter) |
| `language` | string | OPTIONAL | BCP 47 tag of the language the site is written in. Absent means English |
| `avatar` | object | OPTIONAL | Display styling: `bg`, `fg` (colours, required within the object), `border`, `border_w`, `pattern`, `pattern_color` |
| `bundles` | object | OPTIONAL | Map of bundle name → `{"path": <pointer>}` to the bundle's `bundle.json`. A listed bundle is active |
| `public_key_history` | object | OPTIONAL | The site's key chain, `current` plus `history`. Specified in [key history](../signet/spec/key-history.md) |
| `public_key_messages` | object | OPTIONAL | The direct-message key, signed by the identity key. Specified in the [delivery protocol](../../cli-go/pkg/dm/PROTOCOL.md) |
| `license` | string | OPTIONAL | Pointer (§3) to the site's signed `license.json`. Absent means the author has stated no terms. Specified in [licence](../signet/spec/license.md) |
| `witnesses` | string | OPTIONAL | Pointer (§3) to the site's witness set. Specified in [witnesses](../signet/spec/witness.md) |
| `agents` | string | OPTIONAL | Pointer (§3) to the generated `agents.json` projection of the site's grants. Specified in [delegation](../signet/spec/delegation.md) |
| `actor_registry` | string | OPTIONAL | Pointer (§3) to an operator's signed actor registry. Specified in [custody](../signet/spec/custody.md) |
| `operator` | string | OPTIONAL | On an actor's site only: the bare domain of the operator that runs it. ⚠️ A **claim**, corroborated only by that operator's registry listing this domain ([custody](../signet/spec/custody.md)) |
| `api` | object | OPTIONAL | Where the site's API describes itself: `description` (absolute URL of the OpenAPI document), `version` (`"v1"`), and `mcp` (absolute URL, OPTIONAL). Absent when the site has no API an outsider can reach |

Rules that apply to every member:

- A reader MUST require only `public_key`. The reference reader reports a document that parses and names a
  `public_key` as a served identity, and every other check is per member.
- An absent OPTIONAL member is a defined state ("not stated"), never an error.
- ⛔ **A reader MUST ignore a member it does not recognise**, and a writer that rewrites the document MUST preserve every
  member it does not model, byte for byte as JSON values. The reference writers do (`WellKnown.Extra`). This document
  is unsigned, so preserving is safe; a signed artifact takes the opposite rule (it refuses to be rewritten), stated in
  the [signing base](../signet/spec/signing-base.md).
- ⛔ A writer MUST NOT drop or change `public_key`, `public_key_history` or `public_key_messages` except as a key
  rotation or a messages-key republish. A chain dropped cannot be restored: its entries carry signatures by keys that
  no longer exist.
- **Legacy members.** Older writers emitted `active_theme`, `installed_bundles`, and an `active` member inside each
  `bundles` entry. Readers MUST ignore them. Older writers also wrote the display name as `author`; a reader MAY fall
  back to it when `author_name` is absent, as the reference HTTP reader does. The reference implementation's migrations remove them from sites it looks
  after.

## 3 Pointers, and how one resolves

A **pointer** is a member whose value is the address of another document on the same site: `license`, `witnesses`,
`agents`, `actor_registry`, and each `bundles.<name>.path`.

Live sites carry pointers in three spellings, and all three are one form:

| Spelling | Example | Where it comes from |
|---|---|---|
| relative | `content/pub.polis.core/bundle.json` | every `bundles` entry |
| root-relative | `/content/pub.polis.core/license/license.json` | `license`, `witnesses`, `actor_registry` |
| root-relative, under a type's **mount** | `/attestations/agents.json` | `agents`, whose file is written under the attestation type's rendered mount rather than its content directory |

⛔ **The rule: a pointer is a site path, resolved against the site's base URL, never against the document's own URL.**

1. Remove one leading `/` if present.
2. A writer MUST write a path with no scheme, no host, no `..` or `.` segments, no backslash, no NUL, and no query or
   fragment. A reader SHOULD refuse any other value. (The reference implementation refuses one when it reads a site's own
   files, where a `..` would walk out of the site; its HTTP reader joins and fetches, and leaves the rest to the server.)
3. The document is at `<base>/<result>`.

So `content/x.json` and `/content/x.json` name the same document. ⚠️ This is **not** RFC 3986 reference resolution:
resolving `content/x.json` against `https://alice.example/.well-known/polis` the RFC way gives
`/.well-known/content/x.json`, which is wrong.

- Writers SHOULD write the root-relative spelling. The reference writers do for every pointer except `bundles`, which
  keeps the relative spelling it has always had.
- Writers MUST NOT write an absolute URL in a pointer. No reference reader resolves one.
- A pointer that resolves to nothing is **not** benign: the site advertises a document and serves none. A reader
  SHOULD report it, and MUST NOT treat it as the member being absent.
- `api` is not a pointer in this sense. Its values are absolute URLs, and a reader uses them as given. `operator` is a
  bare domain.

## 4 Addresses that are fixed, not pointed to

⚠️ **Discovery is by pointer wherever a pointer exists — and for some documents none does yet.** These are found at a
fixed address. A reader MUST look for them there, and a writer MUST put them there:

| Document | Address | Notes |
|---|---|---|
| The identity document | `/.well-known/polis` | this page |
| The `did:web` document | `/.well-known/did.json` | fixed by `did:web` itself; see [did:web](../signet/spec/did-web.md) |
| The content index | `/content/pub.polis.core/index.jsonl` | see [index.jsonl §2](index-jsonl.md#2-where-it-is) for why this is fixed for a remote reader |
| The follow file | `/content/pub.polis.core/follow/following.json` | signed; see [attestation](../signet/spec/attestation.md) |
| The blessing list | `/content/pub.polis.core/comment/blessed.json` | signed; see [attestation](../signet/spec/attestation.md) |
| The inbound policy | `/policies/rules.jsonl` | see [policy grammar](../general/reference/policy-grammar.md) |

A site whose `bundle.json` declares a different `dir` for the core types still publishes these files at these addresses
today, because every remote reader looks there. Moving one is a future change that adds a pointer first; until it has,
the address is the specification.

## 5 A discovery service's `.well-known/polis` is a different document

A discovery service also serves `/.well-known/polis`, and it is **not** a site identity document. It carries
`public_key` (the service's own signing key), `key_id`, `signing_algorithm` and, where the service publishes one, a
`public_key_history` of its own keys ([witnesses](../signet/spec/witness.md)). It carries no `author_name`, `created` or
pointers. Its `public_key` is served as a bare base64 Ed25519 key, not in OpenSSH form.

A reader MUST NOT treat a discovery service's document as a site's. The two are told apart by what the reader went to
fetch: a site's base URL, or the discovery service it is configured with. A reader that must decide from the bytes alone
uses the presence of `key_id` and `signing_algorithm`, which a site's document never carries. It MUST NOT go by the form
of `public_key`: a discovery service's key may be bare base64 or `ssh-ed25519 …` ([witnesses](../signet/spec/witness.md)). How a discovery service's
signatures are checked is [witnesses](../signet/spec/witness.md).

## 6 What a reader can conclude

From this document alone a reader learns which key the site claims now (`public_key`), which keys it has held
(`public_key_history`), and where its other documents are. It learns nothing signed: every member is the site's
unsigned word, bound only by TLS. In particular `operator` and `author_name` are claims, and `api` is a place to ask, not
a statement of what the site permits.

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
