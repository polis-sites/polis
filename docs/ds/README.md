# Discovery Service

The Discovery Service (DS) is the coordination layer for the polis decentralized network. Individual polis sites are fully independent — they own their content and serve it from their own domains. The DS enables interaction between sites.

It stores metadata about content and activity, checks signatures, and [witnesses](../general/plain-answers.md#can-a-posts-date-be-trusted)
events. It does not gate access to anyone's content, and it does not store the text of posts or comments, private keys,
or direct messages. Everything it stores about a site and its content has already been made public by the site's
author.

**What it keeps about you, table by table and log by log, and for how long:** [What the Discovery Service knows
about you](what-it-knows.md).

**You don't need to run one.** A site uses the one at `ds.polis.pub`, or none at all. These pages are for a developer
reading its API, and a reviewer checking what it may and may not do; it never decides a blessing or acts for a site.

## What It Does

1. **Sites register** with the DS, publishing their public key and domain
2. **Content is indexed** — posts and comments are registered with metadata
3. **Relationships are managed** — blessings (comment approval), following
4. **Events are streamed** — real-time notifications of network activity

Sites can operate without a DS: they publish, follow, verify and read the sites they follow on their own. Comments reaching a post's author, the blessing queue, comment counts and activity need one for now, until comments can travel without one; the network-wide views and witnessing need one by nature. The full list is [What works without a Discovery Service](../general/concepts/without-a-discovery-service.md).

## Architecture

The code is in its own repository, [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service), published so anyone can see
what the service does with their data. Its [architecture page](https://github.com/polis-sites/discovery-service/blob/main/docs/ARCHITECTURE.md)
says how a request is handled and where each part lives.

### Data Model

| Table | Purpose |
|-------|---------|
| `ds_registered_sites` | Site registry (domain, registry URL, owner signature, service attestation) |
| `ds_key_history` | Per-domain Ed25519 key rotation history |
| `ds_content_metadata` | Content index (posts, comments with URL, version, witness countersignature) |
| `ds_relationship_metadata` | Blessings and their status (a follow is a stream event in `ds_events`, not a row here) |
| `ds_events` | Event stream (ordered, typed events with cursors) |
| `ds_events_archive` | Events moved out of `ds_events` after the retention window (90 days by default) |
| `ds_operator_policies` | Operator policy rules (allow/deny, replaces the legacy `admin_blocked_*` tables) |
| `ds_write_pause` | One row while the operator has writes paused, none otherwise |
| `admin_audit_log` | Audit trail of operator admin actions |
| `admin_ds_keys` | This service's own signing keys, current and past, for verifying old attestations |
| `admin_rate_limits` | Rate-limit counters, per domain and per client (under a salted hash of the address, never the address), kept two hours |

A view, `ds_sites_with_activity`, backs `GET /v1/sites/list`.

## Quick Start

Sites use the one running DS, `ds.polis.pub`, through its [REST API](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md). Its code is
published to be read, and is **not packaged for others to run yet**: [Deployment](https://github.com/polis-sites/discovery-service/blob/main/docs/admin/deployment.md) says what a
deployment consists of, and how to start one on your own machine to look at. Anyone may implement the API; no second
implementation exists yet. What works with no DS at all is in
[What works without a Discovery Service](../general/concepts/without-a-discovery-service.md).

## Documentation

| Document | Audience | Description |
|----------|----------|-------------|
| [what-it-knows.md](what-it-knows.md) | Everyone | What the DS keeps, how long, who can read it, and how to check what runs |
| [Deployment](https://github.com/polis-sites/discovery-service/blob/main/docs/admin/deployment.md) | Operators | What a deployment consists of, and how to verify one |
| [Configuration](https://github.com/polis-sites/discovery-service/blob/main/docs/admin/configuration.md) | Operators | The admin API's operator-policy model, and every setting |
| [API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md) | Developers | Complete REST API reference (30+ endpoints) |
| [PQL over JSON](https://github.com/polis-sites/discovery-service/blob/main/docs/pql-json-api.md) | Developers | `GET /pql/<sentence>` — the PQL query endpoint as JSON |
| [developer/stream-architecture.md](developer/stream-architecture.md) | Developers | Event stream design, projections, security layers |
| [developer/unpublish-lifecycle.md](developer/unpublish-lifecycle.md) | Developers | What unpublishing does to content and blessings |

## See Also

- [docs/general/concepts/content-system.md](../general/concepts/content-system.md) — Events and content types
- [docs/general/security/security-model.md](../general/security/security-model.md) — Auth model, signature verification
