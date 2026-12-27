# The validator API (validate.polis.pub)

*For* [Developers](../../README.md#building-on-polis) — *Kind* [Reference](../../README.md#kinds-of-page) — *Component* [Hosted service](../../ops/README.md) — *Code* [`cli-go/pkg/sitecheck`](../../../cli-go/pkg/sitecheck) — *See also* [reference](../../cli/user/command-reference.md#polis-validate) · [spec](../../signet/spec/signing-base.md)

validate.polis.pub checks a polis site, or one post, comment or attestation on it, and explains each result.
It is an API and a page that calls it: anything the page shows, a script or an agent can ask for as JSON.
The checks are the same ones `polis validate <address>` runs (the remote form of
[`cli-go/pkg/sitecheck`](../../../cli-go/pkg/sitecheck)), and every way a result here differs from the
command line is stated in the result itself.

This is not a site's `/v1` API ([the site's API](../README.md)). It belongs to polis.pub's service, takes no
credential, and reads only what a site serves to anyone.

## Asking

```bash
curl 'https://validate.polis.pub/v1/report?url=alice.polis.pub'
curl 'https://validate.polis.pub/v1/report?url=https://alice.polis.pub/posts/20260317/hello.html'
```

| Request | Answer |
|---|---|
| `GET /v1/report?url=<address>` | the result, as JSON |
| `GET /?url=<address>` with `Accept: application/json` (or `&format=json`) | the same JSON, so a link to the page also serves a program |
| `GET /?url=<address>` from a browser | the page, which asks `/v1/report` and draws the answer |
| `GET /v1/checks` | every check's explanation and every family's, as JSON |

Every JSON answer is served with `Access-Control-Allow-Origin: *`, so a page on any site may ask it. Only
`GET`, `HEAD` and `OPTIONS` are accepted.

### The address

- **A site's root address** (`alice.polis.pub`, or `https://alice.polis.pub/`) checks the site.
- **Any other address** checks one item: a post, comment or attestation, by its page
  (`/posts/20260317/hello.html`) or by its signed source
  (`/content/pub.polis.core/post/20260317/hello.md`). A page is checked as the signed source it is rendered
  from, found through the site's own bundle (each type's directory and the address its pages are served at),
  and the report's `note` says which file was checked.
- **What is accepted:** an address with no scheme is read as `https://`. Only `https` addresses on the
  standard port, with no user name or password, are checked. An address that is not on the public internet is
  refused.

## The answer

```json
{
  "validator": "validate.polis.pub",
  "version": "0.73.0+ccf5d6c18",
  "input": "alice.polis.pub",
  "checked_at": "2026-11-25T14:02:00Z",
  "ok": true,
  "summary": {
    "answer": "good",
    "headline": "The site checks out. We haven’t checked its posts.",
    "text": "alice.polis.pub passed all 14 checks we made on the site itself. …",
    "sections": [
      { "title": "What we found", "statements": [
        { "answer": "good", "title": "Its signing key is in order", "text": "…", "checks": [0, 6, 7, 8, 9, 10] } ] }
    ]
  },
  "report": {
    "target": "https://alice.polis.pub",
    "form": "remote",
    "scope": "site",
    "note": "Checked over public HTTP, storing nothing. …",
    "checks": [
      { "id": "identity.well_known", "family": "key-handle-alignment", "outcome": "passed",
        "detail": "identity document served, parseable, and publishes a key", "examined": 1 },
      { "id": "content.posts", "family": "signed-content-integrity", "outcome": "not_applicable",
        "reason": "a site-level check does not examine each item: validate a post, comment or attestation at its own address", "examined": 0 }
    ],
    "totals": { "passed": 14, "failed": 0, "warning": 0, "not_applicable": 12 }
  },
  "differences": [ "A site-level check here does not examine each post, …" ],
  "reproduce": "polis validate https://alice.polis.pub",
  "explanations": { "identity.well_known": { "title": "The site’s identity file", "what": "…", "why": "…", "learn": [ { "label": "Who holds your key", "url": "…" } ] } },
  "families": { "key-handle-alignment": { "title": "Identity", "about": "…" } },
  "not_checked": { "agents.acts": "owner_only", "content.posts": "item_level" },
  "causes": { "item_level": { "title": "Checked at each item's own address", "about": "…" } }
}
```

| Field | Meaning |
|---|---|
| `input` | the address as given |
| `ok` | no check failed, and the run was not stopped (a warning or a not-applicable check does not make it false) |
| `summary` | the report in plain words: what the page shows. See [The summary](#the-summary) |
| `report` | exactly the `data` of what `polis validate --json` prints for the same address, except where `differences` says otherwise |
| `report.target` | what was actually checked: a page's signed source, or the site's root |
| `report.scope` | `site` or `artifact` (one item). An item's result says nothing about the site around it |
| `report.checks[]` | one entry per check: `id`, `family`, `outcome`, and `detail` (what was found) or `reason` (why it did not run); `findings` lists individual problems |
| `report.fatal_error` | present when nothing could be checked (the site did not answer, or serves no `.well-known/polis`) |
| `report.post_to_check` | on a site result, the signed source address of the newest post the site's index lists, which this check did not examine: give it as the address to check that post. Absent when the index lists no post |
| `report.listed` | on a site result, how many items the site's index lists, by kind (`post`, `comment`, `attestation`, `tag`, and `other` for anything else) |
| `report.about` | on one item's result, what the item is: `kind`, `site` (whose key it was checked against), `title`, `published`, `opening` (its first words, as plain text) and `page` (where a post is read). It is the item's own text, present whether or not the signature verified |
| `report.checks[].absent` | on a passed check, what it looked for and did not find, where having none is allowed: `signature` (the file is not signed), `witness` (no outside service recorded it) or `record` (no outside record of the site's keys to compare with). A pass that carries it is not a signature that verified |
| `differences` | every way this result differs from `polis validate` on the same address. Always present |
| `reproduce` | the command that runs the same checks on your own machine |
| `explanations` | for each check in this report: a title, what it checks, why it matters, and links to read more |
| `families` | for each family in this report: a title and what it is about |
| `not_checked` | for each check that did not run, the cause, by check id (`owner_only`, `item_level`, …) |
| `causes` | for each cause in `not_checked`: a title and what it means, in plain words |
| `display` | present when the address is a website that shows a polis site: whether it is a display that site's owner authorised |

### The summary

`summary` answers in one sentence, then gives the few statements that make it true.

- **`answer`**, on the whole and on each statement, is `good`, `warning`, `problem` or `none` (nothing was
  settled either way: an unsigned post, an address with no polis site, a check that did not run).
- **`sections[].statements[]`** each have a `title` and a `text`. `checks` lists the checks behind a statement, as
  positions in `report.checks`. `fix` says what an owner can do about a problem, and `fix_for` who it is
  for. `address` is another site the statement is about.
- A site's summary always says that its posts were not checked.

The words are for people and may be reworded at any time. A program should read `ok`, `report` and
`summary.answer`.

### Outcomes

| `outcome` | Means |
|---|---|
| `passed` | the check ran and found nothing wrong |
| `failed` | the check ran and found a problem; `findings` names it |
| `warning` | the check ran and found something worth knowing that is not a failure |
| `not_applicable` | the check did not run, and `reason` says why. It is a gap in what was examined, never a pass |

## How it differs from `polis validate`

- **A site is checked as a site.** A site-level check here does not verify each post, comment, attestation
  or tag, nor fetch each item the index lists to compare it; those checks come back `not_applicable` with
  the reason. Check an item at its own address. `polis validate <site>` checks them all.
- **Over the web only.** Checks that need the site's own files (its keys and their permissions, private
  policy, the bundle registry, agents' acts) cannot be made from outside, here or with
  `polis validate <address>`; they are `not_applicable`. To check those, run `polis validate` in the site's
  directory.

## Errors and limits

An error is `{"error": {"code": "…", "message": "…"}}`.

| Status | `code` | When |
|---|---|---|
| 400 | `bad_address` | the address is missing, not https, not on the standard port, carries a user name, or is not public |
| 429 | `rate_limited` | too many checks from one client in a minute; `Retry-After` says when to try again |
| 503 | `busy` | the validator is running as many checks as it allows at once; `Retry-After` says when to try again |
| 503 | `site_refused` | the site answered `429` (too many requests) before anything could be checked; it says nothing about the site. `Retry-After` says when to try again |
| 504 | `timeout` | the site took too long to answer every check |

A site that cannot be reached is not an error: the answer is a report with `fatal_error` set and `ok`
false.

The same address asked again within ten minutes is answered from that earlier result, so `checked_at` can be up to
ten minutes old (up to an hour for the two example addresses, while the validator is busy). Each fetch the validator makes is bounded in time and size, and it fetches only public
addresses.

## See also

- [`polis validate`](../../cli/user/command-reference.md#polis-validate): the same checks from the command line,
  including the ones that need a site's own files.
- [What a signature covers](../../signet/spec/signing-base.md), [key history](../../signet/spec/key-history.md)
  and [witnesses](../../signet/spec/witness.md): the specs the checks hold sites to.
