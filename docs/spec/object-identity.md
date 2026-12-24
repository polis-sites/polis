# Object identity — the one address of a post or comment

*for implementers, including anyone writing a second implementation*

*For* [Developers](../README.md#building-on-polis) — *About* [Content](../general/README.md#content) — *Kind* [Spec](../README.md#kinds-of-page) — *Code* [`cli-go/pkg/comment/source_address.go`](../../cli-go/pkg/comment/source_address.go) · [`cli-go/pkg/postpath/postpath.go`](../../cli-go/pkg/postpath/postpath.go) — *See also* [spec](index-jsonl.md) · [recipe](../signet/recipes/05-verify-a-site.md)

**Status:** normative. **Stability:** may change before 1.0 (see [stability](stability.md)). The keywords MUST, MUST NOT,
SHOULD, SHOULD NOT and MAY are used as in [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and
[RFC 8174](https://www.rfc-editor.org/rfc/rfc8174) when, and only when, they appear in capitals.

## 1 The problem this page settles

A post can be reached at several URLs: its signed source (`/content/pub.polis.core/post/20260101/hello.md`), its
rendered page (`/posts/20260101/hello.html`, or a chosen address such as `/writing/hello`), and, in older comments, a
page-derived `/posts/20260101/hello.md` that a static render never produces. A reader that replies to one, caches under
another and deduplicates on a third splits one conversation into three. So an object has exactly one address, and
every other URL maps to it or is not about identity at all.

## 2 The address of an object

⛔ **The address of a post or comment is the URL of its signed source:**

```
<base>/<path>
```

where `<base>` is the site's base URL with no trailing `/`, and `<path>` is the object's `path` in the site's
[`index.jsonl`](index-jsonl.md) (site-relative, no leading `/`). For the core bundle that is:

| Object | Address |
|---|---|
| a post at its default place | `<base>/content/pub.polis.core/post/<YYYYMMDD>/<slug>.md` |
| a post with a chosen `path` of `/writing/hello` | `<base>/content/pub.polis.core/post/writing/hello.md` |
| a comment | `<base>/content/pub.polis.core/comment/<YYYYMMDD>/<id>.md` |

That one address is the one to:

- **reply to.** A comment's `in-reply-to.url` and `root-post` MUST be addresses in this form
  ([frontmatter §3](frontmatter.md#3-comment-frontmatter)).
- **deduplicate on.** Two references are to the same object when their addresses, after §4's mapping, are equal as
  strings. A reader MUST NOT deduplicate on a rendered page URL or a title.
- **cache under.** A copy of someone else's object (a blessed comment, a feed item) MUST be keyed by this address.
- **fetch to verify.** It serves the signed bytes. A rendered page does not carry them.
- **register, witness and cite.** The discovery service records an object under this address, a site's witness set is
  keyed by it ([witnesses](../signet/spec/witness.md)). Tags and attestations SHOULD name their targets by it; a
  blessing list holds older forms too ([attestation](../signet/spec/attestation.md#the-signed-blessing-list)).

**A name in any script.** A default `<slug>` is made from the post's title. The reference writer lowercases it, keeps
every letter and decimal digit of any script, turns each run of anything else into one `-`, and cuts the result at 50
bytes, never inside a character: "Café notes" is `café-notes`, "東京" is `東京`. The address is **written out**: those
characters stand as themselves, as they do in the index `path` and the file's name, and are never percent-encoded in a
signed file, an index or a registration. Nothing normalises them further: two Unicode spellings that merely look alike
are two names. A browser shows or copies the same address percent-encoded (`caf%C3%A9-notes`), so a writer or reader
given one MUST decode it, as UTF-8, before anything else in this page. HTTP encodes it again to fetch it. A chosen
`path`, and a comment's `<id>` from the reference writer, hold ASCII only.

**Comparison.** Addresses are compared exactly, after §4. A reader MUST NOT fold the case of the path, add or drop a
trailing `/`, or drop the `.md`. Scheme and host are taken as the site writes them (writers use `https` and the host of
the site's base URL).

⚠️ **A base URL with a path.** The reference writers build an object's address as `<base>/<path>`, but its comment
writer, when it converts an address it was given, keeps only the scheme and host. A site whose base URL has a path
(`https://example.com/blog`) therefore gets inconsistent addresses from it, and is **not supported**: a site's base URL
MUST be an origin with no path. Hosts compare without regard to case.

## 3 When a post moves

An author may republish a post to a new chosen `path`. Then:

- The post's address becomes the new source address. The old source file is removed.
- The index line for the post carries the old `path` values in `previous`, oldest first
  ([index.jsonl §3.1](index-jsonl.md#31-members-of-a-line)).
- The reference server answers each old address with a redirect to the new one. A **static host does not**: the old
  address simply stops serving.
- A comment that replied to an old address belongs to the moved post. A reader resolving an address that does not serve
  SHOULD look it up in the target site's index `previous` lists before concluding the object is gone, and MUST NOT
  treat the old address as a second object.

Durability is the rule in both directions: an address that stops answering is evidence the object moved or the site is
down, never that the author withdrew it. Withdrawal is a signed act.

## 4 Legacy addresses, and how they map

Comments written before the signed-source rule, and links typed by people, use page-derived addresses. A writer MUST
convert one to the source address before writing it into a comment, and MUST refuse one that converts to nothing. A
reader MUST apply the same mapping before comparing, caching or fetching. The mapping is mechanical: it needs no fetch,
and it assumes the core bundle's default layout.

| Given (any query or fragment removed, percent-encoding decoded) | Maps to |
|---|---|
| `<origin>/content/pub.polis.core/post/<x>.md` | itself |
| `<origin>/content/pub.polis.core/post/<x>.html` | `<origin>/content/pub.polis.core/post/<x>.md` |
| `<origin>/posts/<x>.md` or `<origin>/posts/<x>.html` | `<origin>/content/pub.polis.core/post/<x>.md` |
| `<origin>/content/pub.polis.core/comment/<x>.md` or `.html` | `<origin>/content/pub.polis.core/comment/<x>.md` |
| `<origin>/comments/<x>.md` or `.html` | `<origin>/content/pub.polis.core/comment/<x>.md` |
| `<origin>/<p>`, with or without `.md` / `.html`, where `/<p>` is a valid chosen post path | `<origin>/content/pub.polis.core/post/<p>.md` |
| anything else | not an object address: refused |

A post source must name a post: a date folder (`YYYYMMDD`) and a slug, or a chosen path. A slug starts with a letter or
digit of any script and holds only letters, marks, digits, `.`, `-` and `_`; one with a separator, a space or a `%` left
after decoding is refused. A path of the form `/posts/<slug>` with no date folder is a legacy post address, and is
accepted.

A valid chosen path meets all of these:

- it starts with a single `/`, and is at most 200 characters, not counting a trailing `/`;
- it has **at least two segments**: `/writing/hello` is one, `/hello` is not;
- each segment matches `[a-z0-9][a-z0-9._-]{0,99}`: lower-case ASCII letters, digits, `.`, `_` and `-`, starting with a
  letter or digit. So it has no empty, `.` or `..` segment, space, backslash, `%`, query or fragment;
- its first segment is not eight digits (those are the default addresses' date folders);
- its last segment does not end in `.md`, `.html`, `.htm`, `.json`, `.jsonl`, `.js`, `.svg` or `.xml`. Any other dot is
  fine: `/writing/v1.2` is valid;
- its first segment is not one of the site's own addresses: `_`, `about`, `actors`, `api`, `assets`, `attestations`,
  `comments`, `content`, `drafts`, `f`, `favicon.ico`, `favicon.svg`, `feed.xml`, `follow`, `gather`, `index`,
  `index.html`, `license`, `mcp`, `oauth`, `polis`, `posts`, `pql`, `robots.txt`, `rsl.xml`, `site`, `sitemap.xml`,
  `snippets`, `stream.js`, `styles.css`, `tags`, `v1`, `v5.js`, `widget.js`. A writer MUST also refuse `base.css` and
  `following`; a reader accepts them, because posts may already be there.

⚠️ **Why it matters on a static host.** A static render produces `/posts/<date>/<slug>.html` and the source `.md`, and
never `/posts/<date>/<slug>.md`. An older comment whose `in-reply-to.url` is `/posts/…md` names a URL that 404s there.
Mapped by this table, it names the source, which serves everywhere.

## 5 Rendered pages are not identities

The rendered page (`/posts/<date>/<slug>.html`, or the chosen address `/writing/hello` served from `writing/hello.html`)
is for people. It MAY change with the site's shape or theme, and it carries no signature. A reader MUST NOT use it to
reply to, deduplicate on or cache under; given one, it maps it by §4 first.

## 6 Other signed objects

Tags, attestations, the follow file, the blessing list, the licence and the actor registry are JSON documents. Each is
addressed by the URL it is served at: through the index `path` (tags, attestations), a pointer, or a fixed address
([`.well-known/polis` §4](well-known-polis.md#4-addresses-that-are-fixed-not-pointed-to)). An attestation is
additionally attributed to its `issuer`, wherever a copy is served ([attestation](../signet/spec/attestation.md)).

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
