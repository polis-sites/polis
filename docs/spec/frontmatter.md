# Post and comment frontmatter

*for implementers, including anyone writing a second implementation*

*For* [Developers](../README.md#building-on-polis) — *About* [Content](../general/README.md#content) — *Kind* [Spec](../README.md#kinds-of-page) — *Code* [`cli-go/pkg/publish/publish.go`](../../cli-go/pkg/publish/publish.go) · [`cli-go/pkg/comment/comment.go`](../../cli-go/pkg/comment/comment.go) — *See also* [spec](../signet/spec/signing-base.md) · [reference](../cli/user/command-reference.md)

**Status:** normative. **Stability:** the field set and its layout may change before 1.0 (see [stability](stability.md));
the bytes an existing signature covers never change. The keywords MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are used as
in [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174) when, and
only when, they appear in capitals.

Written from what the reference writers emit (`cli-go/pkg/publish`, `cli-go/pkg/comment`) and what its readers accept
(`cli-go/pkg/sitecheck`, `cli-go/pkg/verify`). **Which bytes the signature covers is not defined here**: that is the
[signing base](../signet/spec/signing-base.md), §4. This page defines the fields and the block that holds them.

## 1 The file and its block

A post (`pub.polis.post`) or comment (`pub.polis.comment`) is a UTF-8 Markdown file: a frontmatter block, then a body.

**The block.** Split the file on `\n`.

1. The file MUST NOT begin with a byte-order mark. A file that does has no frontmatter, and its signature will not
   verify.
2. **Opening fence.** Line 0 is the opening fence when it equals `---` after removing leading and trailing whitespace
   (spaces, tabs, `\r`). A file with fewer than three lines has no frontmatter.
3. **Closing fence.** The block ends at the **first** later line that equals `---` after the same trimming. So `---`,
   `--- ` and `---\r` all close it, and `----` or `--- x` does not. A writer MUST write both fences as exactly `---`.
4. An opening fence that is never closed is a defective file. Two parts of this specification treat it differently:
   the signing base treats the whole rest of the file as the block; the body hash (§5) treats the
   whole file as body. A writer MUST close the block.

**The lines inside.** The block is a restricted, line-oriented subset of YAML, and readers MUST read it by structural
position, not with a general YAML parser's leniency:

- A **top-level field** is a line beginning at column 0 with `<name>:`. Its value is the rest of the line after the
  colon, with surrounding whitespace removed. Names are lowercase, with `-` as separator.
- An **indented line** (one beginning with a space or a tab) is a **child** of the nearest top-level field above it,
  never a field of its own. Writers indent children by exactly two spaces.
- A reader MUST NOT trim a line before deciding whether it is top-level. An indented `signature:` inside `license:` is a
  different field from the frontmatter's `signature:`.
- A writer MUST NOT write a name twice at top level. Readers do not agree on which occurrence wins (the reference
  `author` reader takes the first, its general frontmatter reader the last), so such a file means different things to
  different readers.
- Nothing in the body is a field, however it looks.

**Quoting.** Values are written unquoted except a `title`, which the Go writers wrap in double quotes when it has
leading or trailing whitespace, contains `: ` or ends with `:`, contains a newline or a `"`, or starts with `*`, `&`, `!`, `|`, `>`, `@`, a backtick or `#`; inside the quotes, `"` is written `\"`. A reader that displays a title SHOULD remove one level of such
quoting. ⚠️ The bash writer does not quote at all, so a title read from a foreign file may hold either form.

## 2 Post frontmatter

In the order the reference writer emits them:

| Field | Presence | Value |
|---|---|---|
| `title` | REQUIRED | The post's title. How a writer chooses one when the author gave none is the writer's own and not specified (the reference writer takes the first non-empty line, without its `#` marks) |
| `published` | REQUIRED | RFC 3339 UTC, whole seconds, `Z` (`2026-08-27T14:02:00Z`). Fixed at first publication; a republish keeps it |
| `updated` | after a republish | RFC 3339 UTC: when this version was published |
| `generator` | written always | The software that wrote it: `polis-cli-go/<version>` or `polis-cli/<version>`, where `<version>` is a release number that may carry a build suffix (`0.73.0+8714de42a` on polis.pub). Readers MUST treat it as opaque |
| `current-version` | REQUIRED | `sha256:` + 64 lowercase hex: the hash of this version's body (§5) |
| `version-history` | written always | A list, oldest first, one child per version: `  - sha256:<hex> (<RFC 3339>)`. The last entry's hash is `current-version` |
| `license` | when the site states terms | The work's terms, as a block of children. Specified in [licence](../signet/spec/license.md) |
| `agent`, `grant` | both or neither | Present when a user agent made this version under a grant: the agent's name and the `https` URL of the grant record. Specified in [delegation](../signet/spec/delegation.md) |
| `path` | OPTIONAL | The post's chosen page address on its site, `/writing/my-post`: one leading `/`, no extension, no query or fragment. Absent for a post at its default address |
| `signature` | REQUIRED | The SSHSIG signature as bare base64 on one line, armour and newlines removed ([signing base §3](../signet/spec/signing-base.md)) |

- ⛔ **A post has no `author` field** that writers emit. A post's author is the site it is published on: the key that
  verifies it is fetched from the site the post was fetched from. If a foreign post carries an `author:` line, that line
  is inside the post's signature (the post rule strips only `signature`), and a reader MUST NOT treat it as identifying
  anyone.
- **There is no URL field on a post.** Its address is derived ([object identity](object-identity.md)).
- Fields written by this implementation and not listed here do not exist. A reader MUST ignore a top-level field it
  does not recognise; whether such a field is signed is decided by the signing base, not by the reader.

## 3 Comment frontmatter

A comment is a post's sibling with three differences: it declares its type, it names what it replies to, and it carries
an `author` field written **after** signing. In the order the reference writer emits them:

| Field | Presence | Value |
|---|---|---|
| `title` | REQUIRED | As for a post; when the author gave none, `Re: <slug of the parent>` |
| `type` | REQUIRED | The literal `comment` |
| `published` | REQUIRED | As for a post |
| `updated` | after a republish | As for a post |
| `author` | written always | The commenter's site as a **bare domain**, `bob.example`: the host of the site's base URL. ⚠️ Written after signing, so **not** covered by the signature |
| `generator` | written always | As for a post |
| `in-reply-to` | REQUIRED | A block with two children, `url` and `root-post` |
| `  url` | REQUIRED | The address of the immediate parent (a post or a comment), in the form [object identity](object-identity.md) defines |
| `  root-post` | written always | The address of the post at the top of the thread. Equal to `url` for a reply to a post |
| `current-version` | REQUIRED | As for a post |
| `version-history` | written always | As for a post |
| `license` | when the commenter's site states terms | The **commenter's** terms, not the post author's |
| `agent`, `grant` | both or neither | As for a post |
| `signature` | REQUIRED | As for a post |

**The type rule.** A file is a comment when its frontmatter has `type: comment` **or** an `in-reply-to` field;
otherwise it is a post. A reader MUST apply exactly this rule, because it decides which fields the signing base strips.

**The `author` field.** Writers MUST write the bare domain. Older files hold other forms: an email address (from sites
made before comments were attributed by domain) or an `https` URL. Because the field is outside the signature, ⛔ **a
reader MUST NOT use `author` to decide whose key verifies the comment, or who wrote it.** The author is the site the
comment is published on: the host of the comment's own address. A reader that displays the field SHOULD reduce a URL to
its host.

**`in-reply-to.url` and `root-post`.** A writer MUST write each as the **signed source address** of its target
([object identity §2](object-identity.md#2-the-address-of-an-object)). The reference writer converts any page address
it is given into that form and refuses one that names no post or comment. Comments written before that rule hold
page-derived addresses (`/posts/<date>/<slug>.md` or `.html`, `/comments/…`); a reader MUST map them to the source
address with the mechanical rule in [object identity §4](object-identity.md#4-legacy-addresses-and-how-they-map).

## 4 Required fields, and what a reader reports

A reader that validates a post MUST report a missing `title`, `published`, `current-version` or `signature`, and for a
comment a missing `in-reply-to` `url`. The reference verifier reports each as a separate issue and still checks what it
can. A missing `signature` makes the file **unsigned**, which is a fact, not a failure ([signing base §6](../signet/spec/signing-base.md)).

## 5 The body, and its hash

**Where the body starts.** The body is every line after the closing fence, joined with `\n`. One leading `\n` (the blank
line writers put after the fence) is removed; canonicalisation then removes any further leading newlines anyway. A file
with no frontmatter, or an unclosed one, is all body.

**The hash.** `current-version` is `sha256:` + the lowercase hex SHA-256 of the body after the canonicalisation of
[signing base §4.3](../signet/spec/signing-base.md) (line endings to `\n`, leading newlines removed, trailing spaces,
tabs and `\r` removed from each line, trailing empty lines removed, exactly one final `\n` unless empty). It covers the
body only, never the frontmatter, so it answers *"has the body changed?"* and the signature answers *"is this the
author's?"*. A reader MUST report the two separately.

The reference integrity checker (`polis validate`) also accepts a hash of the body *before* canonicalisation, for files
written by early builds; the reference content verifier does not. A writer MUST hash the canonicalised body, and a new
reader SHOULD NOT accept the other form.

**How a writer assembles the file**, which is what makes the signature and the hash agree:

1. Canonicalise the body; hash it into `current-version` and the newest `version-history` entry.
2. Build the frontmatter without `signature` (and, for a comment, without `author`), join it to the body with one blank
   line (`"---" + "\n\n" + body`), canonicalise the whole, and sign those bytes.
3. Write the final file: the same frontmatter with `author` (comments) and `signature` added in their places, a blank
   line, and the canonical body. Every field other than those two MUST be byte-identical between steps 2 and 3.

## 6 What is not covered

Frontmatter fields are not where a reader learns who wrote something or where it lives. Who: the site it was fetched
from, through that site's key ([`.well-known/polis`](well-known-polis.md)). Where: [object identity](object-identity.md).
Custom content types declared by other bundles have no signed form yet ([spec index](README.md#custom-content-types-are-unsigned)).

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
