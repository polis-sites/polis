# CLI

**`polis` is the command line for a polis site.** It makes a site, publishes signed posts, comments, blesses, follows,
renders the pages and deploys them, from a terminal. You need it to run a site on your own computer or host, or to
script one; on polis.pub you don't, because the owner app does the same in a browser.

**Install it and make a first site:** [*Installation*](user/command-reference.md#installation) and
[*Quick Start*](user/command-reference.md#quick-start) in the command reference. Run `polis init` in a folder of its
own: it writes a site, with its private key, into the current directory.

There are two implementations of the same file formats. The **Go CLI** (`cli-go/`) is the one releases ship and the
one to use. The **bash CLI** (`cli-bash/polis`, one script) is a maintained subset of it; where they differ is
[implementation parity](implementation-parity.md).

Three binaries are built from the same version: `polis-full` (the CLI with `polis serve`, which the one-line install puts
in place as `polis`), the CLI alone, and `polis-server` (the server alone). Building them from source: [contributing, *Go CLI*](../general/contributing.md#go-cli-cli-go).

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
