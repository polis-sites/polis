# The content index — `index.jsonl`

*for implementers, including anyone writing a second implementation*

*For* [Developers](../README.md#building-on-polis) — *About* [Content](../general/README.md#content) — *Kind* [Spec](../README.md#kinds-of-page) — *Code* [`cli-go/pkg/metadata/public.go`](../../cli-go/pkg/metadata/public.go) — *See also* [concept](../general/concepts/content-system.md) · [recipe](../signet/recipes/05-verify-a-site.md)

**Status:** normative. **Stability:** may change before 1.0 (see [stability](stability.md)). The keywords MUST, MUST NOT,
SHOULD, SHOULD NOT and MAY are used as in [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and
[RFC 8174](https://www.rfc-editor.org/rfc/rfc8174) when, and only when, they appear in capitals.

Written from what the reference implementation reads and writes: `cli-go/pkg/metadata/public.go` (the writer),
`cli-go/pkg/index` (the rebuild), `cli-go/pkg/remote/fetch.go` (the HTTP reader) and `cli-go/pkg/sitecheck` (the checks).

## 1 What it is

`index.jsonl` lists the signed objects a site has published: its posts, the comments it wrote, its tags and its
attestations. It is how a reader walks a site, because HTTP does not list directories. It is **unsigned**: each line
points at a signed source and carries that source's content hash, so a reader verifies the source, not the line.

⚠️ **An index is only as fresh as the site's last write.** A type with no lines means *nothing indexed*, never
*nothing exists*. A reader MUST NOT conclude from an absent line that an object does not exist.

## 2 Where it is

The index MUST be served at `<base>/content/pub.polis.core/index.jsonl`, beside the core bundle's `bundle.json`.

⚠️ **This address is fixed for a remote reader, and that is a known gap rather than the design.** The rest of the
system finds documents by pointer from [`.well-known/polis`](well-known-polis.md#3-pointers-and-how-one-resolves), and
the reference implementation does follow `bundles["pub.polis.core"].path` when it reads a site's own files (the index is
the file named `index.jsonl` in the directory holding that `bundle.json`). Its HTTP reader does not: it fetches the fixed
address. Every site the reference implementation has made has its core `bundle.json` at
`content/pub.polis.core/bundle.json`, so the two agree. A site that moves its core bundle elsewhere is not readable
remotely until a pointer for the index exists.

The file is public content. It SHOULD be served as `application/jsonl` or `text/plain`; readers MUST NOT depend on the
media type.

## 3 The format

- One JSON object per line, each line terminated by `\n`. No wrapper array.
- A reader MUST accept `\r\n` line endings and MUST skip blank lines (whitespace only).
- A line that does not parse as a JSON object, or is the literal `null`, is **skipped and counted**. A reader that
  reports on a site MUST report skipped lines (with their line numbers), so that a half-damaged index does not read as a
  clean one.
- A writer MUST NOT write a line longer than 64 KiB. Readers MAY treat a longer line as unreadable; the reference
  integrity checks (`polis validate` and the operator's checks) do, and the reference readers do not.

### 3.1 Members of a line

| Member | Type | Presence | Meaning |
|---|---|---|---|
| `type` | string | REQUIRED | The index's short type name: `post`, `comment`, `tag` or `attestation` (not the bundle's fully qualified `pub.polis.post`) |
| `path` | string | REQUIRED | Site-relative, `/`-separated path of the object's **signed source**, without a leading `/`: `content/pub.polis.core/post/20260101/hello.md`. The object's address is `<base>/<path>` ([object identity](object-identity.md)) |
| `published` | string | REQUIRED | RFC 3339 timestamp. A post's or comment's `published` frontmatter field, a tag's `created`, an attestation's `asserted` |
| `current_version` | string | REQUIRED | `sha256:` followed by 64 lowercase hex digits: the source's own content hash, copied from it (§4) |
| `title` | string | written always | A label: the post or comment title, the tag's name, the attestation's predicate. MAY be empty |
| `in_reply_to` | object | comments | `{"url": <the parent's address>}`, with an OPTIONAL `version`. `url` is the same address as the comment's `in-reply-to.url` ([frontmatter §3](frontmatter.md#3-comment-frontmatter)) |
| `previous` | array of strings | OPTIONAL | Posts only: earlier `path` values of this post, oldest first, when its author moved it. See [object identity §3](object-identity.md#3-when-a-post-moves) |
| `license` | object | OPTIONAL | The work's terms, read from its signed frontmatter `license:` block when the line was written. A **projection**: the signed file is the source, and a reader that needs to rely on the terms MUST read them from the source |

- A reader that validates an index MUST check the four REQUIRED members are present and non-empty strings, that `current_version` starts
  `sha256:`, and that `published` parses as RFC 3339; the reference checker reports each failure per line.
- ⛔ **A reader MUST tolerate a `type` it does not know and members it does not know.** A bundle may declare types a
  reader has never met. Filter on the types you handle; do not drop or rewrite the rest.
- A writer MUST NOT write `url` in place of `path`. Indexes written by older builds used `url` (an absolute
  URL) and no `path`. A reader SHOULD use `path`, and fall back to `url` only when `path` is absent.

### 3.2 One line per object, and the order of lines

- A writer MUST write at most one line per `path`. Adding an object whose `path` is already listed replaces that line in
  place. The reference reader does not deduplicate.
- A writer that replaces a line MUST keep the members of the old line it does not model, and MUST write every line it
  did not replace back as its original bytes. Re-encoding the whole file through a struct drops what a newer writer
  added.
- **Order.** A rebuild writes lines ascending by `published`, then by `path`. An append adds at the end, so a file that
  has grown by appends is only roughly ascending (a comment is appended when it is published, whatever its `published`
  time). A reader MUST NOT assume the file is sorted, and SHOULD sort by `published` when order matters. The reference
  renderer reverses the file for newest-first.

## 4 What `current_version` hashes

The line's `current_version` MUST equal the source's own:

| `type` | The hash is of | And equals |
|---|---|---|
| `post`, `comment` | the source's **body**, canonicalised ([frontmatter §5](frontmatter.md#5-the-body-and-its-hash)) | the frontmatter `current-version` |
| `tag`, `attestation` | the record's canonical signing JSON ([signing base §5](../signet/spec/signing-base.md)) | the record's `current_version` |

A reader that fetches the source and finds a different hash has found an index that is stale or a source that changed;
either way it SHOULD report the mismatch and MUST NOT treat the line's hash as evidence about the source's signature.

## 5 Who writes it

Entries arrive by several routes, and each writer knows only its own: publishing a post, publishing one of the site's
own comments, writing a tag or an attestation, and a rebuild from the content on disk. ⛔ **A writer that regenerates
one type MUST NOT own the whole file**: the reference rebuild replaces only the lines of the types it rebuilt and carries
every other line through from its original bytes. Each write replaces the file atomically, so a reader never sees half a
file. A writer that reads the file, changes it and writes it back holds the file's lock from the read to the write, so two
writers in one process never lose each other's change. ⚠️ The lock is the process's own: two separate processes writing
one site at once can still lose a change.

## 6 What is not in it

The follow file, the blessing list, the licence and the actor registry are single documents at known addresses or
pointers ([`.well-known/polis` §4](well-known-polis.md#4-addresses-that-are-fixed-not-pointed-to)), not index lines.
Drafts, pending comments and anything under `.polis/` are private and MUST NOT be listed.

---

*Licence:* this specification is licensed under [CC-BY-4.0](LICENSE). [NOTICE](NOTICE) has the copyright line.
<!-- SPDX-License-Identifier: CC-BY-4.0 -->
