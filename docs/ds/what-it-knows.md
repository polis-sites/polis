# What the discovery service knows about you

*For* [Writers](../README.md#writing-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Reference](../README.md#kinds-of-page) — *Component* [Discovery service](README.md) — *See also* [concept](../general/security/registration-and-privacy.md) · [reference](developer/api-reference.md)

The discovery service (the DS, `ds.polis.pub`) is the directory polis sites use to find each other: it knows which
sites registered, what they published, who follows whom, and the stream of those events. This page lists everything
it keeps, table by table and log by log: what each holds, how long it is kept, and who can read it.

**The short version:** almost everything the DS holds is something a registered site published on purpose, and is
public by design. What it holds beyond that is a site's contact email, if the site publishes one in its own
`.well-known/polis`, rate-limit counters kept under a scrambled form of the caller's address and deleted within about
two hours, the operator's own audit trail (which records the operator's address), and 30 days of logs that record
no other caller's address.

Each claim names the file in the DS's source that makes it true, by its path in the DS's own repository,
[polis-sites/discovery-service](https://github.com/polis-sites/discovery-service), so you can open it and check.

## What it never sees or keeps

- **The text of your posts and comments.** A registration from polis's software carries the address, the version
  hash, the signature and a few signed facts (a post's title and dates; a comment's reply-to and time), never the body
  (`ContentRegisterPayload` in [`core/types.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/types.ts); what is stored is in `ds_content_metadata` below). The body stays on
  your site. The DS does not read what software puts in those signed facts, only how large they are (4 KB for a
  registration, 8 KB for an event), so other software could put text there, and it would be kept and shown like the rest.
- **What your readers read.** The DS is asked by sites' software, not by readers' browsers: a polis page makes its
  reader's browser fetch nothing from the DS. When a site asks and signs its request, or names itself, the request log
  records which site asked for which address, and when. It carries no client address ([`server/src/middleware/logger.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/middleware/logger.ts)). Its rate limits
  count each client (an IPv4 address, or an IPv6 address's /64 block) under a keyed hash that changes every day, and
  keep that count for about two hours ([`server/src/client-key.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/client-key.ts); see `admin_rate_limits` below).
- **Accounts, sign-in or email you gave polis.pub.** polis.pub's accounts and sessions are in a separate database
  that no DS code reads. The only email the DS holds is one a site publishes in its own `.well-known/polis`, and a
  site polis.pub creates publishes none.
- **A record of a site that never registered.** The DS does not list, index or announce it, keeps no row for it, and asks
  it nothing on its own account; checking a request that names it means reading its `.well-known/polis` once ([`schema/postgres.sql`](https://github.com/polis-sites/discovery-service/blob/main/schema/postgres.sql), `ds_registered_sites`). ⚠️ Its **address** can appear
  inside what registered sites publish: someone who follows it, comments on it, tags it or makes a statement about it
  names it, and that act is kept as theirs. An operator's rule can name one too.

Fly.io and Cloudflare, which carry traffic to the DS, see each caller's address as any network carrier does. The DS
reads it only to compute the rate-limit hash and writes it nowhere. The one exception is the operator, whose own
address is recorded with each admin action.

## The tables

Every table is in [`schema/postgres.sql`](https://github.com/polis-sites/discovery-service/blob/main/schema/postgres.sql). "Public" means anyone can read it through the DS's API, without signing in.
"The operator" means whoever runs the DS (for `ds.polis.pub`, Vincent), who can read every table directly. Every table
is also in the database's backups, which the hosting provider keeps for its backup period. Every row also has the DS's
own bookkeeping, not repeated below: a row number, when it was made and last changed, and on signed rows which key
signed it, when, and when the DS countersigned.

| Table | What it holds | Kept | Who can read it |
|---|---|---|---|
| `ds_registered_sites` | A registered site: its domain, registry address, the name and email its own `.well-known/polis` publishes (if any), the signed registration (its signed fields and signature, nothing else sent with it) and the DS's countersignature. A site that registered before this was so may also have a description, or a name it sent itself | until the site unregisters | Public, **except the email**: no endpoint returns it, and the directory reads a view that leaves it out and adds when the site was last active, how many posts it has and the title, address and date of the latest (`ds_sites_with_activity`; [`core/handlers/sites.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/sites.ts)). The email is read by the operator only |
| `ds_key_history` | Each public key a registered site has held, when each was valid, and the signed handover between them | indefinitely, after the site unregisters too: its published content can only be checked with the key that signed it. Deleted with a polis.pub account (below) | Public (`GET /v1/sites/keys/history`, [`core/handlers/keys.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/keys.ts)). Public keys are public by nature |
| `ds_content_metadata` | One row per post, comment, tag or attestation a registered site registered: its address, version hash, the site, the author name it signed (its domain, or the email its own `.well-known/polis` publishes), signature, the signed facts (title and dates; what a comment replies to; what a tag or statement names; an older address of a moved post), and the DS's witness countersignature | indefinitely. Unpublishing marks the row unpublished rather than deleting it ([unpublish lifecycle](developer/unpublish-lifecycle.md)) | Public while active, except two things only the site itself is shown: the signature, and an author that is an email, for which everyone else sees the site's domain (`publicRecord` in [`core/handlers/content.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/content.ts)). Unpublished rows are not returned by the content queries ([`server/src/postgres-storage.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/postgres-storage.ts), `status = 'active'`) |
| `ds_relationship_metadata` | Blessings: which comment asks to be blessed on which post, by which site, and the post author's decision (pending, granted, denied, orphaned) with its signature. When a post is unpublished the DS itself marks its undecided requests denied and its granted ones orphaned; when a comment is unpublished, its request goes back to pending, whatever was decided. Follows are not here: a follow is a stream event, below, and the follow list itself is a file on the follower's site | indefinitely | A **granted** blessing is public, and so is the fact that one was asked: the request is an event in the stream. Whether it is still waiting or was denied is readable only by its parties, the site that made it and the sites at either end, through a signed request (`relationshipVisibleTo` in [`core/handlers/relationships.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/relationships.ts)) |
| `ds_events` | The stream: what registered sites did (published, commented, asked for a blessing, followed, blessed, rotated a key), with the site that did it, who signed, any agent that acted, and the details: addresses, titles, whom it concerns | 90 days, then moved to `ds_events_archive` (`archive_events`, run at boot and daily) | Public (`GET /v1/stream`), except denials, which only the sites concerned are shown, and most registrations' signatures |
| `ds_events_archive` | Stream events older than 90 days, moved from `ds_events` | indefinitely, unless the site's polis.pub account is deleted (below) | Not served as a stream. Read to list which sites a site follows ([`core/handlers/followed.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/followed.ts)), which is public in the site's own follow list anyway, and to recognise an event or a registration sent a second time |
| `ds_operator_policies` | The operator's rules: which types of event the DS accepts, and which sites, or domains with all their subdomains, it mutes or blocks, with the operator's reason | until the operator changes them | The rules are public (`/policies/rules.jsonl`); the reasons are the operator's |
| `ds_write_pause` | One row while the operator has paused writes (every write is then refused, and reads still work): the reason and since when. Empty otherwise | until the operator resumes writes | The operator. That writes are paused is told to anyone whose write is refused; the reason is not |
| `ds_schema_steps` | The names of one-time database steps the DS has run, and when | indefinitely | The operator. It holds nothing about anyone |
| `admin_audit_log` | Each change the operator makes through the admin API: what was done, the parameters, the result, and the **operator's** address. Also each request that presented a **wrong operator key**: when, which path, and the caller's daily hash, never the address or the key ([`server/src/operator-key.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/operator-key.ts)) | indefinitely | The operator ([`server/src/admin-audit.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/admin-audit.ts)). It never records a reader or a site's visitors |
| `admin_ds_keys` | The DS's own public signing keys, current and past | indefinitely | Public: they verify the DS's countersignatures |
| `admin_ds_key_history` | The DS's own key history, with the handover between keys | indefinitely, append-only | Public, in the DS's `.well-known/polis` |
| `admin_rate_limits` | Hourly request counters, keyed by a site's domain or by `client:<hash>`, with the kind of request counted. The hash is a keyed hash of a caller's address under a secret and the date ([`server/src/client-key.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/client-key.ts)). Never an address | the hour it counts plus an hour's margin, then deleted (`cleanup_rate_limits`, every 15 minutes; [`core/config.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/config.ts), `rateLimitRetentionHours`) | The operator. A hash cannot be turned back into an address without the secret; the operator, who holds the secret, could find an address by trying every one. The secret is never logged or stored in the database, and the same caller's hashes on two days do not match |

## The logs

The DS writes structured lines to its standard output. On `ds.polis.pub` they go to the operator's log service
(Axiom), which keeps them **30 days**. Only the operator can read them.

| Log | What a line holds | What it never holds |
|---|---|---|
| **The request log** (`source: http`, [`server/src/middleware/logger.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/middleware/logger.ts)) | One line per request (the hosting provider's own health checks and browsers' preflight requests left out): the time, a request id, the method, the path (without its query; a [PQL](../general/reference/pql.md) question is part of its path), the host, the status, how long it took, the domain a site names when it asks (`X-Polis-Domain`), and the caller's software (User-Agent, cut at 256 bytes) | the caller's address |
| **Action logs** (`api`, `auth`, `stream`, `wake`, `system`, `security`, `perf`, `db`, `rate_limit`, [`server/src/index.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/index.ts), `logAction`) | What the DS did or refused and why, with the sites, addresses and titles concerned: a registration, a blessing granted or denied (both addresses), a follow list read, an event refused under the operator's rules and the operator's reason, an agent's act, a site woken, a signature that failed, a payload too large, a database error, a rate limit reached or a wrong operator key (with the caller's daily hash, never the address), why a site's key could not be read, periodic counts | the caller's address |
| **The admin audit** (`admin`, [`server/src/admin-audit.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/admin-audit.ts)) | The operator's admin changes, with the operator's address, also written to `admin_audit_log` above | anything about readers |

## When a site unregisters

A site unregisters by signing a request with its key (`polis unregister`). A site hosted on polis.pub does not
unregister; its account is deleted instead (next section).

| Table | What happens |
|---|---|
| `ds_registered_sites` | its row is deleted, the email with it (`unregisterSite` in [`core/handlers/sites.ts`](https://github.com/polis-sites/discovery-service/blob/main/core/handlers/sites.ts)). The site leaves the directory and can publish nothing more. Its key can still unpublish what it published and decide the blessings asked on it |
| `ds_key_history` | kept: the public keys its content was signed with, so that content can still be checked |
| `ds_content_metadata`, `ds_relationship_metadata` | kept |
| `ds_events`, `ds_events_archive` | kept: events stay in the stream for 90 days, then in the archive |
| `admin_rate_limits` | a counter keyed by the domain is deleted within about two hours, as every counter is |
| `ds_operator_policies`, `admin_audit_log`, the logs, backups | kept for their own periods above, if they name the site |

To take a post or comment out of the DS's content answers, unpublish it, before or after unregistering. Its row is then
marked unpublished, not deleted, and the event that announced it stays in the public stream for up to 90 days. A site
that is not hosted on polis.pub has no way yet to have its records deleted outright. See [registration and
privacy](../general/security/registration-and-privacy.md#what-happens-when-you-unregister).

## When a polis.pub account is deleted

polis.pub runs the DS too, so deleting a polis.pub account also deletes what that site did in the DS. The operator
does it as part of deleting the account, with one admin action that deletes all of the below in a single transaction
(`deleteAccountRecords` in [`server/src/postgres-storage.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/postgres-storage.ts); it succeeds whether or not the site has content). The
rule is: **delete what the account did; keep what others did.**

| Table | What happens |
|---|---|
| `ds_registered_sites` | its registration is deleted |
| `ds_key_history` | deleted, every key it held. Copies of the site's signed posts that survive elsewhere can then no longer be checked through the DS |
| `ds_content_metadata` | its rows are deleted: its posts, comments, tags and attestations, the DS's index of its comments on other people's posts included. Other people's comments on its posts are kept: they are theirs |
| `ds_relationship_metadata` | its blessing decisions are deleted: every blessing on one of its posts, decided or still waiting, so a comment it blessed is no longer shown as blessed through the DS (the comment itself is on its author's site, untouched). Its own requests that nobody decided are deleted too. A decision another site made on one of its comments is that site's, and is kept, unless that post was since unpublished |
| `ds_events`, `ds_events_archive` | its events are deleted from both, its follows included. Other sites' events are kept, their follows of it included |
| `admin_rate_limits` | counters keyed by its domain are deleted; per-client counters hold no domain and age out within about two hours |
| `ds_operator_policies` | a rule the operator made about the site is the operator's, and is kept |
| `admin_audit_log` | the operator's record of the deletion is kept, with the domain and how many rows were deleted |
| the logs, backups | kept for their own periods above |

A copy that another site holds, such as a comment it blessed and keeps on its own site, belongs to that site and is
not touched. The handle stays reserved on polis.pub.

## Checking what runs

**Corrected on 2026-12-22**, when every statement here was checked against the code again. Three were made true by changing
the code: a site's email could be set by whoever sent its registration; the whole request was stored, not only its
signed part; and a post's author, which can be the email a site publishes, was shown to anyone. Rows from before the
first two changes keep what they held. One was wrong and is changed above: the DS can hold the address of a site that never registered, inside
what others publish. The archive's second use and where the source lives were also brought up to date.

Nothing on this page can be proved from outside. Publishing the source shows what the code does; it cannot show that
`ds.polis.pub` runs that code, and nobody but its operator can see its database. What the DS does offer is a
statement you can check against the published source. Every caller of `/health` is told the release it runs and the
git tree hash of each folder it is built from ([`server/src/health.ts`](https://github.com/polis-sites/discovery-service/blob/main/server/src/health.ts)):

```bash
curl -s https://ds.polis.pub/health
# {"status":"ok","service":"polis-ds","version":"1.0.0",
#  "source":{"core":"df91213…","schema":"edcaaca…","server":"e1a96af…"}}
```

Each folder's tree hash is one git command in a checkout of [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service), and the
three must match at the tag of the version that is running:

```bash
git rev-parse v<version>:core
git rev-parse v<version>:schema
git rev-parse v<version>:server
```

A tree hash depends only on the files in the folder, so it is the same in any repository holding the same
files, whatever the commit ids. The operator's deploy script writes these values into the image
it builds; a DS built any other way answers `"version": "unstamped"`. ⚠️ This is the operator's statement of what
runs, not proof of it: an operator who meant to deceive could stamp any value.
