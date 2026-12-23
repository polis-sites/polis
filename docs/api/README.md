# The site's API

**A site has one API: the operations under `/v1/`.** Each site describes its own at `/v1/openapi.json`
(OpenAPI 3.1, generated from the operations themselves, never written by hand), and every caller runs the
same operations: the owner's own app, an agent over MCP (whose tools are generated from that description),
a script with a token, and the `polis` CLI, which runs them in process on a local site with no server.

⚠️ `/v1` is a **preview**: an operation's shape may still change, and what that promises is stated once, in
[The API describes itself](developer/reference.md#the-api-describes-itself).

## Your first app

Read, make a token, write. Each command below was run as written. They use a site on your own machine, so nothing
you do reaches anyone; on a site hosted elsewhere, use its address in place of `http://localhost:8765`.

**A site to call.** With `polis` [installed](../general/guides/get-started.md#install-polis), make a site and give it an
address. An address
is needed even locally: a site with none can't tell whose posts a query means.

```bash
mkdir my-site && cd my-site
polis init --site-title "My site" --author "Me" --license none
echo "POLIS_BASE_URL=http://localhost:8765" >> .env
DISCOVERY_SERVICE_URL=none polis serve --port 8765      # leave it running; open a second terminal in my-site
```

`DISCOVERY_SERVICE_URL=none` keeps the site off the network while you try things.

**Read.** Reads of published content need no credential:

```bash
curl http://localhost:8765/v1/content/post
curl "http://localhost:8765/v1/query?pql=all+posts+by+date"
```

The second is a query in PQL, polis's query language ([PQL](../general/reference/pql.md)).

**Make a token.** Writing needs a token the site's owner makes. On your own machine, in the site's folder, while
`polis serve` runs:

```bash
curl -X POST http://localhost:8765/v1/agents/tokens \
  -H "X-Polis-Launch-Secret: $(cat .polis/serve/launch-secret)" \
  -H "Content-Type: application/json" \
  -d '{"name": "my-script", "scopes": ["full"]}'
```

The answer's `token` is shown this once; keep it. On polis.pub, make one in the owner app instead: *enhance* ›
*Agents* › *Tokens* › *Make a token*. No token can make another.

**Write.** Publish a signed post:

```bash
KEY="polis_..."     # the token from the step before
curl -X POST http://localhost:8765/v1/content/post \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -d '{"markdown": "# Hello World\n\nMy first API post."}'
```

The answer names the signed file (`path`) and its address (`url`): the signed markdown, not the page rendered from it
(that is under `/posts/`). Run the two reads again and it is there.

**See everything it can do.** The description lists every operation, with its input, its answer and what it needs:

```bash
curl http://localhost:8765/v1/openapi.json
```

## Where to go next

| You want to | Read |
|---|---|
| Build a website that shows a polis site your own way | the [JavaScript SDK](../../sdk/packages/sdk/README.md), and its [Next.js package](../../sdk/packages/next/README.md) |
| Look up an operation: its paths, tokens and scopes, errors, limits | [developer/reference.md](developer/reference.md) |
| Connect an AI agent | [developer/mcp.md](developer/mcp.md) |
| Ask a query over HTTP | [PQL](../general/reference/pql.md) for the language; [the PQL JSON API](https://github.com/polis-sites/discovery-service/blob/main/docs/pql-json-api.md) for the addresses |
| Check a site from anywhere, as JSON | [developer/validate.md](developer/validate.md) |
| Know what is outside `/v1`, and why | [developer/site-api.md](developer/site-api.md) |

For contributors: [developer/dispatch-engine.md](developer/dispatch-engine.md), how the engine behind the content
operations works and how an operation is added.

## Scope

Content (posts, comments, follows, tags, direct messages, drafts), the site's settings and facts (its name,
avatar, about, theme and design tokens, policy, terms), its agents (tokens, connections, Rosie), its
messages key, what the owner has seen, the event log, webhooks, the websites that show the site
(projections), and reads of anything through the query operation (PQL).

**What is deliberately outside `/v1`**, each for a reason: getting signed in (a caller cannot need a
credential to obtain one), polis.pub's account and export (the operator's, not the site's), the capability
descriptor (read before a caller knows the API), site-to-site calls (the discovery service waking a site, a
message delivered by another site), and the embeddable widget (polis.pub's own service). All of these are listed in
[developer/site-api.md](developer/site-api.md).

## See Also

- [docs/general/concepts/content-system.md](../general/concepts/content-system.md) — Content types, bundles, and events
- [discovery-service/docs/api-reference.md](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) — Discovery service API (separate from the site's API)
