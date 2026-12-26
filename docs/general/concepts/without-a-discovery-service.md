# What works without a discovery service

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *Kind* [Concept](../../README.md#kinds-of-page) — *Component* [Discovery service](../../ds/README.md) — *See also* [reference](../../ds/developer/api-reference.md) · no recipe yet

A polis site is a set of signed files on its own domain. A **discovery service** (DS) is an index
that sites register with, so they can find each other's comments and follows and get a stream of
what happened. This page says exactly which parts of polis need one and which do not, as the code
stands. Each line was checked against the code; where it names a file, that file is the evidence.

Everything polis does falls into one of three groups:

1. **Works with no discovery service.**
2. **Needs one for now, until comments can travel without one.** Nothing about these needs a central
   index; today the code reaches them only through one. A few could easily work without one, and are
   marked so.
3. **Needs one by nature.** These are about the whole network, which no single site can see.

## The facts first

- **One discovery service exists: `ds.polis.pub`.** No second implementation is known.
- **Its source is public, and not packaged for others to run yet.** [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service)
  is the code `ds.polis.pub` runs, published so anyone can see what it does. Its HTTP API is documented in
  [the DS API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md), and anyone may implement it. There is no supported way
  to run your own yet, and no conformance suite to test a second one against.
- **A site uses exactly one DS.** It is named by one setting, `DISCOVERY_SERVICE_URL`
  (`cli-go/pkg/cmd/root.go`); when that is unset, it is `https://ds.polis.pub`. A site cannot
  register with two at once, so if a second DS existed, sites on different ones would not see each
  other's comments or follows.
- **Several discovery services are an aspiration, not a design.** Nothing is designed for a site
  using more than one, or for sites on different ones to see each other. Two things come first:
  people wanting it, and the DS's source being open. The source is open now; the first is not true yet.

## Works with no discovery service

| What | Why it needs none |
|---|---|
| **Publishing** | A post is signed with the site's key and written into the site's own files. The DS registration that follows it is not required: a failure there does not undo the publish (`cli-go/pkg/publish/publish.go`). |
| **Rendering and serving the site** | The pages are generated from the site's own files and served from its own domain. |
| **Following** | The signed follow list is written on the follower's own site, after reading the other site's `.well-known/polis` directly (`cli-go/pkg/following/social.go`). |
| **The following feed** (posts) | With no DS, `polis discover` and the owner app of a site you run yourself (`polis serve`) read each followed site's own public index, `content/pub.polis.core/index.jsonl`, which a polis server and a static host both serve (`cli-go/pkg/feed/direct.go`). See [the following feed without one](#the-following-feed-without-one), below. |
| **Verifying** | A signature is checked against the key the site publishes, and an older one through the site's own key history, with no DS call (`polis validate`; [key history](../../signet/spec/key-history.md)). |
| **Rotating your key with the CLI** | `polis rotate-key` records the handover in the site's own key history. With no DS, or a site not registered with one, it skips telling the DS and says so (`cli-go/pkg/cmd/rotate_key.go`). |
| **Your site's Atom feed** (`/feed.xml`) | A v5 site's `feed.xml` (Atom, its newest posts in full) is written by the render beside its pages, from its own signed posts ([shapes](shapes.md#the-feed-feedxml)). Any feed reader can follow it. |
| **The licence** | A site's terms are a signed file on the site, and every surface that states them is generated from it. |
| **Showing blessed comments on your own posts** | They are shown from your site's own signed blessing list (`content/pub.polis.core/comment/blessed.json`). |
| **Your site's own queries** | A site answers PQL sentences about its own content (`/pql/…`). |
| **Direct messages** | A message goes from the sender's site to the recipient's site; no DS is in the path ([DM encryption](../security/dm-encryption.md)). |

## Needs one for now, until comments can travel without one

| What | Why it needs one today | Could it easily work without one? |
|---|---|---|
| **A comment reaching the post's author** | The commenter's site signs the comment, saves it in its own files, and registers it with the DS (`cli-go/pkg/comment/beseech.go`). The DS records a blessing request and may wake the author's site so it looks sooner ([wake callbacks](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#wake-callbacks-outbound)). The author's site learns of the comment only by asking the DS. There is no route from the commenter's site to the author's. A site with no DS, or not registered with one, saves the comment locally and sends it nowhere. So a site rendered with none carries no polis.pub widget on its pages (no Follow or reply box for readers), unless its owner runs `polis site set widget on`. | No. A direct path, from the commenter's site to the author's, is open and not designed. |
| **The blessing queue** | The comments waiting for your blessing are a DS query (`cli-go/pkg/blessing/requests.go`). Blessing or denying one goes through the DS too: with no DS, `polis blessing requests`, `grant` and `deny` refuse (`cli-go/pkg/cmd/blessing.go`), and so does the API's bless operation. | No: it waits on the comment path above. |
| **Comment counts and latest comments** on posts | DS queries. Only the DS knows every comment on a post; see [what a count means](#what-a-comment-count-means), below. | No, for the full count. |
| **Activity and notifications** (a new follower, a comment waiting, `polis notifications`) | The DS's event stream. A site you follow learns that you follow it this way too. | No: like comments, each needs a way for one site to tell another. |
| **Comments in the following feed** | Read directly, the feed carries posts only. | **Yes.** The index the feed already reads lists the site's comments too, each with the post it replies to. The direct reader skips them. |
| **Follows and blessings in the following feed** | With a DS, the feed also carries what the people you follow followed and blessed, from its event stream. | **Yes.** Each followed site publishes both as signed files: its follow list (`content/pub.polis.core/follow/following.json`) and its blessing list (`content/pub.polis.core/comment/blessed.json`). Nothing reads them for the feed yet. |
| **Your followers finding you after a move** | `polis branch announce` presents the handover in the new site's key history, the old key signing over to the new one, and the DS checks it against the key it saw the old site holding, then publishes a `pub.polis.site.branched` event (`cli-go/pkg/cmd/branch_announce.go`). A follower's software learns of the move by asking the DS for it. Nothing on the old site points to the new one. | Only where the old site is still yours to change: it could name its new address. A site you left, on polis.pub say, has no such pointer. |
| **Rotating your key in the owner app** | The owner app always tells the DS first, and the rotation fails if it cannot. | **Yes, and today: use the CLI.** `polis rotate-key` skips that step when there is no DS. |

### What a comment count means

**Only the discovery service knows every comment on a post.** A comment lives on its writer's site,
and the post's author learns of it from the DS. The author's own blessing list holds only the
comments the author blessed. It is not the full list, and nothing on the author's site is.

So when the DS does not answer, or there is none, a post's count is not the full count. polis shows:

- **on your own posts, the number you have blessed**, from your blessing list;
- **on other sites' posts, 0**;
- **no latest comment** on any post.

The same post can show different counts depending on whom you ask, and that is deliberate: see
[what blessing does](content-types.md#what-blessing-does-and-why-the-answer-depends-on-who-you-ask).

## Needs one by nature

| What | Why |
|---|---|
| **Gather's "all of polis" view**, and searching all of polis | A DS query over everything every registered site announced. A single site sees only itself and the sites it follows. |
| **The directory of sites** | A DS's list of the sites registered with it (`GET /v1/sites/list`). |
| **Witnessing** | A DS countersigns what it registers, which is evidence of when it saw it ([witness](../../signet/spec/witness.md)). The date has to come from someone other than the site. Without a DS a signed file is still valid; it just carries no witness. |
| **Anything else network-wide** | A count, a list or a search across sites nobody has named needs an index of the network, and that index is what a DS is. |

## The following feed without one

Each followed site's index lists its posts with their titles, dates and source addresses. A post read
from it becomes the same feed item the DS's event for that post would, so a post seen both ways (a DS
that was down for a while, then answered) is listed once. The reading is bounded: a site is read at most
once every five minutes, at most twenty sites in one pass and four at a time, only the newest megabyte
of a large index is kept, the newest fifty posts are taken from one read, and an unchanged index costs
the site a `304`. A site that does not answer keeps the posts already read from it and is tried again
later, with a growing wait; nothing is removed because a site is unreachable. On a self-hosted owner
app it runs when there is no DS; `polis discover` also falls back to it when the DS does not answer.
polis.pub always has a DS and does not read tenants' followed sites this way.

**What a discovery service adds beyond this:**

- **Promptness and cost.** A DS hears of a post when it is published and hands every follower one
  stream; read directly, a post appears at the next read of its site (minutes later), and every
  follower asks every site it follows.
- **More than posts.** Comments, blessings and follows by the people you follow, and activity about
  you (a new follower, a comment waiting for you), come only from the DS's stream today.
- **Sites you do not follow yet.** Gather's "all of polis" view and the directory are DS queries.
- **A witness.** A DS countersigns what it registers. Neither path checks a feed item's signature:
  the feed is a list of links to each author's own pages, where the signed post is.

## Running a site with no discovery service

Set `DISCOVERY_SERVICE_URL=none`, in the environment or the site's `.env`, and the CLI sends
nothing to any discovery service: each command does its local work and says what it skipped, and
the commands that are only a discovery-service call refuse. Left unset, the commands that talk to a
DS use `ds.polis.pub`. See the command reference,
[Running with no discovery service](../../cli/user/command-reference.md#running-with-no-discovery-service).
