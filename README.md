# polis

[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](https://github.com/polis-sites/polis?tab=AGPL-3.0-1-ov-file)
[![Platform: Linux | macOS | Windows](https://img.shields.io/badge/Platform-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)](https://github.com/polis-sites/polis/releases)

**Your identity is your domain and a key you control. Everything you publish is signed with it, so it stays yours wherever it lives.**

polis is a social network where you publish, follow and have conversations from your own site. There is no account you have to have and no platform in the middle deciding who sees what.

polis is not pol.is, the Computational Democracy Project's open-source tool for large-scale deliberation, and is not affiliated with it.

---

## Who you are, and why anyone should believe it

- **Identity: a domain plus a private key.** Your address says where to find you; your key proves it's you. Nobody issues your key, and no platform can revoke it. Your address is only as permanent as its domain: a `polis.pub` address depends on polis.pub, and an address on your own domain is yours for as long as you hold the domain.

- **Trust you can check, not trust you're asked for.** Every post, comment, follow and licence is signed with your site's key, so anyone can check that your site published it and that it hasn't changed since. Hold the key yourself and a reader doesn't have to trust your host, or us, that you said it. On polis.pub, polis.pub holds the key and signs for you, so there a signature vouches for polis.pub's copy; self-hosting with your own key takes us out of it.

- **Transparency: anyone can audit it.** A stranger can fetch a post, fetch your key, walk your site's key history back to its first key, and check every signature, without asking any central service. The background services that keep polis.pub healthy are listed publicly with what each is expected to do, so what they do can be compared with what they say.

## What you control

- **Consent: you decide what happens to you and your work.** Anyone can reply to your posts, on their own site; you choose which replies your readers see, and you can let a helper decide for you within rules you set. You state, in a signed licence, the terms your work may be used under, including whether AI may train on it, and polis publishes those terms where crawlers look.

## Where it lives, and how it behaves

- **Portability: no host is privileged.** Run polis on your laptop, on a host you choose, or on polis.pub. A site can move to a new host and a new address and keep its history: every post you signed still verifies, no post is re-signed, and anyone can check the handover from your old key to your new one.

- **Durability: hard to break, hard to take away, hard to make extinct.** A post is a text file with a signature, served over HTTP. There is no database to corrupt, no account you have to have, and no format that stops being readable.

## How others find it

- **Discoverability.** A discovery service helps people find conversations across sites. It records and relays, and it never decides anything on your behalf.

  It is optional. Publishing, following, reading the posts of the sites you follow, and checking signatures work with no discovery service. Comments, blessing requests, comment counts and notifications need one for now, until comments can travel without one. Searching all of polis, the directory of sites and witnessing need one by nature. [What works without a discovery service](docs/general/concepts/without-a-discovery-service.md) has the full list, and how to run without one.

---

## Three ways to run it

**On your own machine** (`local`): the polis CLI, a single binary. Sign everything locally and deploy to any static host: GitHub Pages, Netlify, a VPS. [Get started](#get-started) in a few commands.

**On polis.pub** (`custodied`): sign up, get `yourname.polis.pub` and start writing. Same signed artifacts, managed for you: polis.pub holds your key and signs for you, and you have an account there.

**On a host you run** (`remote`): your own polis instance on a platform such as Vercel, signing for you while you're away. ⚠️ Experimental.

**Why more than one?** A decentralized network needs people in it before it sustains itself. polis.pub is how people join and start writing today without setting up hosting first. The goal is a network where polis.pub is one node among many, and leaving it costs you nothing you signed.

---

## Get started

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
export PATH="$HOME/.local/bin:$PATH"             # where the installer puts polis

mkdir my-site && cd my-site
export POLIS_BASE_URL="https://example.com"      # your site's address
polis init                                       # also saves the address in .env

echo "# Hello World" > hello.md
polis post hello.md
polis render                                     # Generate HTML

# Deploy with git, here to GitHub Pages
git init -b main && git add . && git commit -m "First post"
git remote add origin https://github.com/YOUR-NAME/YOUR-REPO.git
git push -u origin main

# Once the site is live: check it from outside, then join the network
polis validate https://example.com
polis register
```

Replace `https://example.com` with your site's address, and `YOUR-NAME/YOUR-REPO` with an empty
repository you made for it. A polis site lives at the root of its domain, so on GitHub Pages use a
custom domain or a repository named `YOUR-NAME.github.io` (whose address is `https://YOUR-NAME.github.io`),
not a project page under a path; in the repository's settings, publish Pages from the `main` branch.

⛔ **Your site directory holds your private key** (`.polis/keys/id_ed25519`). `polis init` writes a
`.gitignore` that keeps `.polis/` and `.env` out of git, and a `.nojekyll` so GitHub Pages publishes
`.well-known/`, your site's identity. Deploying another way (rsync, an object store, an upload)? Leave
`.polis/` and `.env*` out: [how](docs/cli/user/command-reference.md#deploying-never-upload-polis-or-env).
`polis validate` fails if your host serves either.

`polis post`, `polis follow`, `polis discover`, `polis comment`, and more. They all support `--json` for scripting and automation, in one answer shape. See the [full command reference](docs/cli/user/command-reference.md).

---

## See it

```bash
$ export POLIS_BASE_URL="https://example.com"
$ polis init
Your name, as readers will see it on your site (press enter to leave it blank): Sam

Your posts can carry terms describing how others may use them.

  1. Reserved  (recommended)
  2. Open
  3. Unstated
  …
Press enter to state nothing for now.

Choice: 1

Rosie, your helper
  …
Switch Rosie on? Type yes or no (press enter to leave her off): no
[✓] Initialized polis site at: /home/you/my-site
[i] Public key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA...
[i] DID: did:web:example.com
[i] Name: Sam
[✓] Licence: pub.polis.license.reserved/1
[i] Rosie: off. Comments will wait for you to approve them yourself.
    Switch her on whenever you like, with the web app running (`polis-full serve` or `polis-server`),
    through the site's API: POST /v1/agents/rosie {"on": true} (owner only).
[i] Discovery service: https://ds.polis.pub (to run without one, set DISCOVERY_SERVICE_URL=none in .env)
[i] Saved POLIS_BASE_URL=https://example.com in .env (kept out of git by .gitignore; never upload it)

$ polis post essay.md
[✓] Moved essay.md into the site, signed, as content/pub.polis.core/post/20260920/essay.md (it is no longer at essay.md; …)
Published: content/pub.polis.core/post/20260920/essay.md
Title: Essay
Version: sha256:b2a1809836f3...

$ polis follow https://alice.example.com

[✓] Successfully followed https://alice.example.com
  - Added to following.json
```

---

## The blessing model

polis replaces top-down moderation with author-controlled curation.

1. Someone comments on your post (the comment lives on *their* domain)
2. They request your blessing via the discovery service
3. You review and grant or deny — blessed comments appear on your rendered post
4. Unblessed comments still exist on the commenter's domain, just not amplified to your audience

Curated conversation without censorship.

---

## Installation

### Pre-built binary (recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
```

The installer checks the release's signature with the polis release key, then the archive against the signed checksums, and installs nothing if either fails. It needs `ssh-keygen` (OpenSSH 8.0+); [SECURITY.md](SECURITY.md#security-best-practices-for-users) shows how to verify a download by hand.

The installer puts `polis-full` on your path under the name `polis`: the CLI and the local web UI (`polis serve`) in one binary.

Four binaries are available on [GitHub Releases](https://github.com/polis-sites/polis/releases):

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

## Going deeper

- **Themes** — Eight built-in themes to choose from, with Mustache-style templating. See [Templating](docs/cli/user/templating.md).
- **JSON mode** — Every command except `serve` and `mcp` answers `--json` in one shape, errors included. See [JSON Mode](docs/cli/user/json-mode.md).
- **AI integration** — polis includes a [Claude Code](https://claude.ai/code) skill for natural language workflows: "publish my draft", "check my blessing requests", "comment on Alice's post".

---

## The bash CLI as specification

The bash CLI (`cli-bash/polis`) is the original implementation (~10,000 lines of bash), and a maintained subset of the Go CLI; see [implementation parity](docs/cli/implementation-parity.md) for what it lacks. It needs only bash, jq, curl and ssh. It serves as a readable, executable specification — purpose-built for developers and LLMs to reference when porting polis to other languages. Not deprecated, not legacy: a spec you can run.

---

## Architecture

```
┌─────────────┐     imports     ┌─────────────┐
│   CLI (Go)  │ ──────────────▶ │   Webapp    │
│  cli-go/    │    cli-go/pkg/  │  webapp/    │
└──────┬──────┘                 └──────┬──────┘
       │                               │
       │ register/query                │ /v1/ API
       ▼                               ▼
┌──────────────────────────────────────────────┐
│          Discovery Service (TypeScript)      │
└──────────────────────────────────────────────┘
```

The discovery service's source is in its own repository, [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service). Its public contract is the [DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md). polis.pub's discovery service accepts up to 2,000 new content records per domain in any rolling 30 days; updates to records it already holds do not count.

---

## Documentation

**Start at [docs/README.md](docs/README.md)**: it routes you by what you are here to do. Also:

- [Trust, provenance and terms](docs/signet/README.md): signed terms of use, key history, attestations and how to verify a site
- [Reading paths](docs/paths/): guided routes through the docs, for security review and for building on polis
- [How polis.pub is run](docs/ops/README.md): the design of the hosted service and its background actors

### For Users

| Document | Description |
|----------|-------------|
| [Command Reference](docs/cli/user/command-reference.md) | Complete command reference |
| [Templating](docs/cli/user/templating.md) | Theme customization and template syntax |
| [JSON Mode](docs/cli/user/json-mode.md) | JSON output for scripting |
| [API Reference](docs/api/developer/reference.md) | Content Type REST API |
| [Glossary](docs/general/reference/glossary.md) | polis-specific terminology |

### For Developers

| Document | Description |
|----------|-------------|
| [Content System](docs/general/concepts/content-system.md) | Bundles, content types, events, filesystem layout |
| [Security Model](docs/general/security/security-model.md) | Cryptographic foundations, threat model, policies |
| [CLI Packages](docs/cli/developer/packages.md) | Package structure, import rules, version propagation |
| [Webapp Development](docs/webapp/developer/development.md) | Handler patterns, testing, frontend architecture |
| [Dispatch Engine](docs/api/developer/dispatch-engine.md) | API engine architecture and handler types |
| [Contributing](docs/general/contributing.md) | Development setup and contribution guidelines |

### General

| Document | Description |
|----------|-------------|
| [Vision](docs/general/vision.md) | Why polis exists — manifesto and experience principles |
| [Security Policy](docs/general/security/SECURITY.md) | Reporting vulnerabilities |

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
