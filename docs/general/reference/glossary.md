# polis Glossary

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *Kind* [Reference](../../README.md#kinds-of-page)

Quick reference for polis-specific terminology.

---

### actor registry

An **operator's** signed list of the system actors it runs (`pub.polis.actor`), found through `.well-known/polis` → `actor_registry`. Each entry names what the operator **expects** an actor to do. It is not an allow-list and nothing enforces it: the operator holds its actors' keys, so what the list buys is that a deviation is observable. Managed with `polis actor`. Specified in [`signet/spec/custody.md`](../../signet/spec/custody.md).

**Related**: custody, attestation, Rosie

---

### actors

The background programs an operator runs on the sites it hosts: on polis.pub, Patrol (finds trouble), Medic (repairs it), Judge (checks trust across boundaries), Clerk (measures drift from the discovery service), Chaplain (reconciles it), Reaper (closes abandoned accounts) and Jester (rollouts). Tailor is the one a self-hoster runs by hand. Not to be confused with **Rosie**, who is the user's agent, not the operator's. See [actors](../concepts/actors.md).

**Related**: operator, actor registry, Rosie

---

### API key

A `polis_`-prefixed Bearer token for authenticating with the site's API (`/v1`). Stored as a SHA-256 hash in `.polis/api-keys.json` (minted by the site's owner through the webapp, or added by hand; a key may carry `scopes` that narrow it). A write needs one, or the owner's own sign-in in the owner app; most reads are public, and a read of what only the owner may see (drafts, messages, first-person views) needs one too.

**Related**: token, scope, connection

---

### attestation

A signed claim one party makes about someone or something else (`pub.polis.attestation`): *on this date, this issuer asserted this predicate about this subject.* One claim per file, optionally pinned to the exact version of its subject. It is never deleted; it is withdrawn by a second signed record with the predicate `pub.polis.attestation.withdrawal`. Managed with `polis attest`. Specified in [`signet/spec/attestation.md`](../../signet/spec/attestation.md).

**Related**: signature, withdrawal, tag

---

### beseech

Request blessing from a post author. Publishing a comment registers it with the discovery service, which records a `pub.polis.comment.blessing.requested` event for the post author; `polis blessing beseech` re-sends a request. The discovery service records the request and decides nothing — the post author's own software does.

**Related**: blessing, comment, discovery service

---

### blessed.json

The **signed blessing list** (`content/pub.polis.core/comment/blessed.json`): the comments a site's author has admitted onto their pages, each pinned to the version that was blessed. Written by `polis blessing grant`, `polis follow`, `polis blessing sync`, or Rosie under the author's grant — never rebuilt from discovery-service state. Used during render to embed blessed comments in post HTML. Specified in [`signet/spec/attestation.md`](../../signet/spec/attestation.md#the-signed-blessing-list).

**Related**: blessing, following.json, render

---

### blessing

An author's approval of a comment, making it visible and amplified to their audience. The blessing model is polis's anti-spam mechanism: comments exist regardless, but only blessed ones are promoted. Statuses: pending, blessed, denied.

For the rationale behind the term and the model — why "bless" rather than "approve"/"moderate", and why curation lives with the author — see [In Defense of Bless](in-defense-of-bless.md).

**Related**: beseech, comment, follow

---

### branch

`polis branch`: continue a site at a new address from its export. It makes a new key, has the old one sign the handover, and keeps everything signed before verifying. See [move off polis.pub](../guides/move-off-polis-pub.md).

**Related**: key history, rotation

---

### bundle

A namespaced package that declares content types, events, storage layout, a handler, shapes and themes. Bundles are the unit of extensibility in polis. The core bundle `pub.polis.core` declares nine content types: post, comment, follow, DM, tag, attestation, actor registry, licence and theme. Bundle definitions live at `content/<bundle-name>/bundle.json`.

**Related**: content type, event, handler

---

### canonical_url

The authoritative HTTPS URL where a post or comment is published (e.g., `https://alice.com/content/pub.polis.core/post/20260101/hello.md`; its page is `/posts/20260101/hello.html`), built from `POLIS_BASE_URL` and the content's path. It is what a site registers with the discovery service and what a reader fetches to verify. It is not a frontmatter field.

**Related**: frontmatter, signature, version

---

### comment

A reply to a post or another comment, published on the commenter's own domain. Comments are signed, carry an `in-reply-to` block (`url`, `root-post`) pointing to the parent, and request blessing from the original author when registered.

**Related**: blessing, post, beseech

---

### connection

An agent connected to a site's API: one **grant** per connection, naming the agent and what it may do, with a **token** that points at it. Every request re-checks the grant, and every write the agent makes is marked with it. See [agent access](../../handbook/agent-access.md).

**Related**: grant, scope, token, MCP

---

### content type

A category of content managed by a bundle (e.g., `pub.polis.post`, `pub.polis.comment`). Each content type's directory, mount, storage pattern and emitted events are declared in its bundle's `bundle.json`; the actions it supports are its handler's. (Notification rules live in the private `.polis/bundles/registry.json`.)

**Related**: bundle, event, policy

---

### custody

An operator holding a user's key — as polis.pub does for hosted tenants — declared openly in the operator's records. Custody is not revocable and has no principal who could refuse; that is what distinguishes it from a **grant**. Specified in [`signet/spec/custody.md`](../../signet/spec/custody.md).

**Related**: actor registry, grant

---

### did.json

A site's identity key published as a W3C `did:web` document at `.well-known/did.json`, alongside the same key in `.well-known/polis`. Retired keys stay listed for verification but can no longer sign. Specified in [`signet/spec/did-web.md`](../../signet/spec/did-web.md).

**Related**: public key, key history

---

### discovery service

An optional coordination service that enables interaction between polis sites. It verifies signatures on what sites register, indexes content metadata, records blessing requests and decisions, applies its operator's ingestion policy, and provides an event stream. It stores no content — just URLs, versions and signatures — and it decides no blessing for anyone. A site uses one at a time, or none ([without a discovery service](../concepts/without-a-discovery-service.md)).

**Related**: beseech, blessing, signature, event

---

### event

A named state change that flows through the discovery service stream (e.g., `pub.polis.post.published`, `pub.polis.comment.blessing.granted`). Events follow the pattern `<content_type>.<action>` and trigger notifications, policies, and handler logic.

**Related**: bundle, content type, discovery service

---

### feed

What the people you follow have posted, cached locally as JSONL. The site's server refreshes it when it is read and is more than two minutes old; `polis discover` lists new posts from the command line. Configured per-DS in `.polis/ds/<domain>/pub.polis.core/config/feed.json`.

**Related**: follow, discovery service

---

### follow / unfollow

**Follow**: Add an author to your trust list. With the default rules, your site blesses their future comments on any of your posts (when Rosie is on). Stored in `following.json`.

**Unfollow**: Remove an author from your trust list. Their granted blessings are re-evaluated against your policy, and any it no longer admits are denied. Both operations re-sign `following.json`.

**Related**: blessing, following.json

---

### following.json

The signed list (`content/pub.polis.core/follow/following.json`) of authors you follow, published as JSON. Under the default rules, your own site blesses comments from followed authors without manual review (when Rosie is on).

**Related**: follow, blessed.json

---

### frontmatter

YAML metadata section at the top of markdown posts and comments, enclosed by `---` markers. A post carries `title`, `published`, `generator`, `current-version`, `version-history` and `signature`, plus a `license` block when terms are stated. A comment adds `type: comment`, an `in-reply-to` block, and an `author` written after signing. Which fields a signature covers is specified in [`signet/spec/signing-base.md`](../../signet/spec/signing-base.md).

**Related**: canonical_url, signature, version

---

### grant

A user's signed record (an attestation with predicate `pub.polis.attestation.grant`) of what a **user agent** may do for them. Revocable, and scoped to named behaviours. Every act the agent performs carries a marker naming the agent and the grant, inside the signature. Specified in [`signet/spec/delegation.md`](../../signet/spec/delegation.md).

**Related**: Rosie, custody, attestation

---

### handler

The mechanism by which a bundle processes actions. Three handler types: `builtin` (native Go code), `executable` (JSON stdin/stdout to external binary), `http` (JSON POST to URL). Declared in `bundle.json`.

**Related**: bundle, content type

---

### index.jsonl

Line-delimited JSON index (`content/pub.polis.core/index.jsonl`) listing a site's published posts, comments, tags and attestations — how a reader finds records whose names HTTP cannot list. Each line is a JSON object with type, source path, title, published date and version; the format is specified in [index.jsonl](../../spec/index-jsonl.md). It is only as fresh as the site's last write or heal. Used to generate `index.html`.

**Related**: post, comment, bundle

---

### instance

One running copy of the site's software, serving one or more sites. It runs in one of three modes: **local** (on your own computer), **remote** (one person's site on a host of their choosing) or **custodied** (an operator hosting many sites and holding their keys, as polis.pub does). See [architecture](../concepts/architecture.md#where-a-site-can-run).

**Related**: remote instance, custody, operator

---

### key history

A site's own record of every identity key it has held (`public_key_history` in `.well-known/polis`). Each rotation is signed by the key it replaces, so anyone can walk the chain back to the first key and resolve an old signature to the key that made it, without asking a discovery service. Append-only. Specified in [`signet/spec/key-history.md`](../../signet/spec/key-history.md).

**Related**: public key, did.json, rotation

---

### licence

A site's signed, **outbound** statement of the terms its author's work may be used under (`pub.polis.license`), found through `.well-known/polis` → `license`. Each published work also carries the terms in force when it was published, inside its signature; a newer licence never changes an older work's terms. Set with `polis license`. Not to be confused with a **policy**, which is inbound. Specified in [`signet/spec/license.md`](../../signet/spec/license.md).

**Related**: policy, frontmatter

---

### MCP

The Model Context Protocol, by which an AI agent uses a site's tools. A site serves it at `/mcp`, made from the same API description as `/v1`, so an agent does through it exactly what the API allows its token. See [agent access](../../handbook/agent-access.md).

**Related**: connection, token, scope

---

### operator

Whoever runs an instance that hosts other people's sites, and so holds their keys: polis.pub is one. An operator declares the actors it runs in its **actor registry**.

**Related**: custody, actors, tenant

---

### owner app

The site owner's own screens, at `/_/` on the site's server: its menu (write, gather, message, enhance) around the site's cards. Only the signed-in owner sees it; readers see the public site.

**Related**: instance, shape

---

### policy

An **inbound** rule: what a site accepts from others. Rules use the grammar `<verb> <type|all|none> from <all|none|following|followers|self|thread-blessed> [at <domain>] [on <target>]`, with the verb chosen by layer — `allow`/`deny`/`bless`/`review` on a site's inbound layer, `emit`/`omit` on its outbound layer (reserved), and `allow`/`deny` for a discovery-service operator. Private policies (`.polis/policies/rules.jsonl`) are evaluated before public ones (`policies/rules.jsonl`). First match wins; with no match, access is allowed and a blessing request goes to manual review. Specified in [`policy-grammar.md`](policy-grammar.md). Not to be confused with a **licence**, which is outbound.

**Related**: event, blessing, content type

---

### post

Original content published by an author to their own domain. Posts are markdown files with signed frontmatter, stored in `content/pub.polis.core/post/YYYYMMDD/`, indexed in `content/pub.polis.core/index.jsonl`, and rendered to HTML using themes.

**Related**: comment, signature, render

---

### PQL

The polis query language: a short English sentence, such as `all posts from following`, that names what to show. The owner app's views, the `/v1/query` operation and the site's `/pql/` pages read it. Specified in [PQL](pql.md).

**Related**: feed, shape

---

### projection

A file made from another, never written by hand: `did.json` from the key history, `robots.txt` from the licence, a site's pages from its content. Fix the source, never the projection: the next write makes it again.

**Related**: did.json, licence, render

---

### public key

The Ed25519 public key used to verify signatures on your posts and comments. Published at `.well-known/polis` (and as `did.json`) so anyone, including the discovery service, can verify your content's authenticity. Every key the site has held is recorded in its **key history**.

**Related**: signature, .well-known/polis

---

### remote instance

An instance running one person's site on a host of their choosing (a server, Vercel), with no accounts and no other tenants. In one flavour the instance holds the owner's key and can act while they are away; in the other it never holds it, and only the owner signs. See [self-hosting](../guides/self-hosting.md).

**Related**: instance, custody

---

### render

Convert markdown posts and comments to styled HTML using the active shape's templates (and any the active theme overrides). The `polis render` command processes all content, applies mustache templating, embeds blessed comments, and generates the site's pages, `styles.css`, the feed and the sitemap.

**Related**: theme, snippet, template

---

### Rosie

The user's agent. Under the user's own **grant**, and signing with the user's key, she decides blessing requests by the user's published policy and marks every decision as hers. She has no key or site of her own. Keeping each tenant's content caches faithful on polis.pub is not hers: that upkeep signs nothing, and Medic runs it (see [actors](../concepts/actors.md#cache-upkeep)). See [`signet/spec/delegation.md`](../../signet/spec/delegation.md).

**Related**: grant, blessing, policy

---

### rotation

Replacing a site's identity key (`polis rotate-key`). The old key signs the handover to the new one, and the change is appended to the **key history**; content signed before the rotation stays verifiable.

**Related**: key history, public key

---

### scope

What a **token** may do, named when it is made: `appearance`, for example, lets it change the site's theme and tokens. `full` is everything a token can do. Some operations need the owner's own sign-in and refuse every token.

**Related**: token, connection, API key

---

### SDK

The JavaScript package for reading and writing a polis site from your own code, over the same `/v1` API. Published on npm as `@polis-pub/sdk`; see [the SDK](../../../sdk/packages/sdk/README.md).

**Related**: API key, token

---

### shape

A rendering approach declared by a bundle, comprising the templates and (optionally) client-side scripts that turn content into a user-facing surface. The core bundle ships three: `pub.polis.shapes.v5` (the default, used on polis.pub — the site as cards under its own menu, each item's page the item open among its neighbours, views as PQL sentences), and two that are no longer supported but still render: `pub.polis.shapes.v3` (the classic blog — per-post pages, comment threads inline) and `pub.polis.shapes.v4` (the *infinity stream* — single stream-screen, PQL-driven filtering). The active shape is set in `.polis/bundles/registry.json`. Themes are independent: a theme may target one or more shapes, and on v5 supplies tokens only.

**Related**: bundle, theme, content type

---

### signature

An Ed25519 cryptographic signature — in frontmatter for posts and comments, as a `signature` member for signed JSON files — proving the content was signed by the site's key and hasn't been tampered with. It covers the **signing base**, not simply the file. The discovery service verifies it before registering content.

**Related**: public key, Ed25519, frontmatter

---

### Signet

The identity and trust layer of polis: the signed artifacts (key history, `did.json`, licence, attestations and grants, actor registry, witness) and the rules for reading them, so that who said what, under which key and terms, can be checked by anyone without asking a server. See [Signet](../../signet/README.md).

**Related**: key history, attestation, grant, licence, witness

---

### signing base

The exact bytes a signature covers — never simply "the file". For posts and comments, the frontmatter and body minus the fields a type leaves unsigned; for signed JSON files, a compact serialisation in a fixed field order. Specified in [`signet/spec/signing-base.md`](../../signet/spec/signing-base.md).

**Related**: signature, frontmatter

---

### snippet

A reusable template fragment (HTML or markdown) included in rendered pages via `{{> snippet-name}}` syntax. Lookup is global-first: `site/snippets/`, then the active theme's snippets, then the active shape's (`.polis/bundles/pub.polis.core/shapes/<shape>/snippets/`). `{{> theme:snippet-name}}` looks in the theme first.

**Related**: theme, template, render

---

### stream

A discovery service's ordered list of **events**, which sites read from a cursor to learn what happened since they last looked. Not to be confused with the stream *shape* (`pub.polis.shapes.v4`, unsupported).

**Related**: event, discovery service

---

### tenant

A site hosted by an **operator** alongside others, such as `alice.polis.pub` on polis.pub. Its files live in their own directory on the operator's volume.

**Related**: operator, custody, instance

---

### theme

A look for a site: on the v5 shape, a set of tokens (colours, fonts, sizes) in a `v5.json`, never layout. Themes live at `.polis/bundles/pub.polis.core/themes/<name>/` per-tenant; the active theme is set via `active_theme` in `.polis/bundles/registry.json`. The core bundle ships: `daryl`, `especial`, `especial-light`, `vice`, `turbo`, `zane`, `studio13`, `studio13-nk` (user-selectable), plus `sols` (the logged-out landing theme), `stardust`, and `elwood-signal` and `elwood-noise` (defined, not yet offered), which are reserved and cannot be chosen as a personal theme. `classic` is retired (it is now `daryl`): an old site may still declare it, and it is never offered. See [themes](../concepts/themes.md), and [the themes guide](../guides/themes.md) to switch, restyle or write one. (On the unsupported blog shape a theme may override a template.)

**Related**: shape, snippet, bundle, render

---

### token

A Bearer credential for the site's API, made by the owner: an **API key**, narrowed by its **scopes**, or an agent's **connection**. Shown once when made and stored only as a hash.

**Related**: API key, scope, connection

---

### version

SHA-256 hash of content used for content-addressing and change detection, written as `current-version` (with prior values in `version-history`). Updated by `polis republish` when content changes. Previous versions are stored in `.versions/` directories alongside content.

**Related**: canonical_url, signature, frontmatter

---

### .well-known/polis

Public identity document at your domain root. Contains author details, the Ed25519 public key and its key history, site title, avatar, pointers to the bundles, licence and actor registry, and the messages key. Used by the discovery service and other readers to verify content signatures and discover site capabilities. (Active theme and active shape live in the *private* `.polis/bundles/registry.json`, not here.)

**Related**: public key, signature, bundle, canonical_url

---

### witness

A discovery service's signature over what it verified — that particular bytes existed, signed by the domain's key, by a date the site did not choose. Evidence, never a requirement: an artifact with no witness verifies exactly as before. Specified in [`signet/spec/witness.md`](../../signet/spec/witness.md).

**Related**: discovery service, signature
