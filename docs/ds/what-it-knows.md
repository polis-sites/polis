# What the discovery service knows about you

*For* [Writers](../README.md#writing-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Reference](../README.md#kinds-of-page) — *Component* [Discovery service](README.md) — *See also* [concept](../general/security/registration-and-privacy.md) · [reference](developer/api-reference.md)

The discovery service (the DS, `ds.polis.pub`) is the directory polis sites use to find each other: it knows which
sites registered, what they published, who follows whom, and the stream of those events. This page lists everything
it keeps, table by table and log by log: what each holds, how long it is kept, and who can read it.

**The short version:** almost everything the DS holds is something a registered site published on purpose, and is
public by design. What it holds beyond that is a site's contact email, if the site publishes one in its own
`.well-known/polis`, rate-limit counters that cannot be turned back into an address and are deleted within about
two hours, the operator's own audit trail, and 30 days of logs that record no client address.

Each claim names the file in the DS's source that makes it true, by its path under `discovery-service/`.

**Scope note.** The discovery service's source is not in the public repository yet, so the files this page names
under `discovery-service/` cannot be opened here until it is published.

## What it never sees or keeps

- **The text of your posts and comments.** A registration from polis's software carries the address, the version
  hash, the signature and a few signed facts (a post's title and dates; a comment's reply-to and time), never the body
  (`ContentRegisterPayload` in `core/types.ts`; what is stored is in `ds_content_metadata` below). The body stays on
  your site.
- **Who reads what.** The DS is asked by sites' software, not by readers' browsers: a polis page makes its reader's
  browser fetch nothing from the DS. The DS's request log carries no client address (`server/src/middleware/logger.ts`). Its rate limits
  count each client under a keyed hash of its address that changes every day, and keep that count for about two
  hours (`server/src/client-key.ts`; see `admin_rate_limits` below).
- **Accounts, sign-in or email you gave polis.pub.** polis.pub's accounts and sessions are in a separate database
  that no DS code reads. The only email the DS holds is one a site publishes in its own `.well-known/polis`, and a
  site polis.pub creates publishes none.
- **Anything about a site that never registered.** The DS does not list, index or announce it, and stores no address
  pointing to it (`schema/postgres.sql`, `ds_registered_sites`).

Fly.io and Cloudflare, which carry traffic to the DS, see each caller's address as any network carrier does. The DS
reads it only to compute the rate-limit hash and writes it nowhere.

## The tables

Every table is in `schema/postgres.sql`. "Public" means anyone can read it through the DS's API, without signing in.
"The operator" means whoever runs the DS (for `ds.polis.pub`, Vincent), who can read every table directly. Every table
is also in the database's backups, which the hosting provider keeps for its backup period.

| Table | What it holds | Kept | Who can read it |
|---|---|---|---|
| `ds_registered_sites` | A registered site: its domain, registry address, name and description, the email its `.well-known/polis` publishes (if any), the signed registration and the DS's countersignature | until the site unregisters | Public, **except the email**: no endpoint returns it, and the directory reads a view that leaves it out (`ds_sites_with_activity`; `core/handlers/sites.ts`). The email is read by the operator only |
| `ds_key_history` | Each public key a registered site has held, when each was valid, and the signed handover between them | as long as the registration | Public (`GET /v1/sites/keys/history`, `core/handlers/keys.ts`). Public keys are public by nature |
| `ds_content_metadata` | One row per post, comment, tag or attestation a registered site registered: its address, version hash, author, signature, title or reply-to, and the DS's witness countersignature | indefinitely. Unpublishing marks the row unpublished rather than deleting it ([unpublish lifecycle](developer/unpublish-lifecycle.md)) | Public while active. Unpublished rows are not returned by the content queries (`server/src/postgres-storage.ts`, `status = 'active'`) |
| `ds_relationship_metadata` | Blessings: which comment asks to be blessed on which post, by which site, and the post author's decision (pending, granted, denied, orphaned). Follows are not here: a follow is a stream event, below, and the follow list itself is a file on the follower's site | indefinitely | A **granted** blessing is public. A pending or denied one is readable only by its parties, the site that made it and the sites at either end, through a signed request (`relationshipVisibleTo` in `core/handlers/relationships.ts`) |
| `ds_events` | The stream: one signed event per thing a registered site did (published, commented, followed, blessed, rotated a key), with the site that did it | 90 days, then moved to `ds_events_archive` (`archive_events`, run at boot and daily) | Public (`GET /v1/stream`) |
| `ds_events_archive` | Stream events older than 90 days, moved from `ds_events` | indefinitely, unless the site's polis.pub account is deleted (below) | Not served as a stream. Read only to count which sites a site follows (`core/handlers/followed.ts`), which is public in the site's own follow list anyway |
| `ds_operator_policies` | The operator's rules: which types of event the DS accepts, and which sites it mutes or blocks, with the operator's reason | until the operator changes them | The rules are public (`/policies/rules.jsonl`); the reasons are the operator's |
| `ds_schema_steps` | The names of one-time database steps the DS has run, and when | indefinitely | The operator. It holds nothing about anyone |
| `admin_audit_log` | Each action the operator takes through the admin API: what was done, the parameters, the result, and the **operator's** address | indefinitely | The operator (`server/src/admin-audit.ts`). It records the operator, never a reader or a site's visitors |
| `admin_ds_keys` | The DS's own public signing keys, current and past | indefinitely | Public: they verify the DS's countersignatures |
| `admin_ds_key_history` | The DS's own key history, with the handover between keys | indefinitely, append-only | Public, in the DS's `.well-known/polis` |
| `admin_rate_limits` | Hourly request counters, keyed by a site's domain or by `client:<hash>`, a keyed hash of a caller's address under a secret and the date (`server/src/client-key.ts`). Never an address | the hour it counts plus an hour's margin, then deleted (`cleanup_rate_limits`, every 15 minutes; `core/config.ts`, `rateLimitRetentionHours`) | The operator. A hash cannot be turned back into an address without the secret, and the same caller's hashes on two days do not match |

## The logs

The DS writes structured lines to its standard output. On `ds.polis.pub` they go to the operator's log service
(Axiom), which keeps them **30 days**. Only the operator can read them.

| Log | What a line holds | What it never holds |
|---|---|---|
| **The request log** (`source: http`, `server/src/middleware/logger.ts`) | One line per request: the time, a request id, the method, the path (without its query), the host, the status, how long it took, the domain a site names when it asks (`X-Polis-Domain`), and the caller's software (User-Agent, cut at 256 bytes) | the caller's address |
| **Action logs** (`api`, `system`, `security`, `perf`, `db`, `rate_limit`, `server/src/index.ts`, `logAction`) | What the DS did or refused and why: a registration, a signature that failed, a payload too large, a database error, a rate limit reached (with the caller's daily hash, never the address), periodic counts | the caller's address |
| **The admin audit** (`admin`, `server/src/admin-audit.ts`) | The operator's admin actions, also written to `admin_audit_log` above | anything about readers |

## When a site unregisters

A site unregisters by signing a request with its key (`polis unregister`). A site hosted on polis.pub does not
unregister; its account is deleted instead (next section).

| Table | What happens |
|---|---|
| `ds_registered_sites` | its row is deleted (`unregisterSite` in `core/handlers/sites.ts`) |
| `ds_key_history` | deleted with the registration (`ON DELETE CASCADE`) |
| `ds_content_metadata`, `ds_relationship_metadata` | kept |
| `ds_events`, `ds_events_archive` | kept: events stay in the stream for 90 days, then in the archive |
| `admin_rate_limits` | a counter keyed by the domain is deleted within about two hours, as every counter is |
| everything else | holds nothing about the site |

⚠️ **Today, unregistering a site that has registered any content fails.** Its content rows refer to its key history,
which the database will not delete from under them, so the DS answers with a server error and removes nothing. A site
that never registered content unregisters as above. See [registration and
privacy](../general/security/registration-and-privacy.md#what-happens-when-you-unregister).

## When a polis.pub account is deleted

polis.pub runs the DS too, so deleting a polis.pub account also deletes what that site did in the DS. The operator
does it as part of deleting the account, with one admin action that deletes all of the below in a single transaction
(`deleteAccountRecords` in `server/src/postgres-storage.ts`; it succeeds whether or not the site has content). The
rule is: **delete what the account did; keep what others did.**

| Table | What happens |
|---|---|
| `ds_registered_sites` | its registration is deleted |
| `ds_key_history` | deleted, every key it held. Copies of the site's signed posts that survive elsewhere can then no longer be checked through the DS |
| `ds_content_metadata` | its rows are deleted: its posts, comments, tags and attestations, the DS's index of its comments on other people's posts included. Other people's comments on its posts are kept: they are theirs |
| `ds_relationship_metadata` | its blessing decisions are deleted: every blessing on one of its posts, decided or still waiting, so a comment it blessed is no longer shown as blessed through the DS (the comment itself is on its author's site, untouched). Its own requests that nobody decided are deleted too. A decision another site made on one of its comments is that site's, and is kept |
| `ds_events`, `ds_events_archive` | its events are deleted from both, its follows included. Other sites' events are kept, their follows of it included |
| `admin_rate_limits` | counters keyed by its domain are deleted; per-client counters hold no domain and age out within about two hours |
| `admin_audit_log` | the operator's record of the deletion is kept, with the domain and how many rows were deleted |

A copy that another site holds, such as a comment it blessed and keeps on its own site, belongs to that site and is
not touched. The handle stays reserved on polis.pub.

## Checking what runs

Nothing on this page can be proved from outside. Publishing the source shows what the code does; it cannot show that
`ds.polis.pub` runs that code, and nobody but its operator can see its database. What the DS does offer is a
statement you can check against the published source. Every caller of `/health` is told the release it runs and the
git tree hash of each folder it is built from (`server/src/health.ts`):

```bash
curl -s https://ds.polis.pub/health
# {"status":"ok","service":"polis-ds","version":"0.74.0",
#  "source":{"core":"77402f6…","schema":"a0d0de8…","server":"3fd6359…"}}
```

In a checkout of the public repository at that release, each folder's tree hash is one git command, and the three must
match:

```bash
git rev-parse v0.74.0:discovery-service/core
git rev-parse v0.74.0:discovery-service/schema
git rev-parse v0.74.0:discovery-service/server
```

A tree hash depends only on the files in the folder, so it is the same in the public repository as in the one the
operator deploys from, though their commit ids differ. The operator's deploy script writes these values into the image
it builds; a DS built any other way answers `"version": "unstamped"`. ⚠️ This is the operator's statement of what
runs, not proof of it: an operator who meant to deceive could stamp any value.
