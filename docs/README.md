# polis Documentation

polis is a way to publish on your own domain, sign what you write, and follow, comment and vouch across sites, with nothing in
the middle that can quietly rewrite who said what. These pages explain how it works, how to use it, how to build on it, and where
its design stops.

**Pick the door that describes you.** Each says who it is for and marks one page to start with.

## Start here

*You've just heard of polis and want to know what it is.*

| Page | What it is for |
|---|---|
| [Architecture overview](general/concepts/architecture.md) | **start here**: what polis is, where a site can run, how people and software reach it, and what a Discovery Service does |
| [Get started](general/guides/get-started.md) | make a site: on polis.pub, on this computer, on GitHub Pages or on Vercel |
| [Vision](general/vision.md) | why polis exists, and what works today |
| [Plain answers](general/plain-answers.md) | the questions people ask first: your key, moderation, who pays, deleting a post, no blockchain |
| [polis beside Nostr, AT Protocol, ActivityPub and others](general/concepts/compared.md) · [Roadmap](general/roadmap.md) | what each neighbour does better, and what polis doesn't do: by design, not yet, or undecided |
| [Glossary](general/reference/glossary.md) · [Names you will meet](#names-you-will-meet) | polis's words, and the names of the software around a site |
| [AGENTS.md](../AGENTS.md) | for an LLM helping someone, or anyone arriving from a *"Pull the thread"* marker in the source |

## Writing on polis

*You have a site and use it, wherever it runs: in a browser or at the command line.*

| Page | What it is for |
|---|---|
| [The polis app](webapp/user/user-manual.md) | **start here**: writing and looking after your site in a browser |
| [Make polis your own](general/guides/customize-polis.md) | every way to change it, from a setting in the app to hosting it yourself |
| [Command reference](cli/user/command-reference.md) · [Policies](cli/user/policies.md) | install the CLI, and every command; who may comment on you |
| [Connect your AI](webapp/user/connect-your-ai.md) · [MCP preferred](general/mcp-preferred.md) | let an AI assistant work on your site, under a permission you give and can withdraw |
| [Themes](general/guides/themes.md) · [Put a button in a post](general/guides/buttons-in-posts.md) | switch or restyle your site's look; mark a link as a button |
| [Set your terms](signet/guides/set-your-terms.md) · [Policy and licence](general/concepts/policy-and-licence.md) | say how others may use your work, and how that differs from who may reach you |
| [Who holds your key](general/security/who-holds-your-key.md) · [Registration and privacy](general/security/registration-and-privacy.md) · [Direct-message encryption](general/security/dm-encryption.md) · [Known issues](general/security/known-issues.md) | what each place holds, what the Discovery Service learns, and what is imperfect |
| [Check a site](signet/guides/verify-content.md) · [Make a claim](signet/guides/attest.md) · [Who blessed this?](signet/guides/who-blessed-this.md) | the signed layer, used by hand |

## Hosting your own site

*You run your own site: on this computer, on a static host, or on a server of your own.*

| Page | What it is for |
|---|---|
| [Host your own site](general/guides/self-hosting.md) | **start here**: what to upload and what never to, backups, upgrades, a new key, and what needs a running server |
| [Get started](general/guides/get-started.md) | the first deploy, to GitHub Pages or Vercel |
| [A polis site, file by file](general/guides/a-site-file-by-file.md) | every file of a real site: which you write, which are signed and which are made again |
| [Move your site off polis.pub](general/guides/move-off-polis-pub.md) | to an address of your own, with a key only you have held, and everything you signed still verifying |
| [Upgrade a self-hosted site](cli/user/upgrade-a-site.md) | every step Tailor takes, and how to take each one yourself |
| [Without a Discovery Service](general/concepts/without-a-discovery-service.md) | what works with none, and what needs one |
| [Implementation parity](cli/implementation-parity.md) | which CLI you need: where the Go and bash CLIs differ |

## Building on polis

*You are writing software that reads, writes or verifies polis, or a second implementation of it.*

**Your own website, showing a polis site**

| Page | What it is for |
|---|---|
| [Your own website](general/guides/your-own-website.md) | **start here**: a website of your own that displays a polis site, what stays on polis.pub, and a working example with no framework |
| [The JavaScript SDK](../sdk/packages/sdk/README.md) | read a site, and publish to it, from your own code (`@polis-pub/sdk` on npm) |
| [The Next.js package](../sdk/packages/next/README.md) | a Next.js site drawn from a polis site |
| [Webhooks](api/developer/reference.md#webhooks) | have the site tell your website when something changes |
| [The token contract](general/concepts/themes.md#the-token-contract) | the design values a site publishes, to style your website to match |

**An app or an agent**

| Page | What it is for |
|---|---|
| [The site's API](api/README.md) | **start here**: your first read, token and write, in five commands |
| [API reference](api/developer/reference.md) · [What is outside `/v1`](api/developer/site-api.md) | every operation, its tokens and scopes, errors and limits |
| [MCP and agent access](api/developer/mcp.md) | the tools an AI agent gets, generated from the same API |
| [PQL](general/reference/pql.md) · [Discovery Service API](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) · [PQL over HTTP](https://github.com/polis-sites/discovery-service/blob/main/docs/pql-json-api.md) | querying a site and the network |
| [JSON mode](cli/user/json-mode.md) | scripting the CLI |

**A second implementation**

| Page | What it is for |
|---|---|
| [The specification index](spec/README.md) | **start here**: what is normative, and [what is stable](spec/stability.md) |
| [Signet specifications](signet/README.md) · [Signing base](signet/spec/signing-base.md) · [Test vectors](signet/spec/test-vectors.json) | the identity and trust layer, precisely enough to implement |
| [The graph](signet/concepts/graph.md) · [Recipe book](signet/recipes/README.md) | identities, records and the signed edges between them; tasks run end to end by the test suite |
| [Policy grammar](general/reference/policy-grammar.md) · [Content system](general/concepts/content-system.md) · [Content types](general/concepts/content-types.md) · [Shapes](general/concepts/shapes.md) | the rules and the content model |
| [Stream architecture](ds/developer/stream-architecture.md) · [Unpublish lifecycle](ds/developer/unpublish-lifecycle.md) | how events and retractions travel |
| [Direct-message format](../cli-go/pkg/dm/FORMAT.md) · [delivery protocol](../cli-go/pkg/dm/PROTOCOL.md) | the bytes of an encrypted direct message, at rest and between sites |
| [Snap-off architecture](general/concepts/snap-off-architecture.md) | which layers can be replaced, and which can't |

## Reviewing the security and identity design

*You assess designs like this for a living, and want the threat model, the trust assumptions and the limits, and how
polis.pub is run.*

| Page | What it is for |
|---|---|
| [How polis thinks about identity and trust](signet/overview.md) | **start here**: the design on one page, including what it has not solved |
| [Security model](general/security/security-model.md) · [Known issues](general/security/known-issues.md) | the threat model and attack analysis; what a signature does not prove |
| [Identity](signet/concepts/identity.md) · [Verification](signet/concepts/verification.md) · [Projection](signet/concepts/projection.md) · [Assertions](signet/concepts/assertions.md) · [Trust](signet/concepts/trust.md) · [Delegation](signet/concepts/delegation.md) | the concepts |
| [Key history](signet/spec/key-history.md) · [Custody](signet/spec/custody.md) · [Delegation](signet/spec/delegation.md) · [Witnesses](signet/spec/witness.md) · [did:web](signet/spec/did-web.md) | each states what it does **not** claim |
| [Who holds your key](general/security/who-holds-your-key.md) · [Policy and licence](general/concepts/policy-and-licence.md) · [Direct-message encryption](general/security/dm-encryption.md) · [Registration and privacy](general/security/registration-and-privacy.md) · [What the Discovery Service knows about you](ds/what-it-knows.md) | custody, rules against terms, confidentiality, and what the Discovery Service learns, table by table |
| [How polis.pub is run](ops/README.md) · [The operator's manual](ops/admin/operator-guide.md) · [The actors](general/concepts/actors.md) · [The hosted service](ops/admin/hosted-service.md) | what an operator takes on by holding other people's keys, and the background jobs, by design |
| [Discovery Service deployment](https://github.com/polis-sites/discovery-service/blob/main/docs/admin/deployment.md) · [configuration](https://github.com/polis-sites/discovery-service/blob/main/docs/admin/configuration.md) · [What Judge could not verify](signet/guides/network-health.md) | what a Discovery Service operator can tune and check; a hosted fleet's health read from outside |
| [Check it yourself](signet/recipes/05-verify-a-site.md) · [Verify a follow file by hand](signet/recipes/14-verify-signed-edges.md) | a site you do not own, trusting nothing |
| [Report a vulnerability](general/security/SECURITY.md) | |

## Running polis

How polis.pub is run is under [Reviewing](#reviewing-the-security-and-identity-design). The source of the hosted service
is not public, so nobody else can run polis.pub's service yet: [the operator's
manual](ops/admin/operator-guide.md) is published so you can see what a host of other people's sites takes on, not as a
procedure to follow, and it says which files it names can't be opened here. To run your own site, see [Hosting your
own site](#hosting-your-own-site).

## Contributing to polis

*You are changing polis itself.*

| Page | What it is for |
|---|---|
| [Contributing](general/contributing.md) | **start here**: setup, tests and conventions |
| [Handbook](handbook/README.md) | guided tours of the source, reached from trail markers in the code |
| [CLI packages](cli/developer/packages.md) · [Webapp development](webapp/developer/development.md) · [Feed architecture](webapp/developer/feed-architecture.md) · [Dispatch engine](api/developer/dispatch-engine.md) | the codebase |
| [v5 style guide](webapp/designer/style-guide.md) · [Brand](webapp/designer/brand.md) | the rules every v5 page follows, and the wordmark and voice |
| [Bundles](general/concepts/bundles.md) · [Themes](general/concepts/themes.md) · [Templating](cli/user/templating.md) | how the bundle, its shapes and themes are put together |

## Names you will meet

The code and the docs use short names for the software that works around a site.

| Name | What it is |
|---|---|
| **Signet** | polis's identity and trust layer: signed licences, attestations, key history and the rest ([its specifications](signet/README.md)) |
| **Rosie** | the user's own agent: decides comment requests by the user's rules, under a permission the user gives and can withdraw |
| **Patrol** | looks for trouble in a site's files, and reports it |
| **Medic** | repairs what Patrol finds, and keeps the cached copies of comments faithful |
| **Judge** | checks signatures, hashes and keys independently, and reports; never repairs |
| **Clerk** | measures where a site and the Discovery Service disagree |
| **Chaplain** | settles what Clerk finds |
| **Reaper** | archives and removes abandoned accounts |
| **Jester** | holds each site to the version a rollout gives it, and can move it back |
| **Tailor** | the self-hoster's tool for bringing a site up to date, run by hand |

All but Signet, Rosie and Tailor are background jobs of a hosted service, and a self-hosted site needs none of them.
[The actors](general/concepts/actors.md) says what each one may and may not do. Other terms are in the
[glossary](general/reference/glossary.md).

## Reading paths

Some questions cut across the whole system. These pages string the relevant documents together, in order.

- [Security](paths/security.md): from the threat model to checking a site yourself
- [Trust, provenance and terms](paths/trust-provenance-and-terms.md): what is signed, what is computed, and why the difference matters
- [Building on polis](paths/building-on-polis.md): from the architecture to a second implementation

## Kinds of page

| Kind | Answers | Where |
|---|---|---|
| **Concept** | why it is this way | `signet/concepts/`, `general/concepts/`, indexed [by what it is about](general/README.md) |
| **Spec** | exactly what, precisely enough to implement | `spec/` (the [index](spec/README.md)), `signet/spec/`, `general/reference/` |
| **Guide** | how to do something, in prose | `signet/guides/`, `general/guides/`, each component's `user/` |
| **Recipe** | how to do something, as commands a test runs | `signet/recipes/` |
| **Reference** | look it up | each component: `cli/`, `webapp/`, `api/`, `ds/`, `ops/` |
| **Tour** | how the source does it | `handbook/` |

Every page opens with one line under its title saying who it is for, what kind of page it is, and what to read next. A
**See also** entry reading *no spec yet* or *no recipe yet* marks a page that does not exist yet.

## How these docs are kept true

Documentation is checked against the code before each release. Two kinds of page are checked on **every** test run: every
**recipe**'s commands are executed, and every **specification**'s worked examples are compared byte for byte with the
implementation. Every link between these pages, and every page path cited from the code, is checked on every test run too.
If a page is wrong, that is a bug: open an issue, or [report it privately](general/security/SECURITY.md) if it is a security
matter.

## By Component

| Component | Description | README |
|-----------|-------------|--------|
| [general/](general/) | Concepts and reference that span every component, indexed by what they are about | [general/README.md](general/README.md) |
| [spec/](spec/) | The specification index: what is normative and how stable it is, and the site-document specs | [spec/README.md](spec/README.md) |
| [signet/](signet/) | **Signet**: the specifications of the identity and trust layer | [signet/README.md](signet/README.md) |
| [handbook/](handbook/) | Guided tours of polis source code | [handbook/README.md](handbook/README.md) |
| [cli/](cli/) | The `polis` command line (Go, and the bash subset) | [cli/README.md](cli/README.md) |
| [webapp/](webapp/) | The site's server and its owner app | [webapp/README.md](webapp/README.md) |
| [api/](api/) | The site's one API (`/v1`), and MCP | [api/README.md](api/README.md) |
| [sdk/](../sdk/) | The JavaScript SDK and its Next.js package (outside `docs/`) | [sdk/packages/sdk/README.md](../sdk/packages/sdk/README.md) |
| [ds/](ds/) | The Discovery Service: what it does, and its public API | [ds/README.md](ds/README.md) |
| [ops/](ops/) | How polis.pub is run | [ops/README.md](ops/README.md) |
