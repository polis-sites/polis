# Signet

**Signet is the identity and trust layer of polis** — the set of specifications covering who a
person is and how they prove what they made, state the terms it may be used under, vouch for someone
else, and let something act on their behalf.

It is not a product, a service, or an add-on. It is the name for the specs, so that implementers,
standards bodies, and anyone building against polis have something to reference. **A polis user never
"uses Signet"** — they set terms on a post, or see that a signature verified.

**Signet is not a blockchain, and it is not Bitcoin's signet test network (BIP 325).** It shares only the
word. Its signatures are Ed25519 over files served from ordinary websites: nothing is mined, there is no
ledger, and there is no token.

> **New to all of this?** Start with the [illustrated guide](https://polis.pub/for/trust) — one
> person's story in seven short chapters, each folding down to the mechanism underneath it and then
> to the real bytes. It assumes nothing, and it says plainly what each part does not do.
>
> **New here and already familiar with the identity field?** Start with
> [`overview.md`](overview.md) — how polis thinks about identity and trust, the standards it
> implements and declines, and what it has not solved, on one page.
>
> **Building on polis?** Start with [`concepts/graph.md`](concepts/graph.md), then the
> [recipe book](recipes/README.md). The specs are for writing a second implementation; you do not
> need them to issue, read or verify a claim.

## What it covers

| | |
|---|---|
| **Identity** | a domain and a keypair — also published as a conformant `did:web` document |
| **Attribution** | *this is mine*, provable and tamper-evident, and it survives leaving your site |
| **Consent & licence** | *here are my terms* — machine-readable, signed by the author, travelling with the work |
| **Attestation** | *I claim this about that* — one identity signing a statement about a subject, pinnable to exact bytes |
| **Delegation** | *this may act for me*, scoped and revocable. Today the agent signs with your key, marking each act as its own; delegating without handing over the key is a later mode, not yet built |
| **Verification** | whether a thing is signed and whether it verifies — stated as fact, never adjudicated |

## The two laws

Everything here obeys both. They are the shortest accurate description of the design.

**1 · Signed is portable and permanent. Computed is per-viewer and disposable.**
Never sign a computation; never compute what should be signed. This is why polis has attestations and
not scores: the evidence travels, the judgment is recomputed by whoever is asking.

**2 · The protocol states facts. Consumers hold policy.**
Whether something is signed, and whether the signature verifies, are facts. Whether that makes it
acceptable is a judgment belonging to whoever is asking — never to the verifier, and never to a
version gate. A producer may sign or not; a consumer may hold that against them.

## Status

What Signet does today, what is built and not yet live, what is designed and not built, and what is
still open. The pages that document it follow.

### Shipped

- **Identity:** a domain and a key, also published as a `did:web` document.
- **Key history:** every key a site has held, each handover signed by the key before it, so a
  rotated site's older work still verifies. A rotation carries the discovery service's witness.
- **Attribution:** posts and comments are signed over a specified signing base, with byte-exact
  test vectors for a second implementation.
- **Terms:** a signed licence, stated by the author and carried in each work. On polis.pub it also
  decides which AI training crawlers get a page.
- **Attestations:** one site signing a claim about another, pinned to exact bytes and withdrawn
  by a signed withdrawal. The follow list and the blessing list are signed too.
- **Witnesses:** a discovery service's signed record that it saw exact bytes at a time the site did
  not choose.
- **The discovery service's own key history**, so a witness made under a retired key can be shown
  to have been the service's at the time ([witness §2](spec/witness.md#the-dss-own-key-history)).
  `ds.polis.pub` publishes it in its `.well-known/polis`.
- **Custody, made visible:** an operator's signed list of the actors it runs, and a tenant's own
  check of what was signed in their name (`polis actor verify --custody`). polis.pub also publishes a signed
  declaration for each site whose key it holds ([custody](spec/custody.md)); another operator has to switch that on.
- **Delegation, for agents that use your key:** a signed grant, and a marker inside every act the
  agent signs. Rosie works this way, and so does an agent connected to a site's API.
- **Verification:** `polis validate` checks a site from anywhere, through its key history. A field
  a verifier does not recognise reads as unknown, never as invalid.

### Designed, not built

- **Delegation without handing over the key:** an agent that signs with its own key and names the
  person it acts for. Specified in [delegation](spec/delegation.md); there is no consumer yet.
- **The derivation map** below.

### Open

- **Pre-rotation.** Whoever holds the current key can rotate it, so a thief who rotates first wins.
  Whether key history should commit to the next key in advance is undecided
  ([what we haven't solved](overview.md#what-we-havent-solved)).
- **Pinning a site's key.** A verifier trusts the key a domain serves when it first looks.
- **Reputation.** polis computes no score; whether to build a reputation query over attestations is
  undecided. The argument for computing it rather than storing it is not written yet
  ([trust](concepts/trust.md)).
- **A subject's assent to a claim made about them.** No predicate is reserved, because what assent
  means is unsettled ([recipes](recipes/README.md#what-you-cannot-build-yet)).
- **Identity after losing a domain.** Two sites can each sign that the other is the same party, but
  no such pair exists on two independently keyed domains, and what the claim is worth once the old
  domain changes hands is unsettled.
- **Post-quantum signatures.** Ed25519 only. A new algorithm would be a new signed format, and
  existing signatures would stay Ed25519.

### The pages

Every page below is written. Where a page is only partly written, or covers something only partly
built, its row says so.

#### Concepts — what it is and why
*for reviewers, and anyone deciding whether this is sound*

| Page | Status |
|---|---|
| [`concepts/identity.md`](concepts/identity.md) — domain + key, actors as citizens, did:web | **shipped** — domain + key, did:web, and *actors as citizens*: an actor that signs as itself instead of borrowing a tenant's name |
| [`concepts/assertions.md`](concepts/assertions.md) — attribution, licence, attestation, counter-signature | **shipped** — all four written; counter-signature turns out to be a pair of attestations rather than a fourth thing |
| [`concepts/trust.md`](concepts/trust.md) — why reputation is computed and never stored | **partial** — *why edges are signed* written; the computed-reputation argument arrives with the capability |
| [`concepts/verification.md`](concepts/verification.md) — facts vs judgments, and what a consumer decides | **shipped** — the line between fact and judgment, the integrity observation a publishing verifier emits, how it avoids being wrong, and what a withdrawal cannot reach |
| [`concepts/projection.md`](concepts/projection.md) — **the primitives recombine: why polis is a substrate rather than a conformance target** | **shipped** — the rule, the trust triangle and its bounded claim, and the test that keeps the claim honest (sufficiency, not support) |
| [`concepts/delegation.md`](concepts/delegation.md) — a user letting software decide some things for them: the grant, the marker, revocation, and what the marker does not prove | **shipped** — one user agent today |
| [`concepts/graph.md`](concepts/graph.md) — **the attestation and identity graph, end to end:** nodes, edges, the trust triangle, what a reader verifies and what stays policy | **shipped** — and the entry point for developers; it states where the model stops, including the two things three signatures do not span |

### Spec — how to implement it
*for implementers, including anyone writing a second implementation*

These are listed, with the site-document specs (`.well-known/polis`, `index.jsonl`, frontmatter, object identity)
and each document's stability promise, in the [specification index](../spec/README.md).

| Page | Status |
|---|---|
| [`spec/signing-base.md`](spec/signing-base.md) — the canonical signing base for every signed object | **shipped** — all eight signed shapes, both families, with worked examples checked against the implementation mechanically |
| [`spec/license.md`](spec/license.md) — the signed consent/licence format | **shipped** |
| [`spec/attestation.md`](spec/attestation.md) — subject × predicate, the wire shape | **shipped** — the attestation record, the signed follow file and the signed blessing list |
| [`spec/custody.md`](spec/custody.md) — the operator holds the key; nothing is revocable | **shipped** — the actor registry, its signing base, the countersignature and the stranger's check; and the tenant half: the operator's per-tenant custody declaration, the tenant's grant, and the tenant's own check |
| [`spec/delegation.md`](spec/delegation.md) — scoped, **revocable** authority a tenant grants | **shipped for one agent** — the grant, the in-signature marker and live-grant resolution, implemented for Rosie |
| [`spec/did-web.md`](spec/did-web.md) — the polis did:web profile | **shipped** |
| [`spec/key-history.md`](spec/key-history.md) — a site's own published key history, so old signatures survive a rotation | **shipped** — the format, the verifier walk, and the resolution rule that makes a rotated site's older artifacts verify; rotations now carry discovery-service witnesses |
| [`spec/witness.md`](spec/witness.md) — every signature a discovery service makes, and the witness a site carries | **shipped** — the shared envelope, the four DS signatures, the witness record and its golden bytes, how a verifier checks one, and what a witness does not protect against |
| [`spec/test-vectors.json`](spec/test-vectors.json) — **byte-exact test vectors for a second implementation**: for every signed type, the input, the exact signing-base bytes, a throwaway public key and a signature that verifies, plus a key handover and the artifacts a verifier must resolve through it | **shipped** — generated by the reference implementation's own signing and verifying code, and a test fails when the two disagree. ⚠️ **Where it differs from RFC 8785:** JSON fields keep a fixed per-type order instead of sorted keys, and `<`, `>`, `&` are escaped as `\u003c`, `\u003e`, `\u0026`; **why:** that is what production already signed, and those signatures cannot be re-made |

> [`spec/signing-base.md`](spec/signing-base.md) is the load-bearing document. **The test is that a
> second implementation could be built from it alone** — so its worked examples are compared against
> the implementation's own golden bytes on every test run rather than transcribed by hand.

**Licence.** The specs and their test vectors are licensed under [CC-BY-4.0](spec/LICENSE), not the
AGPL that covers the rest of polis ([NOTICE](spec/NOTICE)). The Go packages a second implementation
is most likely to reuse, `cli-go/pkg/signing` (the signing base), `cli-go/pkg/did` and
`cli-go/pkg/storage`, are licensed under Apache-2.0. You can implement the specs without taking on the AGPL.

### Guides — how to use it
*for people running a polis site*

| Page | Status |
|---|---|
| [`guides/set-your-terms.md`](guides/set-your-terms.md) | **shipped** |
| [`guides/attest.md`](guides/attest.md) — making a claim about someone else's work | **shipped** |
| [`guides/verify-content.md`](guides/verify-content.md) — checking a site, from anywhere, trusting nothing | **shipped** |
| [`guides/network-health.md`](guides/network-health.md) — what the operator's Judge could not verify, and how to tell a quiet Judge from a muted one | **shipped** |
| [`guides/who-blessed-this.md`](guides/who-blessed-this.md) — whether a blessing was decided by a person or by their agent, and under what grant | **shipped** |

### Recipes — build with it
*Issuing claims from an app, reading the graph, verifying a chain*

| Page | Status |
|---|---|
| [`recipes/README.md`](recipes/README.md) — the recipe book: task-first, each with the records it produces, the commands, and how to verify it from another machine | **shipped** — fifteen recipes, fourteen of them run end to end on every test run (recipe 7 is parked and says so), and the list of what cannot be built yet |

> **Every runnable recipe is exercised by a test**, the same way the spec's worked examples are checked
> against the implementation. A recipe that cannot yet be written is listed as a gap, with the work
> that will unblock it — never papered over.

## The map

*The derivation map is not drawn yet.* It will be a single diagram of how everything in polis derives
from three owned primitives — identity, content, relationships — carrying three dimensions: what is
**shipped vs designed vs open**, what is **inherited from the web vs polis's own**, and what genuinely
**derives** from what versus what is merely adjacent.

It doubles as this project's status board, and it is kept honest structurally: a node turns from
*designed* to *shipped* only when the work that shipped it says so.

## See also

- [`../general/vision.md`](../general/vision.md) — why polis exists; Signet is steps one through three made concrete
- [`../general/security/security-model.md`](../general/security/security-model.md) — cryptographic foundations and threat model
- [`../general/reference/policy-grammar.md`](../general/reference/policy-grammar.md) — **inbound** policy (who may interact with you), distinct from a **licence** (what others may do with your work)
- [`../general/concepts/content-types.md`](../general/concepts/content-types.md) — the data model these specs extend
