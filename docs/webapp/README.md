# Webapp

**The webapp is the site's server.** It serves the public site, the owner app at `/_/` (where you write and look after
your site in a browser: [the polis app](user/user-manual.md)), and the site's one API, `/v1`, with MCP for agents. You
run it as `polis serve` to use the owner app on your own computer or a server of your own;
on polis.pub it runs for you. A site on a static host doesn't need it to be read, only to be worked on.

It is written in Go and imports its logic from the CLI's packages (`cli-go/pkg/`), never the reverse, and never shells
out to a CLI. polis.pub's hosted service is built on it; that service's own code is not in the public repository.
Building and testing it: [contributing, *Webapp*](../general/contributing.md#webapp-webapp), then
[development](developer/development.md).

## Documentation

| Document | Audience | Description |
|----------|----------|-------------|
| [user/user-manual.md](user/user-manual.md) | Users | The polis app: writing and looking after your site in a browser |
| [developer/development.md](developer/development.md) | Developers | Handler patterns, testing, frontend architecture |
| [developer/feed-architecture.md](developer/feed-architecture.md) | Developers | The local feed cache: scopes, retention, sync |
| [designer/brand.md](designer/brand.md) | Designers | The wordmark and the voice, wherever polis speaks as itself |
| [designer/style-guide.md](designer/style-guide.md) | Designers · Developers · agents | ⭐ The v5 style guide: the rules every v5 page follows (tokens, the frame, cards, alignment, words, small screens) |

## See Also

- [webapp/README.md](../../webapp/README.md) — Full webapp architecture and API endpoints
- [Development guide](developer/development.md) — drift detection rules, handler patterns, build commands
- [docs/api/](../api/README.md) — the site's API, `/v1`, and MCP
