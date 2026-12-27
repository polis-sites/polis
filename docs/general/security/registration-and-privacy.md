# Registration and Network Privacy

*For* [Writers](../../README.md#writing-on-polis) · [Reviewers](../../README.md#reviewing-the-security-and-identity-design) — *About* [Identity](../README.md#identity) — *Kind* [Concept](../../README.md#kinds-of-page) — *Component* [Discovery Service](../../ds/README.md) — *See also* [reference](../../ds/developer/api-reference.md) · [guide](../../cli/user/command-reference.md)

This document explains how Discovery Service (DS) registration works in polis, what privacy guarantees it provides, and what you can do with and without registration.

## Core Promise

**The Discovery Service does not list, index or announce a site that has never registered.** Nobody comes across it through the DS: not in a directory, a feed or a notification. That is the whole promise. The site is still a public website: anyone who has the address can read it, its posts and its follow list included.

⚠️ **Unregistering later does not undo a registration.** It stops new writes, but what the DS already holds about the site stays — see [What Happens When You Unregister](#what-happens-when-you-unregister).

Being unregistered does **not** make you invisible to the DS server itself. When you pull feeds or browse content, your request reaches the DS like any HTTP client's, and Fly.io and Cloudflare, which carry it, see your IP address. The DS itself writes no client address down: what it keeps, table by table and log by log, is in [What the Discovery Service knows about you](../../ds/what-it-knows.md). The promise is about **what the DS tells other people**, not about what its server can see.

The Discovery Service's source is public ([polis-sites/discovery-service](https://github.com/polis-sites/discovery-service)), so you can check what it does. It is not packaged for others to run yet (see [Self-Hosting a Discovery Service](#self-hosting-a-discovery-service) below).

## Reads vs Writes

Everything you write is signed and saved on your own site, registered or not. Registering is what lets the DS tell anyone else about it:

| Operation | Works unregistered? | What happens |
|-----------|:---------------------:|--------------|
| Browse the feed | Yes | Pull content from the DS, see what registered authors publish |
| Follow an author | Yes | Saved in your signed, public follow list; the author is notified only if you are registered |
| Pull notifications | Yes | Read-only query to the DS |
| Discover new authors | Yes | Browse public content indexes |
| Publish a post | Yes | Signed and on your site. The DS indexes and announces it only if you are registered |
| **Comment on a post** | **In part** | Signed and on your site. It reaches the post's author only if you are registered |
| **Bless or deny a comment** | **No** | The requests come from the DS, and the decision is recorded there |
| Tag content | Yes | Signed and on your site; sent to the DS only if you are registered |
| Rotate your signing key | Yes, with `polis rotate-key` | Recorded in your site's own key history; the DS is told only if you are registered |
| Unpublish a post | Yes | Taken off your site; the DS has nothing of it to remove unless you were registered |

In short: **you can read the network and publish your own site without registering.** Register when you want other sites to hear about it: to be found, to have your comments reach the people you reply to, and to receive theirs. What works with no Discovery Service at all is in [without a Discovery Service](../concepts/without-a-discovery-service.md).

## What Happens When You Register

1. You run `polis register` (CLI), or the owner asks the site's API (`POST /v1/site/register`). The owner app shows
   whether the site is listed (enhance › Your data › The polis directory); it has no button for it.
2. Your site's public key and domain are submitted to the DS with a cryptographic attestation.
3. The DS verifies your `.well-known/polis` is publicly accessible and records your registration.
4. A **local marker file** is written at `.polis/ds/{ds-domain}/registration.json`.
5. From this point, what you publish, comment, follow and bless is also sent to the DS.
6. The DS indexes your content, and other polis users can come across it there.

## What Happens When You Unregister

1. You run `polis unregister`, or the owner asks the site's API (`POST /v1/site/unregister`). A site hosted on
   polis.pub cannot unregister; its account is deleted instead (see
   [When a polis.pub account is deleted](#when-a-polispub-account-is-deleted)).
2. The DS removes your site's registration record, with the email it holds. Your site leaves the directory, and the
   DS refuses anything more sent in its name.
3. The local marker file is deleted.
4. Nothing more you write is sent to the DS. You can go on publishing on your own site.

⚠️ **Unregistering does not remove what the DS already holds about your content.** Its records of your posts and comments, of your relationships (follows, blessings), and the stream events your site produced are **not deleted** — they persist, as copies of your content persist in other sites' caches. The public keys your site has used stay too, because anyone checking those posts needs the key that signed them. To take a post or comment out of the DS's answers, run `polis unpublish` on it first.

You can come back with `polis register`, under the same key or a new one.

## When a polis.pub account is deleted

polis.pub runs the DS too, so deleting a polis.pub account (write to
[privacy@polis.pub](mailto:privacy@polis.pub) from the address on the account) also deletes what that site did in
the DS: **delete what the account did; keep what others did.**

- **Deleted:** the site's registration, its posts and comments (the DS's index of its comments on other people's
  posts included), its follows and the other stream events it produced, its blessing decisions, and its key history.
  Once the key history is gone, copies of its signed posts that survive elsewhere can no longer be checked through
  the DS.
- **Kept:** what other sites did that involves it: their comments on its posts, and their follows of it. A copy
  another site holds, such as a comment it blessed, belongs to that site.
- **The handle stays reserved** on polis.pub.

Table by table: [what the Discovery Service knows, when a polis.pub account is
deleted](../../ds/what-it-knows.md#when-a-polispub-account-is-deleted). What else deleting the account removes, and
what it cannot reach: polis.pub's [privacy policy](https://polis.pub/legal/privacy#deletion).

## Rate Limits for Public Reads

The DS applies IP-based rate limits to its public read endpoints, except its own description (`/.well-known/polis`), its operator policies (`/policies/rules.jsonl`), a keyless `/health` and its readiness probe (`/ready`). These limits exist to prevent abuse, not to restrict legitimate use. The defaults, endpoint by endpoint, are in the [Discovery Service API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md#ip-based-limits).

These limits are per IP address, counted in fixed one-hour windows. The DS keeps each counter under a hash of the
address with a secret that changes daily, never the address itself, and deletes it within about two hours. If you exceed them, the DS returns HTTP 429 with a `Retry-After` header giving the seconds until the window resets.

For normal usage (a single site pulling its feed every few minutes), these limits are well above what you'll need.

## Local Registration State

polis tracks registration state locally using a marker file:

```
.polis/ds/{ds-domain}/registration.json
```

This file is the **local source of truth** for "is this site registered?" Every step that would send something to the DS checks this file first; no network call is needed. The marker file is:

- **Written** when `polis register` succeeds
- **Deleted** when `polis unregister` succeeds

## What your pages ask of others

The Discovery Service is not the only party a site talks to. A reader's browser, opening a page of a v5 site,
also asks two others for something unless the owner says not to. Each learns, from the request alone, the
reader's IP address, their browser's user agent and (in its `Referer`, cut to the site's origin by default
browser policy) which site they are reading.

| What | Asked of | When | What it sends and does | Turn it off |
|---|---|---|---|---|
| **The widget** | polis.pub (`/widget-<version>.js`) | every page | the script that draws Follow and the reply box. It reads who the reader is from this browser's own storage, never from the page. Beyond the script itself it asks polis.pub for nothing: a reader it knows has their **own site** asked whether they follow this one (its public `following.json`), a follow or a reply is made there, and polis.pub is only visited when the reader chooses to make a site | Off on a site `polis init` made from 0.81.0, until the owner turns it on (`polis register` offers to, at the first registration). `polis site set widget off`: the page has no comment or follow buttons. With `DISCOVERY_SERVICE_URL=none` it is off unless the owner ran `polis site set widget on` |
| **Followed sites' latest posts** | each site the owner follows | the following page | one request per followed site, from the reader's browser, for its latest post (`/pql/all+posts+by+date?limit=1`, no cookies); each followed site learns someone is reading the list | `polis site set following-latest off`: the list shows the sites alone |

⭐ **Fonts ask no one.** A v5 site serves its theme's fonts itself, from `/fonts/`: polis ships each family of the
font catalog (Google Fonts' own latin and latin-ext files, WOFF2) with its SIL Open Font License text beside it,
and a render writes only the families the site's theme names. `polis site set fonts system` draws in the reader's
own fonts instead. Sites loaded their fonts from Google Fonts until polis 0.74.0; a site's pages stop naming
Google at its next render.

⭐ **The widget is pinned.** Its tag carries an `integrity` hash, so a reader's browser runs it only if
polis.pub serves exactly the bytes the page was rendered with; polis.pub cannot hand a self-hosted site's
readers anything else. polis.pub keeps serving every version a page names with its hash, so an older page's
widget keeps working after the widget changes.

With both off, no page makes a reader's browser fetch anything from another origin. Links are not
fetches: *verify* (validate.polis.pub), *a polis site* (polis.pub) and a commenter's site are only visited if the
reader follows them, and an image a post embeds is the author's own choice. ⚠️ The blog (v3) and stream (v4)
shapes, which are no longer offered, do not read these settings.

⭐ **The security policy follows the choices.** A self-hosted server (`polis serve`, or a remote instance's
server) sends each public page a Content-Security-Policy that allows no font origin but the site's own, and
polis.pub only while the widget or the following page's requests are on; with both off it names no other origin
at all. ⚠️ Until a render has written the site's own fonts (its pages predate 0.74.0), Google Fonts stays
allowed, so those pages keep their fonts until `polis render` or the next publish. A v3 or v4 site keeps Google
Fonts and polis.pub allowed, since those shapes load both regardless. ⚠️ Pages a deployment serves as static
files (a remote instance on Vercel) carry the policy its routing was provisioned with; one provisioned before
0.74.0 still allows Google Fonts, which its pages no longer use.

⭐ **polis.pub's own pages** (the front page, gather, validate, the legal and `/for/` pages, why.polis.pub) draw
their fonts from polis.pub's `/fonts/`, and their policy allows no Google host.

⭐ **Your own app asks no third party either.** The owner app (`/_/`) draws in Inter and Newsreader served by
your own instance, under `/_/v5/fonts/`, on every instance, polis.pub included: opening it asks Google nothing.

## Self-Hosting a Discovery Service

The Discovery Service's code is public, in [polis-sites/discovery-service](https://github.com/polis-sites/discovery-service), and is not packaged for others to run yet: no guide for running your own is supported. A polis site works without registering, as described in [Reads vs Writes](#reads-vs-writes).

## Technical Summary

| Principle | Implementation |
|-----------|---------------|
| Unregistered = not listed or announced | Everything sent to the DS is gated on the local marker file; writing to your own site is not |
| Reads are always allowed | Feed sync, content queries, relationship queries work without registration |
| Writes are split | The site's own signed files are always written; the DS is told only when registered |
| Local marker, no network check | `.polis/ds/{domain}/registration.json` checked by filesystem stat |
| Unregister removes the registration | DS deletes the registration record; content, relationship and stream records remain, with the public keys they are checked against |
| Deleting a polis.pub account removes what the site did | registration, content, follows and other events, blessing decisions and key history deleted; others' comments on its posts and follows of it kept |
| Rate-limited public reads | IP-based limits on the DS's read endpoints (not its own description, operator policies, keyless `/health` or `/ready`) |
| Pages ask no third party for fonts; for anything else, on request | fonts served from the site's own `/fonts/`; `widget off`, `following-latest off` |
