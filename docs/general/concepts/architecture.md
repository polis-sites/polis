# polis Architecture Overview

*For* [Developers](../../README.md#building-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) · [Writers](../../README.md#writing-on-polis) — *Kind* [Concept](../../README.md#kinds-of-page) — *See also* [reference](../../spec/README.md) · [guide](../guides/get-started.md)

What polis is, where a site can run, how people and software reach it, and what the discovery service does. Read this
first; every other page fills in one part of it.

---

## Your site is in the middle

**polis is a way to publish a personal website whose every post and comment is signed by its author.** A polis site is
a folder of files at an address of your own (`https://alice.example`):

- your posts and comments, as markdown, each **signed with your key** (Ed25519);
- your follows, blessings and terms, signed the same way;
- the web pages, feed and sitemap made from them;
- `/.well-known/polis`, which publishes your public key and the history of every key you have held.

Anyone can fetch a file and check its signature against the key the site publishes, with no account and no server of
polis's in the way ([verify content](../../signet/guides/verify-content.md)). Your address is your identity; your key is
how you prove that something at it is yours ([identity](../../signet/concepts/identity.md)). The file formats are
specified ([the specifications](../../spec/README.md)); the reference implementation is the Go code in `cli-go/pkg/`.

```
                 readers          feed readers        other websites
                (the pages)       (/feed.xml)         (the SDK, a projection)
                      \                |                 /
                       \               |                /
                  ┌──────────────────────────────────────────┐
   you ─────────► │   YOUR SITE  (files at your address)     │ ◄──── software: /v1, MCP, /pql/
   (owner app,    │   signed posts, comments, follows,       │
    CLI)          │   blessings, terms; .well-known/polis    │
                  └──────────────────────────────────────────┘
                                   │  ▲
                announces what     │  │  the event stream: what others did
                you published      ▼  │  that concerns you
                  ┌──────────────────────────────────────────┐
                  │   A DISCOVERY SERVICE  (optional)        │
                  │   ds.polis.pub by default                │
                  └──────────────────────────────────────────┘
```

---

## Where a site can run

The folder is the same wherever it lives. What changes is who holds your key and whether a server runs for you:

| Where | Who holds the key | What runs |
|---|---|---|
| **polis.pub** (`yourname.polis.pub`) | polis.pub | a server for every site: the owner app in any browser, messages, Rosie |
| **Your own computer** | you | `polis`, and `polis serve` while you use the app |
| **A static host** (GitHub Pages, Vercel, any web server) | you, on your computer | nothing: the host serves files you upload |
| **A remote instance** of your own ⚠️ experimental | the instance, with your recovery key on your computer | your own server, while you're away |

How to start with each: [get started](../guides/get-started.md). A static host serves everything a reader needs, but it
can't receive direct messages, and nothing on it decides comments while your computer is off
([what a static host can't do](../guides/self-hosting.md#what-a-static-host-can-do-and-what-needs-a-running-server)). A
site can move: a polis.pub site to a host you choose ([move your site off polis.pub](../guides/move-off-polis-pub.md)),
and any site to a new address, with `polis branch`. Who can sign as you in each case:
[who holds your key](../security/who-holds-your-key.md).

---

## How people and software reach it

- **Readers** read the pages, which hold everything, blessed comments included: reading needs no script and no
  discovery service. Two small scripts add the reader's own side where a site uses them: the **widget** (follow, and a
  reply box that acts through the reader's own site) and, on polis.pub, a mark that leads a signed-in visitor back to
  their own site ([the tour](../../handbook/foreign-site-widget.md)).
- **Feed readers** follow `/feed.xml`, an Atom feed of the newest 50 posts, with no polis software at all.
- **You**, the owner, write in the **owner app** at `/_/` (write, gather, message, enhance), wherever a server runs for
  your site, or with the **CLI** (`polis post`, `polis render`, …) in the site's folder
  ([the polis app](../../webapp/user/user-manual.md), [command reference](../../cli/user/command-reference.md)).
- **Software** uses the site's one API, `/v1`, described at `/v1/openapi.json`
  ([API reference](../../api/developer/reference.md)). Agents reach the same operations over MCP, under a connection
  you grant and can switch off ([MCP](../../api/developer/mcp.md)); every act an agent makes is marked as its own inside
  the signature. Any site answers a query in [PQL](../reference/pql.md) at `/pql/<sentence>`.
- **Another website** can show your site: the JS SDK (`@polis-pub/sdk`, and `@polis-pub/next` for Next.js) reads a
  site from its published files, and a signed projection says which website displays it
  ([projection](../../signet/concepts/projection.md)).

Every one of these reaches the same actions: each site action has one implementation, in `cli-go/pkg/ops`, which the
app, the API, MCP and the CLI all call.

---

## What a discovery service does

A site on its own can be read, verified and followed by feed. What it can't do alone is learn that someone **else**
commented on it, followed it or blessed something. A **discovery service** (DS) is how sites tell each other:

- **a directory of sites**: who has registered, and each site's public key and key history, as it saw them;
- **a record of what was published**: the address, version and signature of each post, comment, follow, blessing and
  tag. The content itself stays on the author's site;
- **the event stream**: what happened that concerns your site (a comment on your post, a follow, a blessing), which your
  site's server reads to fill its feed and its lists;
- **comment counts** across sites, and title search;
- **its operator's rules** about what it accepts ([policy grammar](../reference/policy-grammar.md), Layer 3).

It checks signatures on what it is given, and **it decides nothing for you**: it never applies your rules and never
blesses a comment. That is your own software's, under your rules (Rosie, if you switch her on).

It is optional. `DISCOVERY_SERVICE_URL=none` switches it off, and each command does its local work and says what it
skipped ([without a discovery service](without-a-discovery-service.md)). A site that registered can leave: its
registration goes, and the records of what it published stay, with the public keys they are checked against
([registration and privacy](../security/registration-and-privacy.md#what-happens-when-you-unregister)). The default is `ds.polis.pub`, which
polis.pub runs. Its source is public ([polis-sites/discovery-service](https://github.com/polis-sites/discovery-service)),
though not packaged for others to run yet, and its API is documented, so anyone can write another
([DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md)). None other exists yet.

**A comment, end to end.** Alice writes a comment on Bob's post. Her site signs it, publishes it on her own site, and
announces it to the DS, which records a blessing request. Bob's site reads the request from the stream. If his rules
settle it and Rosie is on, she decides; otherwise it waits in his *write* section, under comments to bless. His answer is
signed with his key and announced, and Alice's site sees it the next time it reads the stream. A blessed comment then
shows on Bob's pages.

---

## What polis.pub adds

polis.pub is the same code run for many sites: each `yourname.polis.pub` is a site with its own folder, served by one
service with accounts and sign-in (in Postgres) and the default DS. Because it holds every site's key, it also runs
**background actors** that keep the sites in order, each doing one job and saying what it did
([actors](actors.md)): **Patrol** finds drift from the site format and **Medic** repairs it; **Judge** checks
signatures and key histories and only reports; **Clerk** compares what a site holds with what the DS was told and
**Chaplain** re-sends what was missed; **Reaper** reminds, then removes, accounts never verified; **Jester** moves a site
between designs when it is rolled out. Two more are not polis.pub's: **Tailor** is a separate `tailor` program a
self-hoster runs to check a site and, with `--apply`, fix it; **Rosie** is your own agent, deciding comments by your
rules wherever your site's server runs.

---

## The code

| Part | Where | What it is |
|---|---|---|
| The core packages | `cli-go/pkg/` | the file formats, signing, rendering, and `ops`, the one implementation of every site action |
| The CLI | `cli-go/` (`polis`) | the command line, calling `ops` in process |
| The server and owner app | `webapp/` (`polis-server`, `polis-full`) | `/v1`, MCP, `/pql/`, the owner app, and serving a site |
| The bash CLI | `cli-bash/` | a maintained subset of the Go CLI ([parity](../../cli/implementation-parity.md)) |
| The JS SDK | `sdk/` | `@polis-pub/sdk` and `@polis-pub/next` |
| The discovery service | [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service) | what `ds.polis.pub` runs; [its API](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) |

The webapp imports the CLI's packages and never the reverse. The bundle format lets a site declare content types,
shapes and themes; today polis loads only its own bundle, `pub.polis.core` ([bundles](bundles.md)).

---

## "Where do I go for X?"

| If you want to… | Start here |
|---|---|
| Start a site | [get started](../guides/get-started.md) |
| Write in a browser | [the polis app](../../webapp/user/user-manual.md) |
| Publish from the terminal | [command reference](../../cli/user/command-reference.md#polis-post-file) |
| Put a site on a host of your own | [host your own site](../guides/self-hosting.md) |
| Leave polis.pub | [move your site off polis.pub](../guides/move-off-polis-pub.md) |
| Change how a site looks | [the themes guide](../guides/themes.md) |
| Write a policy rule | [policies](../../cli/user/policies.md) and [policy grammar](../reference/policy-grammar.md) |
| Connect an AI agent | [connect your AI](../../webapp/user/connect-your-ai.md) |
| Build on a site's API | [API reference](../../api/developer/reference.md) |
| Query a site or the network | [PQL](../reference/pql.md) |
| Verify someone else's content | [verify content](../../signet/guides/verify-content.md) |
| Understand identity, keys and trust | [security model](../security/security-model.md) |
| Write a second implementation | [the specifications](../../spec/README.md) |

---

## See also

- [`vision.md`](../vision.md) — Why polis exists.
- [A polis site, file by file](../guides/a-site-file-by-file.md) — A real site's every file, and what a static host can't do.
- [`snap-off-architecture.md`](snap-off-architecture.md) — Which layers you can replace today.
- [`content-system.md`](content-system.md) — How the reference implementation lays out a site.
- [`glossary.md`](../reference/glossary.md) — Quick lookup for polis-specific terms.
