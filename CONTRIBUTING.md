# Contributing to polis

*For* [Contributors](https://github.com/polis-sites/polis/blob/main/docs/README.md#contributing-to-polis) — *Kind* [Guide](https://github.com/polis-sites/polis/blob/main/docs/README.md#kinds-of-page) — *See also* [tour](https://github.com/polis-sites/polis/blob/main/docs/handbook/README.md)

Thank you for your interest in contributing to polis! This document says how a contribution reaches the code, then covers the development setup for each component and the conventions to follow.

## Where development happens

**polis is developed in a private repository, which publishes to this one.** Each release copies the public part of
the private tree here as one commit (`Release vX.Y.Z`), so this repository's history is a series of releases, not
the day-to-day commits. Nothing is developed here directly, and a pull request is never merged on GitHub.

**Pull requests are welcome, and are applied by hand:**

1. For anything large (a new command, a change to a data format or the protocol, a new platform), **open an issue
   first**, so we can agree on the approach before you write it.
2. Open the pull request here as usual, with every commit signed off (below).
3. If it is accepted, we apply it in the private repository **with you kept as the commit's author** and your
   sign-off kept, and it ships in the next release.
4. We then close the pull request with a link to the release that carries it. A closed pull request with that link
   is an accepted one; a pull request we cannot take is closed with the reason.

**Sign off every commit** (`git commit -s`). The `Signed-off-by:` line certifies the
[Developer Certificate of Origin](https://developercertificate.org/): that you wrote the change, or have the right
to submit it, under the licence of the files it changes ([Licensing](#licensing)). The full text and the
check that enforces it are under [Sign your work](#sign-your-work-the-dco).

### Tests on every push

The [tests workflow](https://github.com/polis-sites/polis/actions/workflows/tests.yml) runs on every push and pull
request here: the Go CLI's and the server's tests (on Linux and macOS) and the bash CLI's (on Linux). It runs what
this repository holds; the hosted service is not published, and its tests run in the private repository before each
release. The Discovery Service runs its own tests in its own repository.

### The version stamp

A released binary reports its version as `X.Y.Z+<commit>` (`polis version`), for example `0.72.0+1a2b3c4d`. The
part after the `+` is the commit **in the private repository** that the release was built from. You cannot look it
up here; it tells us exactly which source a bug report is about, so include it. The public commit for the same
code is the `Release vX.Y.Z` commit, tagged `vX.Y.Z`.

### Built with AI, and the marks in the comments

**polis is built with AI assistance.** Most of the code and these docs were written by AI coding agents, directed and reviewed
by a person, so the comments are longer than you may be used to: they say why a thing is the way it is, for the next
person or agent to change it. Three marks in them are worth knowing:

| Mark | Means |
|---|---|
| ⛔ | a rule: breaking it breaks something, usually a security property or a signature |
| ⭐ | the point: the one thing to take from the passage |
| ⚠️ | a trap: something that looks fine and is not, or a limit to know about |

The names that appear in the code (Patrol, Medic, Judge and the rest) are explained under
[Names you will meet](https://github.com/polis-sites/polis/blob/main/docs/README.md#names-you-will-meet). Contributions written with AI are welcome on the same terms as any
other: you sign off that you have the right to submit them, and you can answer for what they do.

## Repository Layout

polis has five main components:

| Component | Language | Status | Description |
|-----------|----------|--------|-------------|
| `cli-go/` | Go | Active | Go CLI — core packages imported by the webapp |
| `webapp/` | Go | Active | The server: the owner app (at `/_/`) and the site's API (`/v1`). polis.pub's hosted service is built on it, but the hosted service's own code is not in the public repository |
| `cli-bash/` | Bash | A maintained subset of the Go CLI | The original CLI. It gets correctness and security fixes, and may not receive every other update; its version number tracks the Go CLI's, not its capability |
| `sdk/` | JavaScript | Active | The npm packages `@polis-pub/sdk` (read and write a site over `/v1`) and `@polis-pub/next` (Next.js) |
| Discovery Service | TypeScript | Active, in its own repository | [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service): the Hono server at `ds.polis.pub`. The [DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) is the stable public contract. |

**Key dependency rule:** The Go CLI (`cli-go/pkg/`) owns all core packages. The webapp imports from the CLI, never the reverse.

## How to Contribute

### Reporting Bugs

Before submitting a bug report:

1. Check existing issues to avoid duplicates
2. Use the latest version
3. Include in your report:
   - Which component (Go CLI, webapp, bash CLI, Discovery Service)
   - OS and version
   - Steps to reproduce
   - Expected vs actual behavior
   - Relevant error messages

### Suggesting Features

Feature requests are welcome! Please:

1. Check existing issues for similar requests
2. Describe the use case clearly
3. Specify which component it affects

### Submitting Changes

How an accepted pull request is taken in is under *Where development happens*, above.

1. **Fork** the repository
2. **Create a branch** for your changes:
   ```bash
   git checkout -b feature/your-feature-name
   ```
3. **Make your changes** following the conventions below
4. **Test** your changes (see component-specific sections)
5. **Commit** with clear, descriptive messages, each signed off (`git commit -s`; see [Sign your work](#sign-your-work-the-dco))
6. **Open a Pull Request** with:
   - Clear description of the changes
   - Which component(s) are affected
   - Reference to any related issues

## Go CLI (`cli-go/`)

### Prerequisites

- **Go 1.26+** (`cli-go/go.mod`; with `GOTOOLCHAIN=local` an older Go refuses to build)

### Development

```bash
cd cli-go

# Build
go build ./...

# Run tests
go test ./...

# Build CLI binary
go build -o polis ./cmd/polis
```

### Package Structure

Core packages live in `cli-go/pkg/` and are designed to be importable:

- `pkg/ops/` — The action layer: every site action's one implementation, which `/v1`, MCP and the CLI all reach
- `pkg/publish/` — Post publishing logic
- `pkg/comment/` — Comment management
- `pkg/blessing/` — Blessing workflow
- `pkg/signing/` — Ed25519 cryptographic signing
- `pkg/render/` — Markdown to HTML rendering
- `pkg/template/` — Mustache-like template engine
- `pkg/discovery/` — Discovery Service HTTP client
- `pkg/metadata/` — Public index (JSONL) management

See [cli-go/README.md](https://github.com/polis-sites/polis/blob/main/cli-go/README.md) for the full package list and library usage examples.

### Version Propagation

Packages that write version strings into files must follow this pattern:

1. Add `var Version = "dev"` after imports
2. Add `func GetGenerator() string { return "polis-cli-go/" + Version }`
3. Add `<pkg>.Version = Version` in `cmd/root.go` `Execute()`
4. Use `GetGenerator()` (not bare `Version`) when writing to metadata files
5. Add a test verifying the written version matches `GetGenerator()`

### Code Style

- Run `gofmt` on what you change
- Follow existing patterns in the codebase
- Tests go in `*_test.go` files alongside implementation
- Use `t.TempDir()` for test fixtures

## Webapp (`webapp/`)

### Prerequisites

- **Go 1.27+** (`webapp/go.mod`)

### Development

```bash
cd webapp

# Build webapp-only binary
go build -o polis-server ./cmd/server

# Build bundled binary (CLI + serve)
go build -o polis-full ./cmd/polis-full

# Run tests
go test ./...

# Quick iteration: build and run
go build -o polis-server ./cmd/server && ./polis-server
```

### Critical Rules

- The webapp **imports from `cli-go/pkg/`**, never the reverse
- If you change packages in `cli-go/`, rebuild both: `cd cli-go && go build ./... && cd ../webapp && go build ./...`
- Add or update tests for every handler change
- Check bash CLI parity when modifying behavior that both CLIs share

See the [webapp development guide](https://github.com/polis-sites/polis/blob/main/docs/webapp/developer/development.md) for detailed patterns, handler conventions, and frontend architecture.

### Key Files

- `internal/server/server.go` — Server struct and configuration
- `internal/server/routes.go` — The routes outside `/v1`, each with its reason
- `internal/api/router.go` — `/v1`, the site's one API: content operations, auth, the live-grant check
- `internal/server/site_api.go`, `owner_api.go` — the host's own `/v1` operations (settings, agents, messages)
- `internal/server/handlers.go` — the handlers those operations and routes reach
- `internal/webui/www/v5/` — the owner app (the v5 app), which calls `/v1` only

⛔ A site action (publish, comment, follow, …) has one implementation, in the action layer
(`cli-go/pkg/ops`), reached through `/v1`; nothing new goes under `/api/`. The
[webapp development guide](https://github.com/polis-sites/polis/blob/main/docs/webapp/developer/development.md#adding-an-operation)
says how to add one.

## Bash CLI (`cli-bash/`)

> The bash CLI is **a maintained subset of the Go CLI**: correctness and security fixes are welcome, and new features go in the Go CLI first. Its version number tracks the Go CLI's, so a matching version does not mean matching capability — see [implementation-parity.md](https://github.com/polis-sites/polis/blob/main/docs/cli/implementation-parity.md).

### Prerequisites

- **Bash 4.0+**, **OpenSSH 8.0+**, **jq**, **curl**, **sha256sum/shasum**
- **ShellCheck** (for linting)

### Development

```bash
cd cli-bash

# Lint
shellcheck polis

# Run tests
./tests/run_tests.sh

# Run tests by category
./tests/run_tests.sh --category unit
./tests/run_tests.sh --skip-network
```

### Code Style

- Quote variables: `"$variable"` not `$variable`
- Use `[[ ]]` for conditionals
- Use `$(command)` not backticks
- Functions: `snake_case`; constants: `UPPER_SNAKE_CASE`
- All commands must support `--json` output mode

## SDK (`sdk/`)

```bash
sh sdk/test.sh     # every package's tests, with no install: Node only
```

Each package has its own README and CHANGELOG; `@polis-pub/sdk` also has an AGENTS.md for coding agents.

## Discovery Service

The DS has its own repository, [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service). It does not take pull requests yet. Issues, API-contract feedback and proposed event-stream additions are welcome there.

See the [DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) and [stream architecture doc](https://github.com/polis-sites/polis/blob/main/docs/ds/developer/stream-architecture.md) for the stable public contract.

## Licensing

polis is not under one licence. Which one covers a file depends on where it is:

| Path | Licence |
|---|---|
| `cli-go/pkg/signing/`, `cli-go/pkg/did/`, `cli-go/pkg/storage/` | Apache-2.0 (the `LICENSE` and `NOTICE` in each directory) |
| `sdk/packages/sdk/`, `sdk/packages/next/` (the npm packages) | Apache-2.0 (the `LICENSE` and `NOTICE` in each directory) |
| `docs/signet/spec/` | CC-BY-4.0 ([`NOTICE`](https://github.com/polis-sites/polis/blob/main/docs/signet/spec/NOTICE)) |
| `docs/spec/` | CC-BY-4.0 ([`NOTICE`](https://github.com/polis-sites/polis/blob/main/docs/spec/NOTICE)) |
| everything else | AGPL-3.0 (the `LICENSE` at the root) |

A source file under Apache-2.0 says so on its first line (`SPDX-License-Identifier: Apache-2.0`), except the SDK's generated and copied files
(`formats.d.ts`, `widget.js`, `social-core.js`), which their directory's `LICENSE` covers.

**Inbound = outbound, plus one grant.** A contribution is licensed under the licence of the files it
changes, and a new file takes the licence of the directory it is added to. You keep your copyright.
polis.pub runs a hosting service built on this code that is not published ([What polis.pub
runs](#what-polispub-runs)). So that it can keep running what you contribute, a pull request is accepted
on the understanding that vdibart may also use it under other terms; what you contribute stays available
to everyone here under the licence of the files it changes.

## Sign your work: the DCO

Every commit in a pull request must carry a `Signed-off-by:` line naming the commit's author, with the
same email address as the commit:

```
Signed-off-by: Your Name <you@example.com>
```

`git commit -s` adds it. To sign off commits already on a branch, run `git rebase --signoff main` and
force-push the branch.

The sign-off certifies the [Developer Certificate of Origin 1.1](https://developercertificate.org/):

> By making a contribution to this project, I certify that:
>
> (a) The contribution was created in whole or in part by me and I
>     have the right to submit it under the open source license
>     indicated in the file; or
>
> (b) The contribution is based upon previous work that, to the best
>     of my knowledge, is covered under an appropriate open source
>     license and I have the right under that license to submit that
>     work with modifications, whether created in whole or in part
>     by me, under the same open source license (unless I am
>     permitted to submit under a different license), as indicated
>     in the file; or
>
> (c) The contribution was provided directly to me by some other
>     person who certified (a), (b) or (c) and I have not modified
>     it.
>
> (d) I understand and agree that this project and the contribution
>     are public and that a record of the contribution (including all
>     personal information I submit with it, including my sign-off) is
>     maintained indefinitely and may be redistributed consistent with
>     this project or the open source license(s) involved.

A check on every pull request fails when a commit has no sign-off from its author. Merge commits are not checked.

## What polis.pub runs

polis.pub runs the code in this repository and also hosting code that is not published: the multi-tenant
hosted service (accounts, sign-up, sign-in mail) and its background actors. It also runs the Discovery Service at
ds.polis.pub, whose code is in [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service). Outside contributions are merged only into the published parts, which are the files in this
repository.

## Pull Request Process

1. Ensure tests pass for affected components, and that every commit is signed off
2. Update documentation if you've changed user-facing functionality
3. Describe notable changes in the pull request; the changelog is written at each release, so do not edit
   CHANGELOG.md
4. Keep PRs focused — one feature or fix per PR
5. Sign off every commit (`git commit -s`)

## Community Guidelines

- Be respectful and constructive in discussions
- Help others when you can

Thank you for contributing to polis!
