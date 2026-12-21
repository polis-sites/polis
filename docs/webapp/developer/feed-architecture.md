# Feed Architecture

*For* [Contributors](../../README.md#contributing-to-polis) — *Kind* [Reference](../../README.md#kinds-of-page) — *Component* [Webapp](../README.md) — *Code* [`cli-go/pkg/feed`](../../../cli-go/pkg/feed) — *See also* [reference](../../general/reference/pql.md)

The feed is **local-first**: a site's server copies what the people it follows publish, from the discovery service's
event stream, into JSONL files on its own disk. Reads filter that cache locally, with no discovery-service call, and the
owner app shows the result. The app's lists are PQL sentences fetched through `/v1/query`, which runs the site's own
`/pql/` handler.

## Data Flow

```
DS stream (/v1/stream/unified)
  ↓ runUnifiedSync: one cursor, one call; events fanned out to handlers by type
FeedHandler.Process() — event → item conversion, self-event filter
  ↓
CacheManager.MergeItems() — dedup, sort, per-type prune
  ↓
state/pub.polis.feed.jsonl (the network cache)
  ↓ GET /pql/<sentence> (or /v1/query?pql=…) → the stream-items pipeline (handlers_stream.go): scope, type, time and read filters, pagination
the owner app's sections (gather.js, write.js), through /v1/query (api.js)
```

`FeedHandler` does not evaluate policy: policy governs network engagement (DM acceptance, blessing decisions), not what
the feed displays.

## The sync

`runUnifiedSync()` (`webapp/internal/server/sync.go`) makes one call to the discovery service,
`/v1/stream/unified?since=<cursor>&involved=<my-domain>&actor=<followed-domains>`: every event involving this site
(as target or source), plus every event from the sites it follows, after one cursor (`pub.polis.sync`). The response
carries the cursor of its last event, which the next call passes as `since`.

**When it runs.** No timer syncs. It runs once at start; whenever it is asked (`TriggerSync`: after a write, or when
the discovery service wakes the site for an event about it); and when the owner reads their network and the last sync
is more than two minutes old (`syncIfStale`, called from the stream-items pipeline, which the owner app, an agent over
`/v1/query` and MCP all read through). The read that asks never waits: it answers from the cache as it is, and the next
read sees what the sync found. The server's 30-second ticker only prunes logs.

**The handlers.** Each declares `EventTypes()` and `Process(events)`, and each event goes only to the handlers that
asked for its type:

| Handler | Does |
|---|---|
| `feedSyncHandler` | wraps `cli-go/pkg/feed`'s `FeedHandler`: post, comment and follow events → feed items |
| `followSyncHandler` | reconciles the local follower set with follow events (`cli-go/pkg/following`) |
| `commentStatusSyncHandler` | reconciles the status of comments this site sent: pending, blessed, denied |
| `blessingSyncHandler` | reconciles blessing state (`cli-go/pkg/blessing`) |

Each cycle logs `pub.polis.sync.start` (`sync_id`, `cursor`, `handler_count`) and `pub.polis.sync.complete`
(`cursor_before`, `cursor_after`, `events_processed`, `duration_ms`); the `sync_id` is sent as `X-Request-Id` on the
cycle's discovery-service calls. (`new_notifications` in the second is always 0: no notifications handler is
registered.)

**Where it keeps things** (`cli-go/pkg/stream/store.go`): `.polis/ds/<discovery-service-domain>/pub.polis.core/`, split
in two. `config/` holds what the owner set (feed settings) and survives a reset; `state/` is computed from events
(followers, blessings, cursors in `cursors.json`, the feed cache). Deleting `state/` is safe: the next sync rebuilds it,
from cursor 0.

## Scopes

| Scope | How it is read |
|---|---|
| `my network` (`network`) | the network cache, filtered to followed sites |
| `all polis` | **not the cache**: the discovery service's content registry and event stream, newest first (`pql_all_polis.go`). A search unions the network cache with the discovery service's title search |
| `followers`, `me` | runtime filters over the network cache (`FilterOptions.AuthorDomains`, from `feedFilterForScope()`) |

The owner's own posts and comments are read from disk, not the cache: the sync skips self-authored events. Only the
network cache is a file; a scope that is a subset of it is a filter at read time, so a new filter needs no new file.
Runtime filtering over ~500 cached items is sub-millisecond.

## Comment counts

A post from another site shows how many comments it has, though this site holds none of them. The stream-items
pipeline asks the discovery service for the whole page's counts in one batched call (up to 50 addresses,
`streamCountBatchMax`, matching the discovery service's `COMMENT_COUNTS_MAX_URLS`), synchronously, so a post's count is
the same every time it is shown (`populateCrossTenantCommentCounts`, `handlers_stream.go`). Only a page of more than
50 items spills past that, into a background fill.

## Content Types

Feed items have a `type` field and an `event_type` field:

| type | event_type | Description |
|---|---|---|
| `post` | `pub.polis.post.published` | Published post |
| `post` | `pub.polis.post.republished` | Updated post |
| `comment` | `pub.polis.comment.published` | Published comment |
| `comment` | `pub.polis.comment.republished` | Updated comment |
| `announcement` | `pub.polis.comment.blessing.granted` | Comment blessed |
| `announcement` | `pub.polis.comment.blessing.requested` | Blessing requested |
| `announcement` | `pub.polis.follow.announced` | New follow |
| `announcement` | `pub.polis.site.registered` | New site registration |

The `event_type` preserves the original DS event type for rendering. The `type` is used for filtering and retention
bucketing.

## Per-Type Retention Limits

Each content type has its own count cap and age limit, so announcement storms can't displace posts and comments.

| Posts | Comments | Announcements | Post/Comment MaxAge | Announcement MaxAge |
|---|---|---|---|---|
| 300 | 150 | 50 | 90 days | 14 days |

The limits come from `DefaultFeedConfig()`, overridable in `config/feed.json`. The runtime-filtered scopes read the
network cache, so its retention applies to them.

**Why per-type limits.** Announcements (follows, blessings, registrations) are more frequent than content. Without
separate caps, one author following 50 people in a day would take 50 slots that could hold posts.

**Every followed site keeps its newest posts.** The posts cap is shared by every site the owner follows, so one site
that posts every two hours would fill 300 slots on its own within a month and evict everyone else. When the cap is cut,
each followed site keeps its newest posts (`PostsKeptPerSite`, 10) and the rest of the cap goes to the newest posts
overall. The floors together never exceed the cap: with more sites than the cap holds at 10 each, every site's floor
shrinks to its share, so the cache is never larger than `max_posts`. A sync whose items the prune drops still advances
its cursor.

**Why announcements age out faster.** A follow from 60 days ago isn't interesting; a post from 60 days ago might be.

## Key Files

| File | Purpose |
|---|---|
| `cli-go/pkg/feed/cache.go` | CacheManager, CachedFeedItem, FeedConfig, FilterOptions, per-type prune |
| `cli-go/pkg/feed/handler.go` | FeedHandler: DS events → FeedItems |
| `cli-go/pkg/feed/feed.go` | FeedItem struct |
| `cli-go/pkg/stream/store.go` | the per-discovery-service `config/` and `state/` folders, cursors |
| `webapp/internal/server/sync.go` | runUnifiedSync(), syncIfStale(), the sync handlers |
| `webapp/internal/server/server.go` | feedCacheForScope(), feedFilterForScope() |
| `webapp/internal/server/handlers_stream.go` | the stream-items pipeline behind `/pql/`, streamCacheForScope(), comment counts |
| `webapp/internal/server/pql_all_polis.go` | `all polis`, from the discovery service |

How the discovery service stores and serves the stream: [stream architecture](../../ds/developer/stream-architecture.md).
