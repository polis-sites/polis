# CLI implementation parity — Go and bash

*For* [Writers](../README.md#writing-on-polis) · [Contributors](../README.md#contributing-to-polis) — *Kind* [Reference](../README.md#kinds-of-page) — *Component* [CLI](README.md)

polis has two CLI implementations. They share the **signed file formats**: either one verifies what the other signed.
They do not share a **feature set**.

> **The Go CLI leads. The bash CLI is a maintained subset of the Go CLI.** It gets correctness and security fixes, and
> changes to the signed formats, and it may not receive every other update. ⭐ **This page is the one list of its gaps.**
> Its `VERSION` tracks the Go CLI's so the two never disagree about what release they belong to, but a matching version
> number does **not** mean matching capability.
>
> ⚠️ **A whole site is not interchangeable.** `polis init` in bash makes a site with only the old blog shape (v3): it
> writes none of the bundle files the Go CLI does, so Go's `polis validate` reports them missing, and bash cannot render
> a v5 site. Start a new site with the Go CLI.
>
> On a site bash's `polis init` just made, Go's `polis validate` (local) fails exactly these two checks, and passes or
> skips the rest:
>
> | Check | What it reports | Why |
> |---|---|---|
> | `bundle.declared` | `pub.polis.core declares content/pub.polis.core/bundle.json, which is not there` | bash writes the `bundles` pointer into `.well-known/polis` and not the bundle manifest it points at. The manifest is generated from the Go CLI's built-in bundle declaration, which bash does not carry, and a hand-kept copy in bash would drift from it |
> | `bundle.json` | `missing` | the same file, checked for its required fields |
>
> A site started with the Go CLI's `polis init` has the manifest from the start.

## Command matrix

| Command | bash | Go | Note |
|---|---|---|---|
| `about` `blessing` `comment` `discover` `extract` `follow` `index` `init` `notifications` `post` `preview` `rebuild` `register` `render` `republish` `tag` `unfollow` `unpublish` `unregister` `version` | ✅ | ✅ | shared |
| `rotate-key` | ✅ | ✅ | ⭐ **Key-history parity kept — see below** |
| `clone` | ✅ | ✅ | ⚠️ **behaviour differs — see below** |
| `actor` | — | ✅ | an operator's actor registry. ⭐ **Not a parity gap worth closing** — it is an OPERATOR command, and a bash-CLI self-hoster running system actors of their own is not a shape that exists. ⚠️ **`actor verify <action>` is the exception to that reasoning**: the stranger's check is run by *anyone*, not an operator — a bash user has no one-command way to check an actor from outside, and `custody.md` §7 is the by-hand procedure. ⚠️ **`actor verify --custody <domain>` is the same exception**: a tenant's own check of custody, run by the tenant rather than an operator — a bash user follows `custody.md` §12.5 by hand. Bash has no `attest` command, so it neither issues custody records nor rewrites them (no `withdrawn_by` drift is possible) |
| `attest` | — | ✅ | signed attestations |
| `branch` | — | ✅ | turns an export of your site, with its private key, into a new site at a new address: the key rotated on your machine, the handover signed under the origin's domain, nothing sent anywhere. ⭐ **Not a parity gap worth closing** — it is built on the Go rotation core and the Go renderer, and bash has neither. A bash user branches by exporting, running the Go CLI once, and carrying on with either. ⭐ **`branch deploy` is Go-only too**, for the same reason and one more: it drives the Go provisioning seam (create, seed, configure, hand over, deploy), which bash has no counterpart to. A bash user deploys a branch with the Go CLI once, or by hand. ⭐ **`branch announce` is Go-only** for the same reason: it reads the handover the Go branch wrote |
| `did` | — | ✅ | `did:web` identity document |
| `dm` | — | ✅ | encrypted direct messages |
| `license` | — | ✅ | outbound licence |
| `mcp` | — | ✅ | an MCP server over stdio for an agent on this machine, with tools generated from a site's own API description and calls to its `/v1`. ⭐ **Not a parity gap worth closing** — it is a client of the site API, not a site operation, and needs the Go MCP SDK |
| `projection` | — | ✅ | the other websites authorised to display this site: checks a website's `/.well-known/polis-projection`, then signs and withdraws `projection` attestations ([`spec/attestation.md`](../signet/spec/attestation.md) §4.2). Bash has no `attest` command, so a bash user authorises a display by hand against that section, and so also gets no warning when the website's domain is a registered polis site of its own (`GET /v1/sites/check?domain=` answers that by hand). The reverse check, in `register`, is in both |
| `recover` | — | ✅ | `recover sign` signs a sign-in recovery challenge with the key you hold, under the `polis-recovery` namespace. ⭐ **Not a parity gap worth closing** — it is a convenience over `ssh-keygen -Y sign -n polis-recovery`, which the setup screen shows and which works with the same key, so a bash user signs by hand |
| `site` | — | ✅ | `site set author-name` / `site set language` / `site set avatar` edit `.well-known/polis` through the lossless writer; `site rewrite-unsigned` is the escape hatch for a signed file a newer polis wrote. ⭐ **Not a parity gap worth closing for the edits** — bash edits the document with `jq`, which already keeps every member. ⚠️ **The escape hatch has no bash counterpart** — bash's one refusing writer (tags) points at the Go CLI's: see *Signed files a newer polis wrote — refused, never re-signed* below. ⚠️ **`site set theme` has no bash counterpart**: it runs the API's theme switch in-process (the action layer's one implementation, with its refusals of a reserved theme and of one the site's shape cannot draw). A bash user edits `active_theme` in `.polis/bundles/registry.json` by hand and runs `polis render`, which none of those checks guard. ⚠️ **`site set fonts` / `widget` / `following-latest` / `hosting` have no bash counterpart, and setting them by hand does nothing for bash**: they are read by the Go v5 renderer only, and bash has no v5 renderer |
| `serve` | — | ✅ | webapp-only; **not a divergence** — bash has no HTTP server by design |
| `validate` | — | ✅ | site verification — per-URL JSON records, index consistency across all four entry types. Bash has no counterpart, so a bash user checks a record by hand against [`spec/attestation.md`](../signet/spec/attestation.md) §9. ⚠️ **Judge and Patrol are Go-only hosted actors**; their checks of registration attestations and retired-key resolution have no bash surface to diverge from |

**Twelve Go-only commands** (eleven, not counting `serve`). **Zero bash-only commands.** bash is a strict subset.

## Behavioural divergence within shared commands

### Smaller divergences in shared commands

| Command | bash | Go |
|---|---|---|
| **Flag position** | a command's own flags anywhere, and `--` is not special. ⚠️ The global `--json` only first or last | flags and arguments in any order, for every command; `--` ends the flags |
| **An unknown flag, or an argument too many** | ⚠️ **depends on the command.** `post`, `republish` and `comment` refuse both (`INVALID_INPUT` under `--json`), as they refuse a second address for a comment, and nothing is written. `init`, `discover`, `rebuild`, `render` and `rotate-key` refuse an unknown flag. The others still ignore one: `clone` takes it as an argument, and ignores it after the ones it needs; `register`, `unregister` and `notifications` skip it; the rest never look | ✅ an error for every command: exit `1`, nothing done, and `invalid_request` under `--json` |
| `post <file> --license <terms>` | ❌ **refuses `--license`, on either side of the file**, pointing at the Go CLI, and publishes nothing: it has no such flag. State a post's terms with the Go CLI | ✅ publishes under the terms named, on either side of the file |
| `comment` | `comment <file> [<reply-to-url>]` and `comment - <url>` (stdin); signs, publishes and sends the blessing request in one step (`cmd_comment`) | `comment draft <url>` · `sign <id>` · `send <id>` · `list` · `sync` (`pkg/cmd/comment.go`). `sign` signs, publishes and sends the blessing request, through the same send as the API's comment create; `send` sends a pending comment again (after a failed send, or once the site is registered); `sync` only checks status. Drafting is a separate step, and there is no stdin form |
| `post` from stdin | `polis post - [--filename] [--title]` | ❌ a file argument only |
| `post` and git | ❌ stages nothing (automatic `git add` was removed from every command in 0.11.0) | ❌ stages nothing either. ⭐ **Not a divergence** — git automation is a post-publish hook (`.polis/webapp/hooks/`), which only the web app runs on publish; neither CLI's `post` runs one |
| `post`: the title | the first level-one heading (`# `) **anywhere** in the file; with none, the file name, title-cased (`extract_title`) | the **first non-empty line**: a heading of any level gives its text (no `#`s, no closing `#`s); any other line is the title, cut at 60 characters |
| `post`: what it prints | `Moved original file into the site`, and nothing about a skipped discovery-service step. Not ported to bash | names the file it moved and where it went, and says in one line when it skipped registering the post (no `POLIS_BASE_URL` yet, or the Discovery Service off). A skipped emit is a log record, written to `POLIS_LOG_FILE` and never to the terminal |
| `post` and `republish`: the Discovery Service does not answer | gives up after 10 seconds, and says the post is published but not announced and that republishing it with a change announces it. Keeps no list of such posts. Not ported to bash | gives up after 10 seconds, says the same, and keeps a list of the posts it could not announce, which `polis register` announces; `--json` says what happened, as `discovery` |
| `comment`, `follow`, `unfollow`, `unpublish`: the Discovery Service does not answer | gives up within 15 seconds in all and says what is not announced, and what announces it: republishing the comment with a change, or the Go CLI's `polis register` (a follow), `polis unfollow <url>` (an unfollow) or `polis unpublish --url <url>`. Keeps no list. `comment` exits `0`: the comment is published. Not ported to bash | gives up after 10 seconds, says the same, and keeps a list, which `polis register` sends; `--json` says what happened, as `discovery`. `comment sign` exits `1` when the comment was not sent |
| `post` and the site's terms | ❌ a new post carries no `license:` block, even on a site that states terms; there is no `--license` | ✅ stamps the site's terms (or `--license`) into the post's signed frontmatter |
| `init`: the author's name | ⚠️ publishes git's `user.name` (or `Unknown`) as `author_name` without asking. Not fixed in bash yet | asks for it in an interactive terminal, nothing pre-filled; otherwise only `--author`, never a name from the machine |
| `init` flags | `--site-title` plus path flags (`--posts-dir`, `--comments-dir`, `--keys-dir`, `--versions-dir`, …) | `--site-title` `--author` `--email` `--theme` `--license`; no path flags — paths are fixed by the bundle |
| `init`: `.nojekyll` and `.env` | ✅ writes an empty `.nojekyll` (a correctness fix: without it a bash site pushed to GitHub Pages lost `.well-known/` and `.versions/` to Jekyll). ❌ writes no `.env` (it writes a `.env.example` instead); not ported to bash | ✅ writes an empty `.nojekyll`, and a `.env` (mode `0600`, only when absent) recording `POLIS_BASE_URL` when it is set |
| `init`: the Discovery Service | says nothing about it. Not ported to bash | ✅ prints one line naming the Discovery Service the site will use (`https://ds.polis.pub` unless `DISCOVERY_SERVICE_URL` names another), what publishing sends it (the site's address, its key, a notice of each post) and what that gives (comments, notifications, the directory), that the pages load nothing from polis.pub until the widget is turned on (`polis register` offers to; `polis site set widget on`), and how to run with no Discovery Service (`DISCOVERY_SERVICE_URL=none`), and asks nothing; `--json` names it as `discovery_service` (`null` when off) |
| `init`: polis.pub's widget | ⚠️ unchanged: a site bash makes is on the unsupported blog (v3) shape, which the widget setting does not reach, so its pages carry whatever their templates load, as before. Not ported to bash | ✅ a new site starts with the widget off (`"widget": "off"` in `.polis/bundles/registry.json`): its pages load nothing from polis.pub until the owner turns it on |
| `register`: offering Follow and reply | asks nothing about the widget. Not ported to bash, for the same reason | ✅ on a site whose widget is off, at its first registration with a Discovery Service, asks at a terminal whether to turn it on, naming the script; under `--json` or with no terminal it asks nothing and says how |
| `tag apply`: a name it changes | stores the normalised name and says only `Tagged … with '<stored>'`. Not ported to bash | ✅ also says, in one line, that it stored a different name from the one given; `--json` adds `requested`, the name as given |
| `index --json` | `{version, posts, comments}`; entries of any other type dropped | envelope with `data.entries` and `data.count`, every type |
| `blessing grant` / `deny <ref>` | `<ref>` is a full version or a **short hash** (prefix/suffix match); grant also checks the comment URL is reachable first | `<ref>` is the full version or the comment URL — no short hashes, no reachability check. Both resolve the pending request from it before telling the Discovery Service |
| `blessing sync` | ⛔ **deprecated**: refuses with `DEPRECATED`. It asked the Discovery Service for blessings whose *actor* is this site, and a blessing's actor is the commenter, so it rebuilt `blessed.json` from the wrong set. The fix needs stream pagination, which bash does not have, so the command was retired instead | ✅ reads the site's own `blessing.granted` stream events |
| `rebuild --comments` and `blessed.json` | leaves `blessed.json` unchanged (it used to replace it using the same wrong read as `blessing sync`) | ✅ reconciles `blessed.json` |
| `blessing requests` | no longer runs a blessing sync first (it wrote the same wrong set on every call) | lists requests only |
| `blessing beseech` | ✅ re-requests a **pending** blessing. ⚠️ For a **denied** one it says it is re-submitting, but it only re-registers the comment, and the Discovery Service returns the denial unchanged: a denied comment cannot be re-requested | ✅ sends a **pending** comment signed on this site again, found by its full version (no short hashes), as `comment send` does; any other version is refused with `NOT_FOUND`, contacting nothing. ⚠️ A **denied** comment cannot be re-requested by either, because the Discovery Service returns the earlier denial unchanged; `republish` signs a new version |
| `unpublish` | asks nothing, has no `-y`, and goes ahead under `--json`; posts only | asks for confirmation; `-y` / `--yes` skips it, before or after the path; ⛔ under `--json` refuses without `-y`; posts and comments |
| `discover --since <date>` | ✅ | ❌ (only `--author`) |
| `discover`: where it reads | always each followed site directly: its `.well-known/polis` (`last_published`), then its `index.jsonl`, posts and comments | the Discovery Service's stream (posts and comments); with `DISCOVERY_SERVICE_URL=none`, or when the Discovery Service does not answer, each followed site's `index.jsonl`, posts only, bounded per site and per run, into the same feed cache the web app reads |
| `notifications clear` | ❌ (`list` only) | ✅ |
| `notifications list` | reads `.polis/notifications.jsonl`, which holds only `version_pending`, the one notification bash records | reads the activity about you that the web app's sync records (comments, blessings, followers; the newest 500). Not ported to bash and runs no sync ([command reference](user/command-reference.md#polis-notifications)) |
| `render` and `site/custom.css` | ❌ writes `styles.css` from the theme alone, so a site's own CSS is dropped on a bash render. Not fixed in bash: the site's own CSS is set only through the web app | ✅ every writer of `styles.css` appends `site/custom.css` after the theme ([content system](../general/concepts/content-system.md#the-sites-own-css--sitecustomcss)) |
| `follow` blessing | ⛔ **blesses nothing.** The follow is saved and announced, and comments the author already has waiting keep waiting: `polis blessing requests`, then `blessing grant`, decides them. Accepted: deciding them takes a policy evaluator, which bash does not have, and blessing them all would overturn denials the owner made. ⚠️ It still prints "No unblessed comments found from this author", and `comments_found` is `0`, whatever is waiting | ✅ blesses only what the site's policies bless, through `following.FollowWithBlessing`, the web app's own path |
| `unfollow` denial | denies **every** comment from the author that `blessed.json` lists, consulting no policy. Accepted, for the same reason | ✅ denies only what the site's policies no longer bless once the author is unfollowed, through `following.UnfollowWithDenial`, the web app's own path; a site whose rules still accept the author's comments (a `review … from all` rule, say) denies none |
| `publish`, `republish`, `tag`, `follow`, `unfollow` | each writes on its own | ✅ `publish`, `republish` and `tag` run the same operation the site's API serves, in process, with no server: the same signed files and the same render (incremental on the stream shape, the whole site on v5, none on the blog shape), so a `tag` change now re-renders the site's tag pages. `follow` and `unfollow` run the same function the API's follow does. ⭐ Neither CLI runs a post-publish hook |

### Rosie

Neither CLI switches Rosie on. Interactive Go `polis init` says she is off and how to switch her on; bash
`init` says nothing about her. Rosie runs only inside the web app's server sync, so a grant written by either
CLI would switch on a helper that may never run. Someone who runs the web app switches her on with `agent.set_rosie` (`POST /v1/agents/rosie`, owner only); the owner app's
**enhance › Agents** shows whether she is on. Bash has no `attest` command and never rewrites
attestation records, so it cannot drop a grant's `withdrawn_by` pointer. ⚠️ **Bash never writes the
marker either**: bash blessing writes append with `jq`, which keeps unknown entry keys, but bash clears the
list's signature on write — a marked list touched by bash is unsigned afterwards, with its markers intact.

### `clone`

| Aspect | bash | Go |
|---|---|---|
| `.well-known/polis` stored verbatim | ✅ | ✅ *(fixed — it was being re-serialized, dropping `bundles`, `license` and `public_key_messages`)* |
| Comments downloaded | ✅ | ✅ *(fixed — the download loop filtered on type `post`)* |
| `license` carried | ❌ | ✅ found by **pointer**, never by convention |
| `.well-known/did.json` carried | ❌ | ✅ |
| Content dirs resolved from the bundle | ❌ hardcodes `content/pub.polis.core` | ✅ |
| `tag` / `attestation` carried | ❌ | ✅ when the source enumerates them in `index.jsonl`. A source that carries no line of a type is still reported in `not_enumerable` — a site with no tags and a site running an older CLI are indistinguishable over HTTP |
| A source-supplied path that would land **outside** the clone folder | ✅ refused, but **not named**: an entry path lands in the generic `errors` count beside a failed download, and the optional `.versions` / `.html` paths derived from it are not counted at all | ✅ refused, **named**: `rejected_paths` in `--json`, *"Refused (would write outside the clone folder)"* in human output. Either way the rest of the clone continues |
| Which paths are checked | the index entry path (and the `.versions` / `.html` paths derived from it) — **the only remote-supplied paths bash uses** | every remote-supplied path: index entries, each `bundle.json` location, a bundle's own name and each type's `dir`, the `blessed.json` / `following.json` paths those resolve to, the `license` pointer, `.well-known/{polis,did.json}` |

⚠️ **The second row is a consequence of the row above it, not a second gap.** bash fetches fixed paths
and never reads a foreign site's bundle declarations, so the declaration-supplied paths do not exist for
it to check. What both refuse: an absolute path, one that climbs out with `..`, and one that would leave
through a symlink already inside the target.

**Consequence:** a bash clone cannot be checked for licence signatures, and `polis validate <path>`
(Go-only anyway) will report more `not_applicable` families against one.

### `rebuild`

⭐ **Bash was the correct implementation until the Go rebuild was fixed.** Its
`rebuild_index()` walks content, reads `type:` from each file's frontmatter, and
writes both post and comment entries — one walk, every type, one write. The Go
port walked `post/` only and overwrote the whole file, deleting every comment
entry, in a third entry schema the site's own integrity check rejected.

Go's rebuild is now correct **and ahead**. They diverge in four ways:

| Aspect | bash | Go |
|---|---|---|
| Content types indexed | post, comment | post, comment, **tag, attestation** |
| What a partial flag touches | `--posts` rewrites the post and comment lines from both dirs and carries every other line through | each flag rebuilds **only its own type's entries** and preserves every other line byte-identically |
| Flags | `--posts` `--comments` `--notifications` `--all` | adds `--tags` `--attestations`; `--notifications` is a deprecated alias for `polis notifications clear` and is no longer part of `--all` |
| Content dirs | hardcodes the default layout | resolved from the bundle pointer |

**Consequence:** bash does not index tags or attestations, and its tag commands
do not refresh the index — but a bash rebuild (and so bash `rotate-key`, which
calls it) **preserves the lines it does not produce**, so it no longer
un-publishes what the Go CLI indexed. *(Earlier versions truncated the
file and dropped them.)* A tag edited or deleted with bash
leaves its index line stale until a Go write, a Go `rebuild`, or Medic on a
hosted site brings it back in line.

⚠️ **This is a divergence, not a bug to port.** the
entry to make here is that it is now the *behind* implementation for this
command, where it used to be the reference.

### `rotate-key`

⭐ **Parity was KEPT here, deliberately, and that decision is the interesting part.**

Every polis site publishes a key history — `public_key_history` in
`.well-known/polis`, one entry per key, each carrying the previous key's signature over the handover —
so that a rotation stops making everything the site ever signed unverifiable. There are **three**
rotation implementations (the Go CLI, the webapp handler, and bash), and **all three append**.

⛔ **The first proposal was to make bash `rotate-key` REFUSE. That was reversed, and the
reasoning is the reason this section exists.** `snap-off-architecture.md` points a third party at bash
and says *"build a new one on the same file format."* **If the reference implementation does not
maintain a key chain, the reference says a key chain is not part of the protocol** — and anyone
building from it inherits the gap. A refusal would have fenced off the very implementation that
demonstrates the format is implementable without Go.

It turned out to be cheap: `cmd_rotate_key` already computed everything an entry needs — the
transition signature, the timestamp, and both keys — and `update_wellknown_pubkey` already edited the
identity document with `jq`. The append is one more expression in a helper that already existed.
`cmd_init` writes the genesis entry in the same `jq -n` that builds the document.

| Aspect | bash | Go |
|---|---|---|
| Appends to `public_key_history` on rotation | ✅ | ✅ |
| Writes the genesis entry at `init` | ✅ | ✅ |
| Chain verifies with the other implementation's verifier | ✅ **asserted by a test** | ✅ |
| Writes `id_ed25519.old` | ❌ *(retired)* | ❌ *(retired)* |
| `--delete-old-key` | ❌ *(retired)* | ❌ *(retired)* |
| Rebuilds `.well-known/did.json` after rotation | ❌ **removes it** | ✅ republishes, with retired keys in `verificationMethod` |
| `preview` verifies a post signed **before** a rotation, through the published chain | ❌ current key only | ✅ current key first, then the key the chain resolves for the artifact's claimed `published:` |
| Carries the Discovery Service's rotation **witness** in the new entry | ❌ discards it | ✅ |

⚠️ **Accepted divergence: bash neither PUBLISHES nor READS witnesses.** Bash
registration sends no `metadata.artifact_hash`, ignores the `witness` the Discovery Service returns
from content registration and from key rotation, and writes no witness set or `witnesses` pointer.
Its `preview` reports no witness axis. **Nothing breaks:** a witness is never required, so a
bash-published or bash-rotated site is simply unwitnessed — a weaker claim, stated as such by any
verifier — and the chain bash writes stays byte-compatible (`witnesses` is omitted when empty). Left
behind deliberately: publishing witnesses correctly needs a merge that
never removes a record, which is Go code rather than a `jq` expression. The Go CLI and webapp carry
it; the format is in `docs/signet/spec/witness.md`.

⚠️ **Accepted divergence: bash `preview` READS no key history.** Bash *writes* the
chain correctly — the row above is about *reading* it. `cmd_preview` verifies against the site's
current `public_key` only, so after a rotation it reports every earlier post as a signature failure,
which the Go CLI's `preview` and `validate` do not. Left behind deliberately:
resolving a retired key means verifying every handover signature in the chain before trusting an
entry — real verification code, not a `jq` expression. ⭐ The format stays implementable from bash;
this is a missing *reader*, and `docs/signet/spec/key-history.md` §4 carries the rule.

⭐ **The parity claim is tested, not asserted.** `cli-go/pkg/site/testdata/bash_rotated_wellknown.json`
is real output — `polis init` plus two `polis rotate-key` runs against the bash `polis` script, captured
verbatim — and `TestChainProducedByTheBashCLIVerifiesHere` requires the Go verifier to accept it. The
two maintain the chain through completely different code (a `jq` filter and a Go struct), so nothing
short of that would catch a drift in field names, ordering, or timestamp formatting.

**The first accepted gap: `did.json`.** bash removes the document rather than rebuilding it, because it
has never written that file and projecting a JWK out of an OpenSSH key in bash is not worth the
parity. Removal stays correct — the document is derived, so `polis did --write` rebuilds it, and an
absent document fails honestly where a stale one answers `200` with a retired key. ⚠️ **A tenant
rotated with bash will therefore have no DID document until someone republishes it**, which Judge's
key-head check reports and Medic heals on the hosted fleet.

**The second accepted gap: the follow file and the blessing list.** Neither carries a signing time, so
each verifies against the current key only. Go re-signs both at rotation, and only if each verified
under the old key. bash has no signing path for either file (Go's canonical JSON is not reproducible in
`jq`), so it **removes** the signature instead, as every bash write of these files already does. The
file then reads `unsigned`, which reports OK, and the next follow or bless through Go signs it again.
⚠️ **bash cannot check the old signature first**, so unlike Go it cannot keep an already-failing file
failing — the same limit as every other bash write of these files.

⚠️ **`cmd_rotate_key` calls `cmd_rebuild --posts`,** so the `rebuild` divergence above applies to a
bash rotation on a site with tags or attestations: their index lines are carried through untouched,
not refreshed.

### `republish` and `post` — licence terms are refused

bash rebuilds a post's frontmatter from a fixed field list on republish, so it cannot carry a
`license:` block through. Rather than drop the author's signed terms and re-sign a post that would
still verify, **bash `republish` refuses a post with a top-level `license:` key** (`UNSUPPORTED_CONTENT`)
and points at the Go CLI, which preserves the block. bash has no `license` command, so this only
arises on a site whose terms were set with the Go CLI or the web app.

The same check covers a **comment**: the refusal runs before `republish` tells a post from a comment,
so an edited comment that carries a `license:` block is refused too (the message says "post").
The Go CLI, the web app and `/v1` re-sign an edited comment with the block it was published under,
byte for byte; they do not re-resolve it to the site's current terms, and a comment published with
none gets none. bash comments without terms republish as before.

**bash `post` refuses a source that states its own terms the same way**: a top-level `license:` key
in the source's frontmatter, from a file or from stdin, is answered with `UNSUPPORTED_CONTENT`
pointing at the Go CLI, and the source is left where it was. Publishing it would drop the author's
per-work terms without a word. bash is not taught to carry the block.

### `post --path` and `republish --path` — a post's chosen address: parity kept

⭐ **Both CLIs write a post at its author's address the same way**: `polis post <file> --path /writing/my-post`
writes the source at `content/pub.polis.core/post/writing/my-post.md` with a signed `path:` frontmatter line, and
`polis republish <post> --path /x` moves it (a new signed version; the old source removed; its version history moved
with it, the moving version recording `MOVED_FROM=<old source>`; `--path default` returns it to its date folder).
Both apply the same rules (at least two parts, lowercase letters, digits, dots, dashes, underscores, not one of the
site's own addresses, not an 8-digit first part, no file or script extension) and refuse a path another post holds
or held. Both rebuild the index's `previous` (earlier source paths) from the `MOVED_FROM` lines, so an index rebuilt
from disk keeps them. ⚠️ **A plain `republish` keeps the post's `path:` line in both**: bash used to rebuild the
frontmatter from the fields it knew, which would have dropped it.

Both CLIs also sign a comment only against the **signed source**: a page address it is given (`/posts/<date>/<slug>.html`,
the legacy `.md` form, `/comments/…`, or a post's own address) becomes the source under `content/pub.polis.core/`,
and an address naming no post or comment is refused.

Small differences: the Go CLI also accepts a post's address (`/writing/my-post`) as the post to republish, and when
returning a post to its date folder picks a fresh name if the old one is taken, where bash refuses.

### Signed files a newer polis wrote — refused, never re-signed

The Go writers of the six signed JSON types **refuse** to rewrite a file carrying a member they do not
recognise ([signing base §6.2](../signet/spec/signing-base.md)). bash edits with `jq`, which keeps
every member, so it never drops one — and it splits by what it does next:

| File | bash | Consequence |
|---|---|---|
| `following.json`, `blessed.json` | edits with `jq`, then `del(.signature)` | ✅ **safe** — preserved and unsigned asserts nothing |
| tag files (`polis tag apply/remove`) | **refuses**, naming the members, before any edit — the same rule and wording as Go | ✅ **resolved** — it used to keep the member with `jq` and re-sign over its own field list, putting a signature on a file carrying content the signature did not cover. bash has no `site rewrite-unsigned`; the refusal points at the Go CLI's |

## The policy, and why it is not just neglect

Core logic lives in `cli-go/pkg/`, which the webapp imports. A capability implemented there is
available to the CLI, the bundled binary and the web UI at once. The same capability in bash would
be a fourth copy that nothing else can call — and the rule *create no new copies* exists
because copies drift silently.

`polis validate` is the clearest case: it runs the **actors' own predicates** from
`cli-go/pkg/sitecheck`, the same code Patrol and Judge run in production. A bash reimplementation
would be a second opinion that agrees until it doesn't, which is worse than not having one.

So bash falls behind **deliberately**, on capability. It does not fall behind on correctness.

## ⚠️ For developers: bash is a reference implementation, not just a legacy artifact

Two of the three `clone` bugs fixed in the Go CLI, and the `rebuild` bug described above, were
**regressions introduced by the Go port** — bash had them right. When changing a command that exists
in both, read the bash implementation first. It is often the older, more carefully-worn path. The Go
`rebuild` fix did exactly that: bash's `rebuild_index()` is the working reference the Go contributor seam was
designed against.

The reverse check still applies in its original direction: **when touching `cli-go/` or `webapp/`,
check the bash CLI's `polis` script (`cmd_*`) for parity and flag divergence.** This document is where a
newly-accepted divergence gets recorded.

## When bash is still the right tool

- No Go toolchain, no binary for your platform, and you can read the script you are running
- Auditing what the CLI does without compiling anything — it is one readable file
- Systems where a 10,000-line bash script with `jq` is easier to justify than a ~21 MB binary

## Installing the bash CLI

> You don't need this for the Go CLI ([installing it](user/command-reference.md#installation)). ⚠️ The bash CLI makes only old-style (v3) sites, and can't render one until you give
> it a theme; start a new site with the Go CLI. What else it lacks is in [implementation parity](#command-matrix).

### Prerequisites

- **OpenSSH 8.0+** (for Ed25519 signing with `-Y` flag)
- **jq** (JSON processor for index management and JSON mode)
- **curl** (for API communication with Discovery Service)
- **sha256sum** or **shasum** (for content hashing)
- **git** (optional, for version control integration)
- **pandoc** (optional, required only for `polis render` command)

### Install Dependencies

```bash
# Linux (Debian/Ubuntu)
sudo apt-get install openssh-client jq curl coreutils git
sudo apt-get install pandoc  # Optional: for polis render

# macOS
brew install openssh jq curl coreutils git
brew install pandoc  # Optional: for polis render
```

### Install polis CLI

```bash
# Option 1: Add the directory holding the polis script to PATH (quick start)
export PATH="/path/to/dir-containing-polis:$PATH"

# Option 2: Create symlink
sudo ln -s /path/to/polis /usr/local/bin/polis

# Verify installation
polis --help
```

### Option 3: Copy to your content repository

For production use, copy the CLI tools directly into your content repository. This keeps your site self-contained—CLI versions are locked to your content, and everything deploys together.

```bash
# Create your content repository
mkdir my-site && cd my-site
git init

# Copy the CLI script (and, optionally, the upgrade script) into it
mkdir -p bin
cp /path/to/polis ./bin/
cp /path/to/polis-upgrade ./bin/

# Initialize your site
./bin/polis init

# Add bin/ to .gitignore if you don't want to version the CLI
# Or commit it to lock the CLI version with your content
```

**What to copy:**
- `polis` — Main CLI
- `polis-upgrade` — Upgrade script (optional)
- a `themes/` directory **beside the `polis` script**, if you want `init` to install themes from it — bash `init` copies themes from `<script dir>/themes` into `.polis/bundles/pub.polis.core/themes/` and warns if there is none

**Why this approach:**
- Your site is fully self-contained
- CLI version is locked to your content (no surprise breakage from updates)
- Works offline after initial setup
- Easy to deploy—just push your repo
### Troubleshooting

#### "ssh-keygen: command not found"
Install OpenSSH client (see *Prerequisites* above).

#### "jq: command not found"
Install jq JSON processor (see *Prerequisites* above).

#### "pandoc is required for rendering"
Install pandoc to use `polis render`: `apt install pandoc` (Linux) or `brew install pandoc` (macOS). The Go CLI renders without it.

## Bash-only forms

What the bash CLI has that the Go CLI does not. Each is a form of a shared command.

### Publishing from stdin

The Go CLI reads a file and has no `-` form and no `--title`.

You can pipe content directly to `polis post` and `polis comment` without creating temporary files:

```bash
# Basic usage
echo "# My Post" | polis post -

# Specify filename
echo "# My Post" | polis post - --filename my-post.md

# Specify title
echo "Content without heading" | polis post - --title "My Title"

# Both options
echo "Content" | polis post - --filename post.md --title "My Title"

# From file redirect
polis post - < draft.md

# From curl
curl -s https://example.com/draft.md | polis post -

# From heredoc
polis post - << 'EOF'
# My Post
Content here
EOF

# Piping with preprocessing
grep -v "^Draft:" draft.md | polis post - --filename final.md
```

**Options:**
- `--filename <name>` - Specify output filename (default: `stdin-TIMESTAMP.md`)
- `--title <title>` - Override title extraction

**For comments:**
```bash
# Comment from stdin
echo "# My reply" | polis comment - https://bob.com/posts/original.md

# With filename
echo "# Reply" | polis comment - https://bob.com/post.md --filename my-reply.md

# With title override
echo "Content" | polis comment - https://bob.com/post.md --title "My Reply"
```

**JSON mode:**
```bash
echo "# Test" | polis --json post - --filename test.md | jq
```

### `render`: the embedded source

Each HTML file the Bash CLI renders ends with the source's frontmatter in an HTML comment:

```html
<!--
=== POLIS SOURCE ===
Source: https://alice.example.com/posts/20260106/hello.html
title: Hello World
published: 2026-01-06T12:00:00Z
current-version: sha256:abc123...
signature: U1NIU0lH...
=== END POLIS SOURCE ===
-->
```

Only the frontmatter is included, not the body. To verify a post, fetch its signed source under
`content/` — see [Signature Verification](user/command-reference.md#signature-verification).

### `render`: snippet markers

By default, `polis render` injects hidden markers around snippet content to enable in-browser snippet editing in the webapp. Each snippet inclusion (`{{> snippet-name}}`) is wrapped with:

```html
<!-- POLIS-SNIPPET-START: global:snippet-name path=snippet-name -->
<span class="polis-snippet-boundary" data-snippet="global:snippet-name"
      data-path="snippet-name" data-source="global" hidden></span>
<!-- actual snippet content -->
<!-- POLIS-SNIPPET-END: global:snippet-name -->
```

**Marker behavior:**
- The hidden `<span>` provides a DOM anchor for JavaScript without affecting layout
- `data-snippet` contains the snippet identifier (source:name format)
- `data-path` contains the snippet path as written in the template, without its `global:`/`theme:` prefix
- `data-source` indicates "global" (from `site/snippets/`) or "theme" (from theme)
- Nested snippets each get their own markers, creating a hierarchy

**Disabling markers:**

For production deployments or when you want clean HTML without markers:

```bash
polis render --no-markers
```

This is useful for:
- Production builds where markers are unnecessary
- Debugging template output without extra HTML
- Compatibility with strict HTML validators


## Related

- `docs/cli/README.md` — architecture and build targets
- `docs/cli/user/command-reference.md` — full command documentation
- `docs/general/concepts/content-system.md` — **the `index.jsonl` entry schema**, which both
  implementations write

⚠️ **Neither CLI moves a site in place.** The Go CLI's `polis branch` continues one at a new address, and bash has no counterpart (see `branch` above).
