# Direct Message Encryption

*For* [Writers](../../README.md#writing-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *About* [Relationships](../README.md#relationships) — *Kind* [Concept](../../README.md#kinds-of-page) — *See also* [spec](../../../cli-go/pkg/dm/FORMAT.md) · [spec](../../../cli-go/pkg/dm/PROTOCOL.md) · [tour](../../handbook/dm-encryption.md) · no recipe yet

This is the authoritative treatment of direct-message (DM) confidentiality in polis: what it
protects, what it does **not**, and exactly how it works. It is written to be checked — every
claim is scoped, and every limit is named. If a sentence here reads as a softer promise than
the mechanism can keep, it is a bug; file it.

The companion specs are `cli-go/pkg/dm/FORMAT.md` (the at-rest crypto format, independently
implementable) and `cli-go/pkg/dm/PROTOCOL.md` (the wire/delivery protocol). Where this doc
and the code disagree, the code wins. For a guided walk through the actual source — how a
message gets encrypted, delivered, stored, and unlocked — see the tour at
[`../../handbook/dm-encryption.md`](../../handbook/dm-encryption.md).

---

## In plain language

If you only read one section, read this one.

- **Your messages are sealed with a key made from a password we never receive.** When you set
  a message password, the key that unlocks your messages is derived from that password **in
  your browser**. The server never sees the password, the key, or your decrypted messages —
  so there is nothing on our side to read your message *content* with, and nothing to hand
  over if someone demands it.
- **There is no reset, by design.** Because we never hold your password, we cannot reset it.
  If you forget it, the **recovery phrase** (12 words, shown once when you set the password) is
  the only spare key. **Lose both the password and the recovery phrase and the messages are
  gone for good** — even to you. That is the honest cost of us not being able to read them.
- **Until you set a password, we can read your messages.** New accounts start with zero-setup
  messaging: messages you receive before you set a password are sealed with a key the server
  holds, so they are operator-readable. This is the **bootstrap window**. The guarantee is
  "private from the moment you **both** have a password," not "private always." You can close your
  side of the window by setting a password before any message arrives.
- **It takes both of you.** Either person's key opens a conversation. If the other person has not set a
  password, their site holds their key, so whoever runs their site can read the messages you exchange, yours
  included. On polis.pub that is the same operator for both of you. The app warns you before you write to
  someone with no password.
- **Whoever holds your site's key can swap your messages key. A sender who has written to you
  before is stopped and told.** On polis.pub that is us: we hold the key that signs your site's
  identity, so we could publish a new messages key that we hold, and messages sealed to it
  *after* that would be readable by us. Messages already sealed stay sealed. A sender's site
  keeps the key it first sealed a message to you with, and refuses to send to a different one
  until the sender compares fingerprints with you and accepts it. That catches a swap after the
  first message; comparing fingerprints catches one before it. ⚠️ On a hosted site the check
  runs on the host's server and in your browser on code the host serves, so it makes a swap by
  that host harder and visible to anyone who compares with their own tools, but cannot make it
  impossible. **Only a self-hosted sender is fully protected.** See [A host can substitute the
  messages key](#key-substitution) and [Comparing messages keys](#comparing-keys).
- **We see *that* you message, not *what*.** "We can't read your DMs" is about **content**.
  The operators of your site and your correspondent's site still see who messages whom,
  when, and how often. That is metadata, and a federated network exposes peer domains anyway.
- **Keep your own copies.** Export your site (it includes your messages as ciphertext) and you
  can read them offline forever with your password — see [Reading your messages
  offline](#local-decryption). We never offer a plaintext download; decryption happens only on
  your machine.

The rest of this document is the precise version of the above. Terms in **bold** on first use
are defined in the [Glossary](#glossary).

---

<a id="what-this-protects"></a>

## What this protects — and what it does not {#what-this-protects}

Claims are scoped honestly here so they survive review.

### Protected

Once you have set a password, for every message sealed after the [bootstrap
window](#bootstrap-window), confidentiality of **content** is reduced to **offline brute-force
of the wrapped key blob — i.e. as strong as your password plus the Argon2id cost**. That holds
against:

- A stolen volume snapshot, backup, or decommissioned disk.
- A remote-code-execution breach that grabs data at rest.
- A subpoena served on stored data.
- An honest operator who is later breached.
- **The operator's own ability to read your messages**, at rest or in transit, for any epoch
  past the bootstrap window **on both sides**, as long as the messages were sealed to messages keys the two of
  you made. A correspondent with no password leaves the conversation readable by whoever runs their site.
  An operator that publishes a substitute key can read what is sealed to it afterwards; see
  [NOT protected](#key-substitution).

In all of these the server never holds your password or the unwrapped key, so every party —
**including the operator** — is demoted from instant reader to offline brute-forcer. A strong
password plus Argon2id makes that infeasible.

### NOT protected

- **An actively malicious operator serving tampered code.** The server ships the JavaScript
  that handles your password; an operator who is *currently* evil can serve poisoned JS that
  captures the password as you type it. It cannot retroactively read messages sealed before it
  turned evil without you logging in again under the poisoned code, but this is the
  irreducible weakness of all browser-delivered end-to-end encryption. Mitigations: a strict
  Content-Security-Policy on the admin app, and the **offline read path** (export + local
  decryption — code you control, not the operator's served JS) as the high-assurance escape.
  We document this; we do not hide it.
- <a id="key-substitution"></a>**A host can substitute the messages key.** A sender seals to
  the messages key the recipient's `.well-known/polis` publishes, after checking that the
  recipient's identity key signed it. So anyone who holds the recipient's identity key can sign
  a new messages key of their own. On polis.pub the operator holds every tenant's identity key,
  so the operator can do this; so can whoever controls what the recipient's site serves (it can
  publish a new identity key too). Messages sealed before the switch stay sealed, and the
  owner's password and recovery phrase are not exposed; what is at stake is every message sealed
  to the substitute. What stands in the way is **pinning**: the sender's site keeps the first
  key it sealed a message to, and a send to any other key is refused until the sender accepts
  it, ideally after comparing fingerprints with the recipient ([Comparing messages
  keys](#comparing-keys)). What that does and does not protect:
  - **A self-hosted sender** (the CLI, or `polis serve` on the sender's own machine) is fully
    protected after the first message: the pin is on the sender's own disk and is checked by
    the sender's own code, so a key published later by anyone is refused and shown. Comparing
    fingerprints with the CLI before the first message closes that first-use gap too.
  - **A hosted sender** (polis.pub, or any instance someone else runs) is protected against
    everyone *except its own host*. The pin is kept and checked on the host's server, and a
    sender with a messages password seals in the browser, on code the host serves. A swap by
    any other party (the recipient's host, when it is a different one) is caught as above. A
    swap by the sender's own host, which on polis.pub is the same operator as the recipient's
    when both are tenants, now needs more than a new key: the host would also have to defeat
    the check, by changing the pin, the code it serves, or the fingerprints it shows. That
    raises the bar and makes the swap visible to anyone who compares fingerprints with tools
    the host does not control. It cannot make it impossible.
  - **Not protected at all:** a first message sent without comparing fingerprints (trust on
    first use: a key swapped before it is the key that gets pinned), and a new key accepted
    without comparing.
  The operator's own checks catch a messages key whose signature fails, not one the identity
  key really signed.
- **Metadata.** The two endpoint operators — the hosts of the sender's and the recipient's
  sites — still see who messages whom, when, frequency, and message sizes. "We can't read
  your DMs" means **content**. Because delivery is [point-to-point](#delivery), no discovery
  service is in the path to learn even the metadata; the exposure is to the endpoint operators only. When both of you
  are on polis.pub, that is one operator, which sees both ends.
- **The bootstrap window.** Messages received before you set a password are sealed to a
  server-held key and are operator-readable. See [The bootstrap window](#bootstrap-window).
- **Weak passwords.** The entire guarantee is "as strong as your password." A weak password,
  against an exfiltrated blob, falls to offline cracking. polis does not check how
  strong yours is: it accepts any password, so choose a long one. The recovery phrase is always strong.
- **Intra-epoch forward secrecy.** All messages in one [epoch](#glossary) share a single key;
  compromising that key exposes the whole epoch. This is an accepted trade for a simple
  mailbox model. Rotating to a new epoch bounds the exposure going forward.

---

<a id="how-it-works"></a>

## How it works {#how-it-works}

### A separate key for messages

DMs do **not** reuse your Ed25519 identity (signing) key. Each site has an independent
X25519 **messages key** per [epoch](#glossary), published in `.well-known/polis` as a
`public_key_messages` block and **signed by the identity key**. A sender checks that
signature, so a messages key the identity key did not sign is refused. That is all it shows:
anyone who holds the identity key (on polis.pub, the operator) can sign a different messages
key, and the sender would seal to it (see [A host can substitute the messages
key](#key-substitution)). The identity key signs the messages key; it never decrypts messages.

### Two-tier keys: DEK and KEK

- A **DEK** (Data Encryption Key) is the actual message key for one epoch — an X25519 private
  scalar. Messages are sealed to/from the DEK with NaCl `box`.
- A **KEK** (Key Encryption Key) is a 32-byte symmetric key derived **from your password**
  (Argon2id) or **from your recovery phrase** (HKDF-SHA256). The KEK never leaves your browser.
- The DEK is stored only **wrapped** — sealed under the KEK with NaCl `secretbox`. The server
  holds the wrapped blob; it is useless without your password or phrase.

To read messages, your browser derives the KEK from your password, unwraps the DEK, and opens
each message. The server only ever sees wrapped blobs and ciphertext.

### The epoch keyring

Your key material is an ordered list of **epochs** in `keyring.json`:

- **Epoch 0 — bootstrap.** Created at `polis init`. Its DEK (`server_dek`) is stored in
  plaintext in the keyring so the server can read bootstrap-era messages with no password —
  this is what makes zero-setup messaging work, and the honest cost of it. See below.
- **Epoch 1+ — password epochs.** Created when you set a password. The DEK is stored wrapped
  twice: once under the password KEK (`wrapped_dek`) and once under the recovery-phrase KEK
  (`wrapped_dek_recovery`). Either secret unwraps the same DEK.

Each message carries a `key_epoch` tag, so the reader knows which epoch's DEK it needs.

---

<a id="bootstrap-window"></a>

## The bootstrap window {#bootstrap-window}

New accounts can send and receive messages immediately, with no setup — because epoch 0's DEK
is **held by the server in readable form** (the `server_dek` entry in your `keyring.json`,
plaintext on the operator's disk). Anyone who holds that disk — the operator — can read
bootstrap-epoch messages.

This is a deliberate trade for zero-friction onboarding, and it is disclosed, not hidden:

- The guarantee is **"private from the moment you both have a password,"** never "private always."
- **Setting a password closes the window.** From then on, new messages are sealed to a
  password epoch the server cannot read. The server re-seals the messages it could read to your new key and then
  clears the bootstrap `server_dek` at once. If the re-seal fails, it keeps the key, so no message is left unopenable.
- **You can have a zero-exposure window** by setting a password *proactively*, before any
  message arrives (in the owner app, enhance › People › Message password).
- **Senders are warned** before messaging a recipient who has not set a password, so the
  exposure is informed on both sides rather than silent.

---

<a id="passwords-and-recovery"></a>

## Passwords and recovery {#passwords-and-recovery}

<a id="change-password"></a>

### Setting a password — the upgrade {#change-password}

Setting a password mints a new password epoch in your browser, wraps a fresh DEK under the
password KEK and the recovery KEK, and uploads only the wrapped blobs, the KDF parameters, and
the new epoch's public key. The server re-signs and republishes the `public_key_messages`
block. It never receives the password, the KEK, the DEK, or the recovery phrase.

**Changing your password** is an O(1) re-wrap: your browser unwraps the current DEK with the
old password and re-wraps it under the new one over a fresh salt. No new epoch, no message
re-encryption, no change to who can read what — instant regardless of how many messages you
have. The site stops accepting the old password at once.

⚠️ **Changing a password does not lock out someone who already has a copy of your wrapped key** (from an old export, a
server snapshot or a theft). The key inside is the same, so that copy still opens with the old password, and it reads
new messages too. The same is true of a replaced recovery phrase. If you think someone has both, start a
fresh key: in *message*, while your messages are locked, choose *Use your recovery phrase*, then *Lost your phrase too?* and *Create
a fresh key*. New messages are then sealed to a key they don't have; they can still read the earlier ones.

**Password validation is the AEAD tag.** Deriving the KEK from a wrong password and trying to
unwrap fails the authentication tag. "Did the unwrap succeed?" *is* "was the password
correct?" — so there is no server-side password oracle and no server-side rate-limit to build.
The only attack surface is offline brute-force against an exfiltrated blob.

We deliberately offer **no password hint** of any kind. A hint stored anywhere we can read it
would weaken the offline-attacker guarantee; a hint we cannot read is just a second secret.

<a id="recovery-phrase"></a>

### The recovery phrase {#recovery-phrase}

When you set a password you are shown a **12-word BIP39 recovery phrase, once**. It derives an
independent KEK (HKDF-SHA256 over the phrase's entropy) under which the **same DEK** is wrapped
a second time. So:

- Either the password **or** the recovery phrase unlocks your messages.
- The phrase is the **only** recovery path. We hold neither secret, so we cannot reset either.
- **Lose both and the messages are permanently lost** — to you and to us alike. Store the
  phrase offline, outside polis. Anyone who has it can read all your messages.

You can **regenerate** the recovery phrase (your site stops accepting the old one; see the warning [above](#change-password)) from enhance › People › Message password (*New recovery phrase*);
this re-wraps the current DEK under a fresh phrase and leaves the password untouched.

---

<a id="message-lifecycle"></a>

## The lifecycle of one message {#message-lifecycle}

1. **You write it.** In your browser, the plaintext is sealed with NaCl `box` to the
   recipient's verified messages key, from your current epoch's DEK.
2. **It is delivered point-to-point.** Your site POSTs the sealed envelope straight to the
   recipient's site, authenticated instance-to-instance. No central entity relays it.
3. **It is stored as ciphertext** on the recipient's side — the wire `box`, exactly as
   received. If the recipient has set a password, their server has no key to open it.
4. **It sits locked** until the recipient opens it: their browser derives their KEK from their
   password, unwraps their epoch DEK, and opens the box. (A bootstrap-epoch message opens
   server-side, because the server holds that DEK.)
5. **The sender keeps a copy**, sealed to the sender's own epoch key, so you can re-read your
   own side later. Once you have set a password your own operator has no key that opens it; as with every message
  between you, the other person's key opens it too.

### Operations and who can read

| Operation | Where it happens | Server sees |
|-----------|------------------|-------------|
| Set / change password | Browser | Wrapped blobs + KDF params only |
| Derive key from password / phrase | Browser | Nothing |
| Seal a password-epoch message | Browser | Ciphertext only |
| Seal a bootstrap-epoch message | Server | Plaintext (bootstrap is server-readable) |
| Store a received message | Server | Ciphertext only (password epoch) |
| Open / read a password-epoch message | Browser | Nothing |
| Verify a recipient's messages key | Server | Public key only (signed, verified) |

---

<a id="delivery"></a>

## Point-to-point delivery {#delivery}

A DM travels **directly** from the sender's polis instance to the recipient's instance —
`POST /v1/content/dm/actions/deliver`, authenticated with a signed instance-to-instance
header. Because the recipient's address is chosen by someone else, every connection the
sender's instance makes for a message (the delivery, the recipient's messages key, checking who
sent one) is refused unless the address the name resolves to is public: never loopback, private,
link-local (cloud metadata included), carrier-grade NAT, unspecified or multicast, checked at the
moment of connecting, redirects included. An instance in local mode may still message another on
the same machine. The discovery service is **not** in the message path. This is why the metadata
exposure is to the two endpoint operators only: no discovery service sees that a DM
was sent, let alone its contents. When both sites are on polis.pub, the two operators are the same one. Acceptance is gated by the recipient's Layer-1 policy
(`pub.polis.dm`), which by default accepts DMs only from domains the recipient follows; the
sending UI separately offers messaging only between mutual follows.

---

<a id="wire-at-rest-handoff"></a>

## The wire→at-rest handoff {#wire-at-rest-handoff}

The most security-sensitive moment is the **handoff** from server-to-server transport to the
recipient's at-rest store. A delivered message must land sealed, never written in plaintext.
The two encryption layers are distinct:

- **Transport (outer):** TLS between the sender's and recipient's instances. It terminates at
  the recipient operator's edge — and the **payload underneath stays `box`-sealed** to the
  recipient's epoch messages key. TLS protects the hop; it is not what protects the content.
- **At-rest (inner):** the `box` ciphertext itself. The recipient's server takes the received
  ciphertext and stores it **as-is** — same bytes, tagged with the `recipient_epoch` the sender
  sealed to (the stored `key_epoch`), under 0700 permissions. It does **not** decrypt, does
  **not** re-encrypt, and never writes an intermediate plaintext to disk or logs message
  bodies. For a **password epoch** the server *cannot* open it (no DEK); for the **bootstrap
  epoch** it *can* (it holds `server_dek`) — that is the window, stated exactly.

Two server-side re-seal paths touch ciphertext + public keys only, never a password-epoch DEK:

- **Close-the-window re-seal (set-password).** When you set a password, the server — which
  still holds the bootstrap DEK at that moment — opens each prior bootstrap-epoch message and
  re-seals it forward to your new epoch's public key under a fresh ephemeral key, then **clears
  `server_dek`**. After this, the live server holds no key that
  opens them. Server snapshots taken before that can still contain `server_dek`, for up to 7 days on polis.pub. (Implemented in `Mailbox.ReencryptBootstrapForward` +
  `ClearBootstrapServerDEK`.)
- **Stale-epoch rejection (delivery).** A delivery must seal to your **current** epoch. A
  message sealed to a superseded epoch (e.g. a sender with a stale cached key after you set a
  password) is **rejected for refetch + retry**, not stored as ciphertext nobody can open — so
  clearing `server_dek` never strands an in-flight message.

<a id="metadata"></a>

## What we see: content vs. metadata {#metadata}

"We cannot read your messages" is a claim about **content**, and only content. The endpoint
operators still observe:

- **Who** you message (peer domains — visible in any federated system).
- **When**, **how often**, and roughly **how large** the messages are.

We do not, and cannot, claim to hide that. Scoping the claim to content is the honest framing.

---

<a id="browser-crypto"></a>

## Browser cryptography (transparency disclosure) {#browser-crypto}

For password epochs, **all key derivation and message decryption happen client-side in your
browser. The server never receives the password, the KEK, or a password-epoch DEK.** This is a
strength, and we disclose its mechanics rather than asking you to take it on faith:

- The browser ships a small, pinned crypto stack in the password path: **Argon2id**
  (`hash-wasm`, WASM), **NaCl box + secretbox** (`tweetnacl-js`), **HKDF-SHA256** (the
  browser's native WebCrypto), and **BIP39** (`@scure/bip39` + `@noble/hashes`). Exact pinned
  versions and provenance are recorded in `webapp/internal/webui/www/vendor/README.md`, and a
  conformance gate (`vendor/conformance.mjs`) proves these produce byte-identical output to the
  Go reference implementation — so a blob wrapped in one unwraps in the other.
- The Argon2id parameters match the Go side exactly (t=3, m=64 MiB, p=4), recorded per epoch in
  `keyring.json`.
- **One CSP relaxation:** the admin app's `script-src` includes `'wasm-unsafe-eval'`, required
  for WebAssembly *compilation* only. It does **not** permit JavaScript `eval()`/`new
  Function()` and does not widen the script-injection surface, which stays gated by
  `'self'` + per-response nonce.

This disclosure is technical and lives here and in `security-model.md`; it changes no
user-facing guarantee (unlike the bootstrap-window `server_dek` disclosure, which does and is
therefore also stated in plain language above and in the Terms of Service).

---

<a id="local-decryption"></a>

## Reading your messages offline {#local-decryption}

### No plaintext export — ever

polis never offers a "download my cleartext messages" feature, not even one gated behind your
password. Every downloadable artifact is **ciphertext**. Decryption happens only on your own
machine, under your control. This is a deliberate posture, not a missing feature.

### How to read an export

Your site export (`.polis` zip) carries everything needed to read your messages with no running
hosted account: the keyring (both wraps + KDF params), the per-message `key_epoch` tags, and
the message ciphertext. Neither your password nor your recovery phrase is exported — you supply
one, exactly as hosted.

1. **In the web UI (recommended, non-technical).** Unzip the export, run `polis serve` inside
   it, open the localhost URL, and enter your password in *message* — the same in-browser
   unlock you use hosted, fully offline. Messages are read-only in this mode (see the `polis
   serve` section of `docs/cli/user/command-reference.md`).
2. **On the command line.** `polis dm decrypt` prints the plaintext (`--phrase` to use the
   recovery phrase instead). The secret is read without echo, used only for the local unwrap,
   and never stored or transmitted.
3. **Write your own.** `cli-go/pkg/dm/FORMAT.md` documents the format completely — the
   write-your-own durability backstop, so your messages outlive polis itself.

Messages from the bootstrap epoch need no secret at all: their DEK (`server_dek`) travels in the
keyring and opens them directly.

A future option is an [`age`](https://age-encryption.org)-compatible archive — decryptable with
the standard, multiply-implemented `age` tool — for the strongest tool-independent durability.
It is tracked but not yet shipped.

---

<a id="comparing-keys"></a>

## Comparing messages keys {#comparing-keys}

Every messages key has a **fingerprint**: 30 digits in six groups of five, such as
`83010 54522 95357 99850 79452 46957`. It is short enough to read aloud, and two different keys
will not share one. Comparing fingerprints is how two people check that nobody has put a key of
their own between them.

**Where to see them.**

- In the owner app, open a conversation and choose **compare keys**: it shows the other site's
  fingerprint beside your own.
- From the command line, `polis dm key <their site>` shows the same two, and whether their key is
  the one you have been writing to.

**How to compare.** Use a route the polis sites are not part of: in person, a phone call, or a
messaging app you already trust. Each of you reads out the digits your site shows as *your own*
key, and the other checks them against what their site shows for *you*. Every digit should
match, in both directions. If they do, the keys your sites seal to are the keys you hold.

**What your site does with the key.** The first time you send someone a message, your site keeps
the key it sealed that message to (privately, in your site's `.polis` folder; it is never
served). Later messages go only to that key. If their site publishes a different one, your site
does not send: it says the key has changed, shows the new fingerprint beside the old one, and
waits for you. Then:

- **A new key is usually ordinary.** A site gets a new messages key when its owner first sets a
  messages password (moving off the starter key the server held) or creates a fresh key after
  losing both password and recovery phrase. Changing a password does **not** change the key.
- **Compare before you accept.** Ask them, by another route, to read you their key's digits. If
  they match the new fingerprint, accept it (**They match: use the new key** in the app, or
  `polis dm accept-key <their site> "<fingerprint>"`), and your message is sent. Your site accepts
  exactly the key with the fingerprint you compared; if theirs changes again in between, it asks
  again.
- **If they don't match**, or they say they changed nothing, don't send. Someone else's key is
  being published for them.

**With tools the host does not control.** On a hosted site the fingerprints are computed and
shown by the host's own code, so a host that wanted to hide a swap could show false ones. The
fingerprint is computed only from the published key, by a fixed rule (`PROTOCOL.md`,
*Messages-key fingerprint*), so anyone can compute it independently: `polis dm key` on your own
machine does, and so does this, given a site's address:

```sh
curl -s https://ana.example/.well-known/polis | python3 -c '
import sys, json, base64, hashlib
k = base64.b64decode(json.load(sys.stdin)["public_key_messages"]["current"]["key"])
d = hashlib.sha256(b"pub.polis.messages-key-fingerprint.v1\n" + k).digest()
print(" ".join("%05d" % (int.from_bytes(d[i*5:i*5+5], "big") % 100000) for i in range(6)))'
```

---

<a id="detection-limits"></a>

## What we can and cannot verify {#detection-limits}

Honesty about detection matters as much as honesty about the crypto:

- **Your own instance** can verify that *it* never stored a readable password-epoch key, and
  background actors check that the keyring and published messages-key signatures are intact.
- **At send time**, a sender's instance verifies the recipient's signed `public_key_messages`
  before sealing, checks it against the key it pinned for that recipient (refusing a different
  one until the owner accepts it, [Comparing messages keys](#comparing-keys)), and can query the recipient's signed `protection_status` (mutuals-gated) to
  warn you that a recipient has not secured their messages.
- **What cannot be remotely attested:** that a *different* operator's instance, running
  modified code, handles your correspondent's at-rest data honestly. A self-hoster running a
  modified polis is outside any guarantee we can enforce — federation means you trust each
  endpoint's operator for that endpoint's metadata and bootstrap-era content. The offline read
  path is the escape hatch for your *own* data; for a correspondent's instance, the protection
  is the protocol (you seal to their verified key) plus your judgment about whom you message.

---

<a id="glossary"></a>

## Glossary {#glossary}

- **DEK (Data Encryption Key)** — the per-epoch message key (an X25519 private scalar).
  Messages are sealed to/from it. Stored only wrapped.
- **KEK (Key Encryption Key)** — a 32-byte symmetric key derived from your password (Argon2id)
  or recovery phrase (HKDF). Wraps the DEK. Never leaves your browser.
- **Epoch** — one generation of message key material. Epoch 0 is the server-readable bootstrap
  epoch; epochs 1+ are password epochs.
- **Bootstrap window** — the period before you set a password, during which your messages are
  sealed to a server-held key and are operator-readable.
- **Wrapped blob** — a DEK sealed under a KEK (NaCl secretbox). Safe to store; useless without
  the password or phrase.
- **Recovery phrase** — a 12-word BIP39 phrase that derives an independent KEK wrapping the same
  DEK. The only recovery path; we cannot reset it.
- **Re-wrap** — changing the password (or regenerating the recovery phrase) by re-sealing the
  *same* DEK under a new KEK. O(1); no message re-encryption.
- **Rotate / rekey** — minting a *new* epoch with a fresh DEK and public key (a forward-secrecy
  boundary). Old messages stay sealed under the old epoch.
- **`server_dek`** — the bootstrap epoch's DEK, stored in plaintext in `keyring.json` so the
  server can read bootstrap-era messages. Cleared once you set a password and the server has re-sealed those messages
  to your new key.
- **`public_key_messages`** — your site's per-epoch X25519 messages public key, published in
  `.well-known/polis` and signed by your identity key.
- **Fingerprint** — a messages key shown as 30 digits in six groups of five, for two people to
  compare by another route. See [Comparing messages keys](#comparing-keys).
- **Pin** — the recipient's messages key a sender's site keeps from the first message it sent
  them; a send to a different key waits for the sender to accept it.

See also the repository glossary at `docs/general/reference/glossary.md`.

---

## See also

- `docs/general/security/security-model.md` — the system-wide security model (DM overview links here).
- `cli-go/pkg/dm/FORMAT.md` — the at-rest crypto/keyring format (independently implementable).
- `cli-go/pkg/dm/PROTOCOL.md` — the wire/delivery protocol.
- `docs/cli/user/command-reference.md` — `polis dm decrypt`, `polis serve` (offline read).
- `docs/general/reference/policy-grammar.md` — the `pub.polis.dm` acceptance policy (Layer 1).
