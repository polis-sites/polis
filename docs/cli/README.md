# CLI

The polis CLI is the primary tool for managing a polis site from the command line. It handles publishing, commenting, blessing, following, rendering, and discovery service operations.

## Architecture

polis has two CLI implementations sharing the same **data formats**. They do not share a
**feature set**: the Go CLI leads, and the bash CLI is a maintained subset of the Go CLI. See
[implementation-parity.md](implementation-parity.md) for the command matrix, the behavioural
divergences within shared commands, and the policy.

| Implementation | Language | Status | Version |
|---------------|----------|--------|---------|
| **Go CLI** (`cli-go/`) | Go | Active development | `cli-go/version.txt` |
| **Bash CLI** (`cli-bash/`) | Bash | A maintained subset of the Go CLI (release version tracks it) | Inline `VERSION=` in `cli-bash/polis` |

The Go CLI owns all core packages in `cli-go/pkg/`. The webapp imports from these packages — the CLI is the source of truth for business logic.

```
cli-go/pkg/           (core logic — owns all packages)
    ↑
    imports from
    |
webapp/               (web UI — consumer, never the reverse)
```

## Three Build Targets

| Target | Binary | Contents | Size |
|--------|--------|----------|------|
| CLI-only | `polis` | CLI commands, no HTTP server | ~21 MB |
| Webapp-only | `polis-server` | HTTP server + web UI | ~27 MB |
| Bundled | `polis-full` | CLI + `serve` command | ~29 MB |

## Quick Start

To use polis, install a release and make a first site: [command reference, *Installation*](user/command-reference.md#installation)
and [*Quick Start*](user/command-reference.md#quick-start).

To build the CLI from source:

```bash
cd cli-go
VERSION=$(cat version.txt)
go build -ldflags "-X main.Version=$VERSION" -o polis ./cmd/polis
go test ./...
```

Run `polis init` in a folder of its own, never in the source checkout: it writes a site, with its private key, into the
current directory.

## Documentation

| Document | Audience | Description |
|----------|----------|-------------|
| [user/command-reference.md](user/command-reference.md) | Users | Complete CLI command reference |
| [user/json-mode.md](user/json-mode.md) | Users | Machine-readable `--json` output format |
| [user/policies.md](user/policies.md) | Users | Inbound policy — who may comment on your posts and what gets blessed |
| [user/templating.md](user/templating.md) | Users | Template syntax, variables and snippets |
| [implementation-parity.md](implementation-parity.md) | Users, Developers | Go and bash command matrix and behavioural divergences |
| [developer/packages.md](developer/packages.md) | Developers | Package structure, import rules, version propagation |

## See Also

- [cli-go/README.md](../../cli-go/README.md) — Go CLI build instructions and library usage
- [`cli-bash/polis`](../../cli-bash/polis) — Bash CLI (a maintained subset of the Go CLI)
- [docs/general/concepts/content-system.md](../general/concepts/content-system.md) — Content types and filesystem layout
