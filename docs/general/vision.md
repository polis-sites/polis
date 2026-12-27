# The Vision of polis

> **polis** *(noun)* · from the Ancient Greek **πόλις**, *city* — understood not as its walls or buildings but as its citizens and the public life they made in common. The root of *politics*, *metropolis*, and *cosmopolitan*.

> **What works today.** A site of your own, signed with your key, on polis.pub or on any host you choose
> ([get started](guides/get-started.md)); following, comments and blessings between sites, through the Discovery
> Service; an owner app, a CLI, an API with MCP for agents, and a JS SDK; moving a site to a new address with its
> history ([move off polis.pub](guides/move-off-polis-pub.md)). Not yet: a desktop app or installer for non-technical
> writers, followers that move with you, and more than one Discovery Service. What runs where:
> [architecture](concepts/architecture.md).

## Why "polis"

Picture the internet as a polis — a place that belongs to the people in it.  A living, breathing public square that's open to everyone but owned by no one. The web could be this again, built on a very simple foundation — a domain, and a private key. A key to prove that what you make is yours; a domain to give it a place to stand. Hold both, and the public square is open to us again.

## The roadmap

Today polis takes the shape of a social network, but in truth that's the most convenient beachhead. The vision extends out well beyond today's fleet of same-same social networking sites. This is how we get there:

1. **Create an internet-wide identity** — one that belongs to the person, not the platform. *(The mechanism: pair a private key with a domain.)*
2. **Put it within everyone's reach** — make that identity as easy to get, and to keep, as an email address.
3. **Make it worth holding** — give people something to do with it *today*, not someday.
4. **Let the network take hold** — reach the density where it has gravity of its own.
5. **Let the identity consolidate** — one identity you carry across the whole web, instead of an account per app.
6. **Invert the model** — applications stop holding you and start asking to read you.

We are between steps three and four. Here is what each step means, why it matters — for you and for the web — and why none of it is a pipe dream.

## Step one — create an internet-wide identity

The internet never got a real identity layer of its own. It has *addresses* — domains, email — but your *identity*, the thing that says "this is me, and I made this," was left to each platform to issue, hold, and revoke. So everyone ended up with a drawer full of identities, none of them theirs. The first step is to give the internet the identity layer it skipped: one that belongs to the person.

The mechanism pairs two ordinary things. A **domain** is a web address you hold — `you.com`, `alice.blog` — rented from a registrar or handed to you by a host. A **keypair** is two matched halves: a secret one you keep, and a public one you publish. You *sign* a piece of writing with the secret half — a small cryptographic stamp — and anyone holding the public half can confirm two things at once: that it came from you, and that not a character has changed since. No company sits in the middle; the math is the proof.

Put those together — a key that signs, a domain that addresses, a published public half anyone can check against — and you have an identity that is yours in a way a platform account never is. No one issued it, because you made it, and no one can take the key from you. The address is the one part you rent: keep the domain and the identity is yours to keep.

The conceptual shift is starkest in miniature. Take alice. On Instagram she is `instagram.com/alice`. Her identity is quite literally scoped to their domain. It is meaningless beyond the confines of Instagram. So she keeps another identity on LinkedIn and another on Reddit and another on Hacker News...

On polis she is `alice.polis.pub` (default managed hosting), or `alice.otherpolisprovider.com` (an independent managed host), or `alice.com` (self-hosted). She is a place, not a record. She is the destination, not the sidepath.

Concretely, on day one, with no network at all, this gives you a website you own outright — your writing, your identity, your archive, as plain files you can serve from any host, at a domain you control. That is true for a single person. Everything after this step is what happens when many people hold the same thing.

**What "you own it" means on polis, exactly:**

1. **It's signed with your key**, so it is provably yours wherever a copy ends up.
2. **You can take it with you**: download your whole site, and it runs anywhere.
3. **Anything you build can read it**: your posts are published as plain files, with no API key and no permission needed.
4. **You can show it anywhere, and prove the real copy is yours**: your own website can display it, authorised by you and witnessed independently. That proves which copy is yours; it does not stop anyone copying what you publish.

## Step two — put it within everyone's reach

An identity only matters if ordinary people can actually hold it. So a key and a domain have to be as easy to come by as an email address — no server to run, nothing to configure, no cryptography to understand. That is what the hosted on-ramp, `polis.pub`, is for: the easy first address, a showcase and a waypoint, never the destination. The destination is the protocol itself, and, when you want it, a domain of your own.

But "easy" must never quietly mean "we kept your keys and you didn't notice." The promise has to hold all the way down the ladder of convenience — identical content, identical signatures, identical export — whether you read RFCs for fun or just want to write.

<a id="part-2-experience-principles"></a>
### Meeting everyone where they are

Ownership that only a developer can claim isn't ownership; it's a hobby. So the same guarantee has to reach the careful tinkerer and the person who only wants to post, through a ladder of convenience that never changes what's underneath. **This is the ladder we are building, not a list of what ships.** Today there are three rungs: polis.pub, which holds your key and signs in by a link sent to your email; the command line and web app on your own machine, which hold it locally; and a running instance on your own host, which is experimental. The command line installs with one line; there is no guided installer or desktop app yet.

| Level | Archetype | Key Location | Content Location | What it would take |
|-------|-----------|--------------|------------------|---------------------|
| 1 | **Builder** | Local, self-managed | Local, self-hosted | Spec + CLI + reference impl |
| 2 | **Developer** | Local | Local + deploy templates | CLI + templates + discovery |
| 3 | **Power User** | Local (guided) | Local (guided) | Installer + guided setup |
| 4 | **Technical Writer** | Local (in app) | Local (visible folder) | Desktop app wrapping CLI |
| 5 | **Blogger** | Browser/local | Managed (markdown files) | Web app + storage backend |
| 6 | **Burned Before** | Custodied | Managed | Full social + visible safety net |
| 7 | **Casual** | Custodied | Managed | Turnkey, indistinguishable from platforms |

The two ends look nothing alike and are identical underneath. **Level 1** is raw CLI and manual everything. **Level 4** wraps that same CLI in a desktop app whose files sit in a normal, browsable folder — the moment a careful person realizes the data was theirs all along. **Level 6** is mobile-first social with a visible safety net: the "Download Everything" button matters less for being clicked than for being *seen*. **Level 7** is a sign-in and a post box indistinguishable from any platform — and the promise still holds, because the data is still markdown and the key can be downloaded and taken elsewhere.

What keeps that true is a short list of things that must hold at *every* level, for *every* user:

1. **Content is always markdown files** — never a proprietary format or a database schema.
2. **Signatures are always the same format** — made the same way, verified the same way.
3. **Keys are always exportable** — even custodied keys can be downloaded and rotated, and a post, comment or record signed under an old key keeps verifying through the site's published key history.
4. **Export produces identical output** — a Level 7 export is the same files, usable at Level 1.
5. **The CLI is always the foundation** — every layer above is calling it, or faithfully reimplementing it.

These aren't features to be reprioritized later. They're the terms of the deed.

## Step three — make it worth holding

Nobody signs up for a foundation. People come for something to do and someone to do it with — and that is what makes holding your own identity worth it *now*, instead of in some better future.

So the things you already do online get rebuilt on owned ground. **Publishing** becomes signing files to your domain. **Following** becomes a list of URLs, with no algorithm deciding what you see. **Conversation** becomes linked posts across domains, where no single party owns the thread.

That last one needs care, and it's where the **blessing** model comes in: anyone can reply to your work — their reply lives on *their* domain, signed by *their* key — and you choose which replies your own site amplifies. Nothing is censored; the reply exists whether you bless it or not. What you control is your own front page, not other people's speech — which is [why polis says *bless*, not *moderate*](reference/in-defense-of-bless.md). The connective tissue is the **Discovery Service** — a thin coordination layer that stores metadata about content on the network, never the content itself, so people can find and follow each other across domains. Today there is one, `ds.polis.pub`. A site can also use none: it still publishes, follows and verifies, and only what travels between sites through the index waits on one, comments first ([what works without a Discovery Service](concepts/without-a-discovery-service.md)). Several Discovery Services are an aspiration with no design yet: that needs people wanting it, and the service's source being open.

The social experience is what brings people in. The ownership is what they keep.

## Step four — let the network take hold

This is the hard step, and the honest one. A network with no one in it is useful to no one, and the door only swings once enough people are already through it. Step four is where most attempts at this have died. Everything past it is earned, not promised.

What makes the bet survivable is a property most of those attempts never had: polis is useful *before* step four, and useful to exactly one person. A social network with no one in it is nothing; a polis site with no one else in it is still your website, your signed archive, your owned identity — complete, and worth having on its own. The network is upside, not a precondition. So the work keeps paying out even if the crowd is slow to arrive — and when it comes, it can come by feeding the networks that already exist rather than waiting to replace them.

## Step five — let the identity consolidate

Once the network is real, the domain-and-key you've been carrying stops being a technical detail and becomes something larger: your one identity online. Not an account per app — the drawer of logins from step one, finally collapsed into a single self you hold. It is simply *who you are*, everywhere — portable, provable, yours.

You already know the shape of this. `you@gmail.com` is a name with a place on the other side of it: recognizably yours, routable by other systems, handed out as shorthand for "this is where to find me." Email got one thing right that the platforms later un-learned — identity as an address, not the property of any single app.

polis is that shape with the missing piece restored. `you@gmail.com` you rent; the provider holds the account, and your name ends the day they close it. `you.polis.pub` you can walk away from: your key and your writing come with you, and the old key signs the handover to the next address, so anyone can check that you are still you there. What doesn't come is the old address itself: old links stay behind, and your followers find you at the new one through the record of the move, then follow it there. On a domain of your own, even the address is yours for as long as you keep it. Email made your name an address. polis makes your name something you hold the deed to.

## Step six — invert the model

Here is where it stops being a better way to publish and becomes a different arrangement entirely.

Today the application is the noun and you are a filter within it. You keep one self at each address that will have you, each holding its own slice of who you are, each the property of the company that runs it. Owning a key and a domain turns that around. **You become the noun; applications become verbs.** There is one you — a key and a body of signed content at your domain — and applications no longer keep an account *of* you. They ask for access *to* you and render a view. You don't log into them; they check in with you.

This isn't a leap the [architecture](concepts/architecture.md) has to make someday. It is the pattern it already runs, pointed outward: a theme is one rendering of your content, another theme is another, and the same signed files can be read by any client that speaks the protocol. The only open question is what would make *outside* applications start doing the same.

**What flips it.** Not goodwill, and not our say-so — incentive. A company whose business is holding your data will not volunteer to become a window onto data it no longer holds. The flip comes when the arithmetic changes: when enough people keep their identity and content on their own ground that the writing worth reading increasingly lives *outside* any single platform's walls. Past that point, an application that reads user-owned content begins each day with the whole network's work and audience available to it, while one that hoards begins with only what it can capture and cage. When reading what people already own out-competes locking them in, the first movers are new applications built for it — and the incumbents follow not because they had a change of heart, but because the cost of staying closed finally exceeds the cost of opening. That threshold is step four. The inversion is earned by adoption, not a switch we get to throw.

**What changes after.** The relationship between people and software stops being one of captivity. Leaving an application costs nothing, because your data never moves — the app you quit simply stops rendering content that was never its to keep. Competition shifts from *who can lock in the most users* to *who renders the best experience over the same open content*. New applications launch without a cold start, reading a network of content and audience that already exists. And deplatforming loses its teeth: an application can refuse to show you, but it cannot erase you — you are still at your address, signed, readable, findable. You grant access and you revoke it; the app that abuses the privilege loses the privilege, not you losing your work.

There is a consequence at the scale of the whole web, too. Because content is already separated from its presentation and openly readable — public files served over ordinary HTTPS, no login wall, no API key between a reader and the words, person or machine — the network behaves like one structured body of content the size of the internet, that no one administers. (Private content stays private; this is the public tier, by design.) It is exactly the substrate that software agents should read from and write to as well — under consent their owner grants and revokes, never a platform's.

**What it takes to make it real.** This is the honest part: the inversion is not free. Some of it ships today, and the rest is most of the remaining work.

- **A consent layer.** Scoped, revocable permission — "this application may post comments as me, and nothing else" — granted in pieces and taken back at will. This ships: each app or agent you connect gets its own signed permission, checked on every request, and you can withdraw it.
- **Signing without surrendering the key.** An application acting for you must never hold your secret key. Instead it asks *your* host — the custodian of your key, which at the higher convenience levels is already signing on your behalf — to sign and publish. This ships too, for an application connected to your site: your host signs, and the result is marked inside the signature as that application's.
- **A shared vocabulary of content types.** For applications to read and write each other's content, they need agreed definitions of what a "post," a "photo," a "review" actually is — extensible, namespaced, common. (This is also what keeps one body of content from being one undifferentiated heap: types and visibility scopes let a working note, a holiday photo, and a half-serious quip stay different things for different rooms, surfaced where you choose.) Today only the reference set ships; a real ecosystem of these is the prize that makes step six more than a demonstration.
- **An identity that survives time.** Keys rotate, domains change, people move. The identity has to stay continuously, provably *you* across all of it, or the whole structure is brittle. Key rotation and the signed handover to a new domain ship; followers moving with you does not.

None of what remains is a research problem. It is engineering and adoption — which is to say, it is the work, and the reason the unglamorous early steps matter.

## Why this isn't a pipe dream

It's fair to wonder, at the end of a vision like this, whether it's only a vision. Three things keep it on the ground.

**The pieces already exist.** Nothing here waits on an invention. Ed25519 signatures, static web hosting, domains, `.well-known` files, ordinary HTTPS — decades old, boring, everywhere. polis is an assembly of proven parts, not a bet on a breakthrough.

**Every layer can be replaced — including us.** A promise of ownership is worth exactly the ease of walking away from it, and polis's is structural. The binary, the authoring app, where your files live, how your key is held, the rendering, the theme, the host, the Discovery Service, the reader — each is a separate concern with a swappable default. Don't like the app? The files are plain markdown. Don't like the host? They're static files; move them. Don't like the Discovery Service? Use none, or write one against its published API. Don't like polis? Take your key and your content and go. What *can't* be swapped is a small, fixed contract — Ed25519 signatures over canonical content, an identity file at `.well-known/polis`, a published namespace, a discovery API, the minimum shape of the core content types — and everything else is a choice. That is what makes the ownership real instead of rhetorical: you don't own what you can't leave with. (The full layer-by-layer account is in [snap-off-architecture.md](concepts/snap-off-architecture.md).)

---

None of this is a prediction that the web *will* turn this way. It is a bet that it can, and a wager on how: not a new platform to win, but a primitive to spread — a key, a domain, and the stubborn insistence that what you sign is yours. We are early. The foundation is real; the rest is the work.

---

## Appendix: how polis relates to neighboring work

polis did not invent cryptographic identity, owned data, or applications-as-views — it assembles them in a particular way. Several efforts share parts of the same horizon; this is a quick orientation for readers who know them, not a scorecard, and several are kindred work rather than rivals.

| Project | Shared ground | Where polis differs |
|---|---|---|
| **IndieWeb** | Own your domain; your site is your identity; publish on your own site first | polis signs every post and comment with the site's key. Its pages carry microformats (`h-entry`, `h-card`) and an Atom feed; it does not use Webmention, Micropub or IndieAuth, though it is built to be compatible with the first two |
| **AT Protocol / Bluesky** | A domain as your handle; signed personal data; applications as views over data you own | No personal data server to run: the public side is static files, each signed on its own, rather than a signed repository on a PDS |
| **Nostr** | Signed content; a domain can point to your key (NIP-05) | The domain is the identity, not a pointer to it; content is files on your own site, not events held by relays; keys rotate with a published history |
| **ActivityPub / Mastodon** | Decentralized social, no single owner | No instance or inbox server; signatures are on the content, not only on server-to-server requests |
| **Solid** | You own your data; applications request access to it | Plain, public files on the open web, each signed, rather than a server that controls who reads; a website by default |

What none of them is, and polis is: **static files on your own domain — a real, indexable website — signed
by your key, already useful with zero other users, and built to syndicate *into* the networks above rather
than having to defeat them.** Today that means a feed: every v5 site publishes an Atom feed any reader can
follow. There is no bridge of polis's own into these networks; see
[polis beside Nostr, AT Protocol, ActivityPub, IndieWeb, Solid and s@](concepts/compared.md) for where
polis is worse and what is undecided.
