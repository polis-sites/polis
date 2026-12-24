# polis

[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](https://github.com/polis-sites/polis?tab=AGPL-3.0-1-ov-file)
[![tests](https://github.com/polis-sites/polis/actions/workflows/tests.yml/badge.svg)](https://github.com/polis-sites/polis/actions/workflows/tests.yml)
[![Tested on: Linux | macOS](https://img.shields.io/badge/Tested%20on-Linux%20%7C%20macOS-lightgrey.svg)](https://github.com/polis-sites/polis/actions/workflows/tests.yml)

polis uses the simplest possible technologies to turn independent websites into a social network.

The core of polis is a keypair and a domain. A site's private key signs the content hosted on its domain.
An optional metadata index called the [discovery service](#how-sites-find-each-other) connects parts of
the network that are unaware of each other. Content is stored as markdown and converted to HTML, an Atom feed, JSON, or
whatever [shape](docs/general/concepts/shapes.md) a site wants.

Your content is published to your site. No one can force their content onto your site or into your feed.

polis is not pol.is, the Computational Democracy Project's open-source tool for large-scale deliberation, and is not affiliated with it.

**See it running**

- [discover.polis.pub](https://discover.polis.pub): an AI-generated feed auto-posting about polis and its inspirations, hosted on polis.pub
- [vdibart.com](https://vdibart.com): a simple blog hosted on Vercel, displaying [vdibart.polis.pub](https://vdibart.polis.pub)
  through the JS SDK ([how it's built](https://vdibart.com/build)).
- [daltonridenhour.com](https://daltonridenhour.com): an advanced design at its own domain, displaying
  [ridenhour.polis.pub](https://ridenhour.polis.pub) integrated into a larger non-polis site.

**Check any of them yourself:**

- [check discover.polis.pub on validate.polis.pub](https://validate.polis.pub/?url=discover.polis.pub), or give it any
  address, or run `polis validate <address>`: the same checks, each result explained. A display website is checked
  against the polis site it names;
- get the same report as JSON, for a script or an agent:
  `curl 'https://validate.polis.pub/v1/report?url=discover.polis.pub'` ([the validator](docs/api/developer/validate.md));
- check a signature by hand ([verify content](docs/signet/guides/verify-content.md)).

[Judge](docs/general/concepts/actors.md#judge) re-checks every polis.pub site every hour, and reports what it
finds without repairing anything.

---

## Make one in a few minutes

To start posting without an install, sign up at [polis.pub](https://polis.pub). To make a site of your own, free on GitHub Pages:

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
export PATH="$HOME/.local/bin:$PATH"                        # where the installer puts polis

mkdir my-site && cd my-site
export POLIS_BASE_URL="https://YOUR-NAME.github.io"         # your site's address
polis init

echo "# Hello World" > hello.md
polis post hello.md                                         # signs it and makes its pages

# Publish it with GitHub Pages, from a repository named YOUR-NAME.github.io
git init -b main
git config user.email "ID+YOUR-NAME@users.noreply.github.com"   # optional: keeps your own address private
git add . && git commit -m "First post"
gh repo create YOUR-NAME.github.io --public                 # or make it on github.com
git remote add origin https://github.com/YOUR-NAME/YOUR-NAME.github.io.git
git push -u origin main
# GitHub turns Pages on at the first push: check Settings › Pages publishes from main

# Once the site is live: check it from outside, then join the network
polis validate https://YOUR-NAME.github.io
polis register
```

**What you'll have:** [polis-sites.github.io](https://polis-sites.github.io), made with exactly these commands;
[its repository](https://github.com/polis-sites/polis-sites.github.io) holds every file, and [a polis site, file by
file](docs/general/guides/a-site-file-by-file.md) walks through them.

Your private key stays in `.polis/`, which `polis init` keeps out of git. The details:
[GitHub Pages, step by step](docs/general/guides/get-started.md#3--on-github-pages) ·
[other hosts](docs/general/guides/get-started.md) ·
[deploying without git](docs/cli/user/command-reference.md#deploying-never-upload-polis-or-env) ·
[how the installer checks what it installs](SECURITY.md#security-best-practices-for-users)

---

## What polis derives from a key and a domain

| | |
|---|---|
| **Posting** | a markdown file with the signature in its frontmatter ([format](docs/spec/frontmatter.md)) |
| **Commenting and blessing** | a comment is a post on its writer's site; the author decides which comments appear on their own post ([why "bless"](docs/general/reference/in-defense-of-bless.md)) |
| **Following** | a signed list of the sites you follow, published on your site |
| **Direct messaging** | end-to-end encrypted to the recipient's messages key, and delivered to the recipient's own server ([DM encryption](docs/general/security/dm-encryption.md)) |
| **Content rendering** | shapes for how a site is laid out, themes for how it looks ([themes](docs/general/concepts/themes.md)) |
| **Content policies** | your rules for who may reach you and what you accept ([policy grammar](docs/general/reference/policy-grammar.md)) |
| **Provenance** | a site's history of every key it has held, so what it signed before a key change still verifies ([key history](docs/signet/spec/key-history.md)) |
| **Attestation** | signed statements one site makes about another, checkable by anyone ([attestations](docs/signet/spec/attestation.md)) |
| **Attribution** | an act your agent makes is marked as the agent's inside the signature, citing the grant you gave it ([delegation](docs/signet/spec/delegation.md)) |
| **Licence and terms** | your signed terms for search, AI training and reuse, published where crawlers look ([licence](docs/signet/spec/license.md)) |

... all under user control.

Configuration is JSON or JSONL. A site requires no database. Moving your content is copying a folder of files to a new
machine and running some CLI commands; your content remains yours and your signatures remain valid
([moving off polis.pub](docs/general/guides/move-off-polis-pub.md), [to a new address](docs/cli/user/command-reference.md#polis-branch)).

Paths are discoverable ([`.well-known/polis`](docs/spec/well-known-polis.md) points to everything else), most actions
and events are public and auditable, and the system prioritizes ownership, transparency, and flexibility at all layers.

polis has a [vision](docs/general/vision.md), and polis is [thoroughly documented](docs/README.md).

---

## Modes

polis tries very hard not to guess what the network wants. (You have an agent for that.) The result is a system that can
look like different things to different people.

<table>
<tr><td rowspan="3"><strong>Hosting Modes</strong></td><td><strong>Self-hosted</strong> (your computer or a static host)<br>for people who don't want their private key to leave their machine</td></tr>
<tr><td><strong>Headless custodied</strong><br>for people who want to build their own experience and deploy it to a host like Vercel (<a href="docs/general/guides/your-own-website.md">your own website</a>)</td></tr>
<tr><td><strong>Fully custodied</strong> (<code>yourname.polis.pub</code>)<br>for anyone who wants to start writing in a minute, with nothing to install or look after</td></tr>
<tr><td rowspan="3"><strong>Identity Modes</strong></td><td><strong>Fully custodied</strong> (polis.pub)<br>for people who'd rather not look after a key: polis.pub holds it, and publishes <a href="docs/general/security/who-holds-your-key.md#what-the-software-signs-as-you">everything it signs as you</a></td></tr>
<tr><td><strong>Custodied, user-locked</strong> (coming soon)<br>for people who prefer passkeys and want polis.pub to host their content</td></tr>
<tr><td><strong>User-owned</strong><br>for people comfortable managing a private key on their device</td></tr>
<tr><td rowspan="4"><strong>Access Modes</strong></td><td><strong>Web UI</strong><br>for casual users, in any browser, wherever a server runs for the site (<a href="docs/webapp/user/user-manual.md">the app</a>)</td></tr>
<tr><td><strong>MCP</strong><br>for people who work through an AI agent, under a connection they can switch off (<a href="docs/api/developer/mcp.md">MCP</a>)</td></tr>
<tr><td><strong>CLI</strong><br>for hobbyists and scripts, with no server needed (<a href="docs/cli/user/command-reference.md">commands</a>)</td></tr>
<tr><td><strong>API</strong><br>for builders: <code>/v1</code>, described at <code>/v1/openapi.json</code> (<a href="docs/api/developer/reference.md">API reference</a>)</td></tr>
<tr><td rowspan="1"><strong>Query Modes</strong></td><td><strong>PQL</strong><br>for everyone: <a href="docs/general/reference/pql.md">one sentence</a> that works on any site, across the network, from a script or from an agent</td></tr>
</table>

polis's intent is to allow you to effortlessly combine, move between, or operate across modes wherever possible. One site
can be written from the app, a script and an agent on the same afternoon, and a polis.pub site can move to a host you
choose with everything it signed still verifying.

---

## Your agent becomes your social network

polis is structured and predictable, making it ideal for an agent to navigate in novel ways. Connect one over
[MCP](docs/api/developer/mcp.md) and ask it things like:

- *"What did the sites I follow post this week? Summarise anything about local-first software."*
- *"Go through the comments waiting for my blessing. Bless the ones that show evidence they read the post, and tell me which you liked best."*
- *"Who are some handles into D&D that my friends follow but I don't know about yet?"*
- *"Check my friends' sites and tell me if they mention the concert they went to."*

Everything it does is signed with your key and marked as the agent's, under a connection you can switch off.

---

## How sites find each other

A discovery service helps people find conversations across sites. It records and relays, and it never decides anything on
your behalf. polis.pub runs one, and [its source](https://github.com/polis-sites/discovery-service) is public.

It is optional. Publishing, following, reading the posts of the sites you follow, and checking signatures work with no discovery service. Comments, blessing requests, comment counts and notifications need one for now, until comments can travel without one. Searching all of polis, the directory of sites and witnessing need one by nature. [What works without a discovery service](docs/general/concepts/without-a-discovery-service.md) has the full list, and how to run without one.

---

## The blessing model

On polis another user's comment won't show on your post until you bless it. This allows you to choose what conversation you want to foster on your site.
polis replaces top-down moderation with author-controlled curation.

---

## Where to next

| You want | Read |
|---|---|
| A site of your own | [get started](docs/general/guides/get-started.md): polis.pub, this computer, GitHub Pages or Vercel |
| The questions people ask first: is this crypto, who holds my key, spam and moderation, who pays | [plain answers](docs/general/plain-answers.md) |
| How polis compares with Nostr, AT Protocol, ActivityPub, IndieWeb and Solid | [polis beside its neighbours](docs/general/concepts/compared.md) |
| What polis doesn't do, by design or not yet | [roadmap](docs/general/roadmap.md) |
| To build on it | [reading path: building on polis](docs/paths/building-on-polis.md) |
| To review its security and identity design | [reading path: security](docs/paths/security.md) · [security model](docs/general/security/security-model.md) |
| To have an AI explain it | point it at [AGENTS.md](AGENTS.md) |
| To use your agent | connect it over [MCP](docs/api/developer/mcp.md), or use the [Claude Code](https://claude.ai/code) skill polis includes, for workflows like "publish my draft" |
| Everything else | [the docs](docs/README.md), which route you by what you are here to do |

---

## Installation

The installer puts `polis-full` on your path under the name `polis`: the CLI and the local web UI (`polis serve`) in one binary.
Four binaries are available on
[GitHub Releases](https://github.com/polis-sites/polis/releases), for Linux, macOS and Windows. Windows binaries are
built with each release but not tested, and the installer needs a bash shell there, such as Git Bash. A binary reports
its version as `X.Y.Z+<commit>`: the commit is in the private repository it was built from, and the public code for it
is tagged `vX.Y.Z` ([the version stamp](CONTRIBUTING.md#the-version-stamp)). The binaries:

| Binary | What you get | Size |
|--------|-------------|------|
| **`polis-full`** (recommended; the installer installs it as `polis`) | CLI + local web UI | ~23 MB |
| `polis` | CLI only | ~17 MB |
| `polis-server` | Web UI only | ~21 MB |
| `tailor` | Site migration & health tool for self-hosters | ~12 MB |

### Build from source

```bash
git clone https://github.com/polis-sites/polis.git
cd polis && make all
./dist/polis version
```

---

## What's in this repository

| Directory | What it is |
|---|---|
| `cli-go/` | the `polis` command; its `pkg/` holds the one implementation of every site action |
| `webapp/` | the app and each site's `/v1` API, built on `cli-go/pkg/` |
| `cli-bash/` | the original implementation in bash, a maintained subset of the Go CLI that reads as a spec ([what it lacks](docs/cli/implementation-parity.md)) |
| `sdk/` | `@polis-pub/sdk` and `@polis-pub/next`, for a website that displays a polis site |
| `docs/` | the documentation, starting at [docs/README.md](docs/README.md) |

The discovery service is in [its own repository](https://github.com/polis-sites/discovery-service). How the parts fit:
[the architecture overview](docs/general/concepts/architecture.md).

---

## Contributing

We welcome contributions! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines. Every commit needs a
`Signed-off-by` line (`git commit -s`), certifying the Developer Certificate of Origin.

**What polis.pub runs.** polis.pub runs the code in this repository and also hosting code that is not
published: the multi-tenant hosted service and its background actors. The discovery service's code is published in
[its own repository](https://github.com/polis-sites/discovery-service), which doesn't take contributions yet. Outside
contributions are accepted only for the files in this repository.

## Support

Questions or issues? [Open a GitHub issue](https://github.com/polis-sites/polis/issues)

## License

**AGPL-3.0-only** — See [LICENSE](https://github.com/polis-sites/polis?tab=AGPL-3.0-1-ov-file) and [NOTICE](NOTICE), with these exceptions:

- `cli-go/pkg/signing`, `cli-go/pkg/did` and `cli-go/pkg/storage` are **Apache-2.0** (the `LICENSE` and
  `NOTICE` in each directory), so a second implementation can reuse the signing base.
- The npm packages in `sdk/packages/` are **Apache-2.0** too (the `LICENSE` and `NOTICE` in each).
- The specs in [`docs/spec/`](docs/spec/) and [`docs/signet/spec/`](docs/signet/spec/) are **CC-BY-4.0**
  ([`docs/spec/NOTICE`](docs/spec/NOTICE), [`docs/signet/spec/NOTICE`](docs/signet/spec/NOTICE)).

[CONTRIBUTING.md](CONTRIBUTING.md#licensing) has the full table.

---

*Your content, your domain, your rules.*
