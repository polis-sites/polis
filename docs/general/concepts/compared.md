# polis beside Nostr, AT Protocol, ActivityPub, IndieWeb, Solid and s@

*For* [Developers](../../README.md#building-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *Kind* [Concept](../../README.md#kinds-of-page) — *See also* [concept](without-a-discovery-service.md) · [spec](../../signet/spec/signing-base.md) · [guide](../../signet/guides/verify-content.md)

Each of these systems lets people publish without one company owning the account. They make different
trades. This page says what each does better than polis, what polis does differently, and when to choose
the other one. What it says about another system comes from that system's own specification or
documentation, or a cited measurement, linked at each statement; network sizes are dated, because they change. If a statement
here is wrong, it is a bug: please report it.

## polis in one paragraph

A polis site is a set of files on a domain. Each post, comment, follow list and licence is signed with
the site's Ed25519 key, and the site publishes its public key, and a signed history of every key it has
held, at `/.well-known/polis` ([key history](../../signet/spec/key-history.md)). Anyone can fetch a file and
check its signature against that key with no server of ours involved (`polis validate <url>`,
[signing base](../../signet/spec/signing-base.md)). The public pages are static, so any static host can serve
them. A **Discovery Service** is an index that sites register with, so they find each other's comments and
follows. One exists, `ds.polis.pub`; its source is public, and not yet packaged for others to run ([details](without-a-discovery-service.md)).
polis.pub is a free host for polis sites. It holds each hosted site's key ([custody](../security/who-holds-your-key.md)).

## The shape of the network

Bob follows Alice and comments on one of her posts:

```
         readers                                  readers
            │                                        │
            ▼                                        ▼
 ┌──────────────────────────┐  follows,  ┌──────────────────────────┐
 │ alice.example            │   reads    │ bob.github.io            │
 │                          │◄───────────│                          │
 │ shows comment or not     │            │ follows Alice, comments  │
 └──────────────────────────┘            └──────────────────────────┘
               ▲                                       │
               │ tells Alice                           │ announces
               │                                       ▼
               │          ┌──────────────────────────────────┐
               └──────────│ Discovery Service                │
                          │                                  │
                          │ an index of posts and comments   │
                          └──────────────────────────────────┘
```

Each site is signed files on its own domain, read directly by its readers and by the sites that follow
it. Bob's comment is a file on Bob's site; the Discovery Service tells Alice it exists, and once she
blesses it, it appears beside her post. Nothing sits between the sites the way a relay, a Personal Data
Server or an inbox does: in Nostr, posts live on relays; in AT Protocol, a PDS holds each account's
repository and relays and App Views gather it; in ActivityPub, servers deliver to each other's inboxes.

## Where polis differs, whatever you compare it with

- **The network is small**, far smaller than Nostr's, Bluesky's or the fediverse's.
- **Lose your key with no copy, and it is gone.** Nobody can recover it. On polis.pub the service holds a
  copy, which is the opposite trade ([who holds your key](../security/who-holds-your-key.md)).
- **Your identity rests on a domain you rent.** Lose the domain and you lose the name. You can link an old
  and a new domain only while you still control both ([recipe 6](../../signet/recipes/06-prove-same-party.md)).
- **Rotation, not revocation.** A rotated-out key can still sign something that claims to predate the
  rotation ([key history](../../signet/spec/key-history.md)).
- **Everything published is public.** There are no friends-only posts. Direct messages are encrypted, with
  limits stated in [DM encryption](../security/dm-encryption.md).
- **One Discovery Service.** Its source is public, but nobody else runs one yet. A comment reaches its post's author only through it today, and
  so do the comments, follows and blessings in the following feed. Posts from the sites you follow, and your
  own comments on your own site, need none
  ([what needs one](without-a-discovery-service.md#needs-one-for-now-until-comments-can-travel-without-one)).
- **Little interoperability.** polis speaks no ActivityPub, Nostr, AT Protocol or Webmention. It is
  compatible with Webmention and Micropub, and would add them if people ask
  ([roadmap](../roadmap.md#known-limitations-addressed-as-needed)). What it has is what any website can read: every v5 site publishes an Atom feed at `/feed.xml`, and its pages carry
  microformats2 (`h-entry` on posts and comments, `h-card` for the author). See the
  [roadmap](../roadmap.md#undecided) for what is undecided.
- **One maintainer.** Almost every commit is by one person.

## Nostr

**What it is.** Nostr has one object, the event: a JSON object with `id`, `pubkey`, `created_at`, `kind`,
`tags`, `content` and `sig`, signed with Schnorr signatures on secp256k1
([NIP-01](https://github.com/nostr-protocol/nips/blob/master/01.md)). Clients publish events to relays,
servers that clients reach over a websocket and that return events matching a filter
([NIP-01](https://github.com/nostr-protocol/nips/blob/master/01.md)). NIP-05 maps a name at a domain to a
public key through `/.well-known/nostr.json`, and says "Clients must always follow public keys, not NIP-05
addresses" ([NIP-05](https://github.com/nostr-protocol/nips/blob/master/05.md)).

**What it does better.**
- **Your identity survives losing a domain.** The key is the identity; a domain is an optional pointer
  ([NIP-05](https://github.com/nostr-protocol/nips/blob/master/05.md)). In polis the domain is the name.
- **Many relays, many clients.** A user publishes the list of relays they write to
  ([NIP-65](https://github.com/nostr-protocol/nips/blob/master/65.md)), so no single operator holds their
  posts. polis posts stay on each author's own site, but there is one Discovery Service, and a comment
  reaches its post's author only through it today.
- **A far larger network.** Nostr publishes no official count. A measurement study accepted at ACM
  CoNEXT 2025 found 911 relays online at some point between July and December 2023, and 1,558,891 unique
  public keys ([Nostr measurement study](https://arxiv.org/abs/2402.05709), §3.1–3.2).
- **No domain needed to start.** A key is enough.

**What polis does differently, and why.**
- **The signed thing is a file on your site**, not an event held by relays. A post is a page on a website
  as well as a signed object, and it stays readable if every index goes away. Anyone with a browser can read
  it, and search engines and archives keep it like any other page, with no relay paying to store it.
- **The domain is the name, on purpose.** People already recognise domains. NIP-05 makes the domain a
  readable pointer to the key; polis makes it the identity and publishes the key under it. A reader checks who wrote a post against an
  address they already know, and the name stays the same when the key changes.
- **Keys rotate with a published history.** The merged NIP list has no key rotation or migration NIP, and
  NIP-26, delegated signing, is marked "unrecommended"
  ([NIP index](https://github.com/nostr-protocol/nips)). A polis site publishes each key handover, signed by
  the key before it, so older posts keep verifying after a rotation
  ([key history](../../signet/spec/key-history.md)). A leaked key is something a site recovers from: it
  rotates and keeps its name, its followers and its history. In Nostr the key is the identity, so a leaked
  key means a new identity.

**Why not build on it?** Building on Nostr would make the key the identity and relays the storage. polis's
starting point is the opposite: the domain is the identity, and the site's own files are the storage.
Nostr's deletion request says relays "SHOULD" stop publishing and does not guarantee deletion
([NIP-09](https://github.com/nostr-protocol/nips/blob/master/09.md)); a polis site removes the original from
its own host. Copies others kept remain in both, as with any web page. Neither choice is free: polis inherits domain rent and loss, which Nostr avoids.

**Interop.** None. polis has no Nostr code, and no bridge is planned.

**Choose Nostr if** you want an identity no registrar can take away, or you want to reach people who are
already there.

## AT Protocol (Bluesky)

**What it is.** Each account has a repository of its public records: a Merkle Search Tree of records in
CBOR, with signed commits and "rotatable signing keys"
([repository spec](https://atproto.com/specs/repository)). Repositories live on a Personal Data Server
(PDS); relays "collect data updates from many servers in to a single firehose"; App Views aggregate the
whole network ([overview](https://atproto.com/guides/overview)). An account is a DID, `did:plc` or
`did:web` ([DID spec](https://atproto.com/specs/did)). A handle is a domain name, confirmed both ways
between the domain and the DID document ([handle spec](https://atproto.com/specs/handle)).

**What it does better.**
- **Your account can move hosts, and change domain, and keep its identity.** With `did:plc`, rotation keys
  control the identity, and a migration moves the repository, media and preferences to a new PDS
  ([account migration](https://atproto.com/guides/account-migration)). In polis a new domain is a new
  identity, linked to the old one only by signed statements from both.
- **Recovery from a bad key change.** The PLC directory gives "a 72hr window during which a higher
  authority rotation key can 'rewrite' history" ([did:plc spec](https://web.plc.directory/spec/v0.1/did-plc)).
  polis has no equivalent.
- **Network-wide indexing at scale**, through relays and App Views, on a far larger network: Bluesky "grew
  nearly 60% in 2025, from 25.94M to 41.41M users", counting accounts on Bluesky's servers and on
  independently run ones ([Bluesky 2025 transparency report](https://bsky.social/about/blog/01-29-2026-transparency-report-2025),
  29 January 2026).
- **A domain handle with an identity underneath**: the same "your domain is your name" idea, without the
  name being the only identity.

**What polis does differently, and why.**
- **No server to run.** A self-hosted PDS needs a public IPv4 address, ports 80 and 443 open, and a
  recommended 1 GB RAM and 20 GB disk ([PDS repository](https://github.com/bluesky-social/pds)). A polis
  site's public side is static files that any static host serves, free on several, with no server to patch
  or keep running, so a site nobody tends keeps serving.
- **No central directory.** `did:plc` operations go through "a central directory server", currently under
  "the sole control of Bluesky Social PBC", and the spec says "Some trust is required in the PLC server"
  ([did:plc spec](https://web.plc.directory/spec/v0.1/did-plc)). polis uses `did:web` only
  ([polis did:web profile](../../signet/spec/did-web.md)), which needs no directory but ties identity to the
  domain. AT Protocol's own spec says `did:web` "does not provide a mechanism for migration or recovering
  from loss of control of the domain name" ([DID spec](https://atproto.com/specs/did)). That limit applies
  to polis too. The trade is that no directory operator can freeze or reassign a polis identity; only the
  domain's registrar stands between a site and its name.
- **Each signature covers one file.** A polis post is a markdown file with its own signature, readable as
  a web page. An AT Protocol commit signs the repository tree, so checking one record takes the commit and the tree's
  path to it. A polis post can be quoted, cached or archived alone and checked with nothing but the site's
  key.

**Why not build on it?** A site would need a PDS, an always-on server, and to be seen in Bluesky's app it
would need a relay and an App View. polis's aim is that a website on any static host is a full
participant.

**Interop.** None built. Bridging is undecided ([roadmap](../roadmap.md#undecided)); see the bridge noted
under ActivityPub.

**Choose AT Protocol if** you want account portability between hosts and domains, or the reach of
Bluesky.

## ActivityPub (Mastodon and the fediverse)

**What it is.** A W3C Recommendation (23 January 2018). Actors have an inbox and an outbox, and servers
deliver activities by "posting activities to actors' inbox endpoints", as an HTTP POST
([ActivityPub](https://www.w3.org/TR/activitypub/), §7). On authentication the spec says "there are no strongly
agreed upon mechanisms" ([ActivityPub](https://www.w3.org/TR/activitypub/), B.1). Mastodon requires HTTP Signatures on incoming
activities, made with the actor's private key
([Mastodon security](https://docs.joinmastodon.org/spec/security/)), and finds accounts with WebFinger
([Mastodon WebFinger](https://docs.joinmastodon.org/spec/webfinger/)).

**What it does better.**
- **It is a W3C standard** ([ActivityPub](https://www.w3.org/TR/activitypub/)), on a network far larger
  than polis's: Mastodon alone counted 10,308,764 accounts, 698,832 of them active, on 7,028 servers in the week to
  21 December 2026 ([Mastodon's statistics](https://api.joinmastodon.org/statistics)), and Mastodon is
  one ActivityPub server among several.
- **Delivery is direct.** One server posts to another's inbox, with no index in the middle. A polis comment
  reaches its post's author only through a Discovery Service today.
- **Moving accounts moves followers.** Mastodon moves your followers to a new account
  ([moving](https://docs.joinmastodon.org/user/moving/)). In polis your followers can find you after a move, through
  the Discovery Service's record of it ([moving off polis.pub](../guides/move-off-polis-pub.md)), but their follow lists
  change only when they follow the new address.

**What polis does differently, and why.**
- **The signature is on the content, not the request.** Mastodon's HTTP Signatures authenticate a delivery
  between servers ([Mastodon security](https://docs.joinmastodon.org/spec/security/)); Linked Data
  Signatures, which sign objects, are "not used widely within Mastodon". A polis post carries its own
  signature, so a copy fetched from anywhere, later, can be checked. A quote or an archived copy proves what
  its author wrote long after the delivery is forgotten.
- **No instance to belong to.** In Mastodon, "Your posts will not be moved" when you change servers
  ([moving](https://docs.joinmastodon.org/user/moving/)). A polis site's posts are its own files and move
  with them, so a host closing down does not take a writer's history with it.
- **A site needs no inbox.** ActivityPub delivery is a POST to an inbox, which a static host cannot
  accept. A polis comment is a file on its writer's site, and today the Discovery Service tells the post's
  author it exists, so the site itself can stay on static hosting.

**Why not build on it?** A polis site would need an inbox, a running server, and its signatures would be
on deliveries, not on the content readers keep.

**Interop.** polis has no ActivityPub code, and whether to bridge is undecided
([roadmap](../roadmap.md#undecided)). Third-party bridges exist: [Bridgy Fed](https://fed.brid.gy/docs)
connects a website to the fediverse and Bluesky if it has "either microformats and webmention support, or
an Atom or RSS feed discoverable from your home page", and the website's owner opts in. Every v5 polis
site publishes the microformats and Atom feed that bridges like this read; we haven't tested one. Replies come back to a site only if it supports Webmention
([Bridgy Fed](https://fed.brid.gy/docs)), which polis does not.

**Choose ActivityPub if** you want to be in the fediverse's conversations now, with a server or an
instance doing the work.

## IndieWeb and Webmention

**What it is.** The IndieWeb is a community and a set of practices, among them POSSE, "Publish (on your)
Own Site, Syndicate Elsewhere" ([POSSE](https://indieweb.org/POSSE)). Webmention, a W3C Recommendation
(12 January 2017), "is a simple way to notify any URL when you mention it on your site"; the receiver
fetches the source and checks it links to the target ([Webmention](https://www.w3.org/TR/webmention/)).

**What it does better.**
- **Standards that work with any website**, in many implementations, with no key to manage.
- **Direct replies between sites.** A Webmention goes straight from one site to another. polis comments
  reach their post's author through a Discovery Service today. (A static site usually receives Webmentions
  through a hosted service such as [webmention.io](https://webmention.io).)
- **A full kit of building blocks.** Webmention, Micropub and IndieAuth let sites reply to each other,
  post from any client and sign in with a domain. polis uses none of the three.

**What polis does differently, and why.**
- **Signatures.** Webmention involves "no authentication or other credentials"
  ([Webmention](https://www.w3.org/TR/webmention/)); what it checks is that the source page links to the
  target, at the time it is fetched, and the receiver keeps its own copy. Nobody else can check that copy,
  and once the source is edited or its domain changes hands, neither can the receiver. A polis comment is
  signed by the commenter's site, so any copy of it, anywhere, can be checked against the key that site
  published, later. A reply cannot be forged, or quietly changed after it was accepted.
- **One tool, not a kit.** polis gives one program for writing, signing, rendering and following. The
  IndieWeb gives practices and building blocks you assemble. Someone who is not a web developer can have a
  site that takes part on its first day.
- **Some of the building blocks, not all.** A v5 polis page carries microformats2: each post and comment
  is an `h-entry`, and the author an `h-card`. A site links any display website it has authorised with
  `rel=me`. Every v5 site also publishes an Atom feed. It sends and receives no Webmention and has no
  Micropub or IndieAuth.

**Why not build on it?** In part it does: a polis page uses the IndieWeb's vocabulary for posts, replies
and authors. What polis needed, the IndieWeb's standards do not have. Webmention, Micropub and IndieAuth
sign no content, so polis would have had to define signing and key history anyway, and that is most of
what polis is. A static site also cannot receive a Webmention itself; it needs an endpoint, usually a
hosted service.

**Interop.** polis is built to be compatible with Webmention and Micropub: every v5 post and comment page
carries the microformats2 that Webmention receivers read, a comment page is a reply (`u-in-reply-to`),
and Micropub posts in the same vocabulary. We would add them if
people ask for them ([roadmap](../roadmap.md#known-limitations-addressed-as-needed)). IndieAuth is not
planned.

**Choose the IndieWeb if** you already run a website and want it to talk to other websites with
established standards.

## Solid

**What it is.** The Solid Protocol "connects a set of specifications that, together, provide applications
with secure and permissioned access" to data stored elsewhere ([Solid Protocol](https://solidproject.org/TR/protocol)).
"Users have personal online data stores called Pods", and "you have control over which people,
applications, and AI agents can read and edit them" ([About Solid](https://solidproject.org/about)). A
person is identified by a WebID, "an HTTP URI denoting an agent"; servers authenticate with Solid-OIDC and
control access with Web Access Control or Access Control Policy
([Solid Protocol](https://solidproject.org/TR/protocol)). The protocol is a Draft Community Group Report,
version 0.11.0, and says "It is not a W3C Standard nor is it on the W3C Standards Track"
([Solid Protocol](https://solidproject.org/TR/protocol)).

**What it does better.**
- **Private data, with access you grant.** You decide which people and apps may read or edit each
  resource ([About Solid](https://solidproject.org/about)). polis publishes only public work.
- **Apps are separate from the data.** "You choose which applications to use with your data rather than
  being locked into specific platforms" ([About Solid](https://solidproject.org/about)). polis's apps are
  its own.
- **General-purpose storage.** A Pod holds any kind of data, not only posts, comments and the few other
  types polis signs.

**What polis does differently, and why.**
- **Signed content, not access control.** Solid's protocol secures access to a server, over HTTPS; it does
  not sign the data ([Solid Protocol](https://solidproject.org/TR/protocol)). A polis post carries its own
  signature, so a copy held anywhere can be checked. Trust does not depend on a server staying honest, or
  staying up.
- **No server that accepts writes.** A Solid server "MUST support the HTTP PUT, POST and PATCH methods"
  ([Solid Protocol](https://solidproject.org/TR/protocol)). A polis site's public side is static files, so
  there is nothing that accepts a write for an attacker to aim at.
- **A website by default.** A polis site is pages anyone can read in a browser; a Pod is storage that apps
  read. The readers a polis site has today, browsers and search engines, need nothing new.

**Why not build on it?** polis would need a Pod server that accepts writes and authenticates readers, and
its trust would rest on that server's access control rather than on signatures a reader checks for
themselves. polis's work is public, so it needs proof of who wrote it more than control over who reads it.

**Interop.** None.

**Choose Solid if** you want private data that you share selectively with people and apps of your choice.

## s@ (satproto)

**What it is.** s@ is "a decentralized social networking protocol based on static sites". A user's identity is their
domain, "authenticated by HTTPS/TLS"; posts are encrypted, readable only by the owner and the people they
follow, and following is mutual; a browser client builds the feed, and the protocol "does not rely on any
servers or relays" ([satproto.org](https://satproto.org/)).

**What it does better.**
- **Private posts for a circle of friends.** polis posts are all public.
- **No index at all.** Nothing sits between sites. polis has a Discovery Service.
- **Smaller and simpler**, and says so: "Does this scale?" "No! Neither does friendship."
  ([satproto.org](https://satproto.org/)).

**What polis does differently, and why.**
- **Public by design**, so anyone can read and check a post, and strangers can comment. A conversation can
  reach past the people a writer already knows.
- **Signed content, not only HTTPS.** In s@ the domain's HTTPS authenticates what you fetch from it. A polis
  signature also verifies on a copy held somewhere else, so a post stays provable after it is copied, or
  after the domain changes hands.
- **Replies from strangers can be seen.** In s@ you see only replies from people you follow
  ([satproto.org](https://satproto.org/)). In polis a comment appears beside a post, on the post author's
  own site, once that author blesses it. Every comment, blessed or not, stays on its writer's site, where
  anyone can read it ([what blessing does](content-types.md#what-blessing-does-and-why-the-answer-depends-on-who-you-ask)).
- **The key is a file you can back up.** s@ keeps the private key in the browser's storage and says it
  should be exported ([satproto.org](https://satproto.org/)). Clearing a browser does not cost a polis writer
  their identity.

**Choose s@ if** you want private posts among friends, on static hosting, with nothing in between.

## What polis has for working with these, and what is undecided

- **Today:** an Atom feed at `/feed.xml` on every v5 site, which any feed reader, and feed-based bridges,
  can read; microformats2 (`h-entry`, `h-card`) on v5 pages; `rel=me` to a display website the site has
  authorised. A polis site is a normal website, so links and reading work everywhere.
- **Undecided:** a direct comment path, which may use Webmention, and bridging to ActivityPub or AT
  Protocol. Neither is planned ([roadmap](../roadmap.md#undecided)).
