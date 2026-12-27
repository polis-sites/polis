# The polis CLI reference

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) — *Kind* [Reference](../../README.md#kinds-of-page) — *Component* [CLI](../README.md) — *Code* [`cli-go/pkg/cmd`](../../../cli-go/pkg/cmd)

> **Note:** This reference covers both CLIs. The **Go CLI** is the recommended choice: it ships as a single binary and has every command below. The **Bash CLI** is a maintained subset of the Go CLI (its release version tracks the Go CLI's): it has some of the commands, and differs in a few shared ones — each section says where. The full record of divergence is [implementation-parity.md](../implementation-parity.md). For the webapp (local web interface), see [../../webapp/user/user-manual.md](../../webapp/user/user-manual.md).

Command-line tool for managing decentralized social content with cryptographic signing and version control.

## Installation

One line installs `polis`, the command line with the web app (`polis serve`) included, after checking the release's
signature ([what it checks](../../general/security/SECURITY.md)):

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
polis version
```

By hand: download `polis-full` for your system from the [releases page](https://github.com/polis-sites/polis/releases),
check it the same way, and put it on your `PATH` as `polis`. The same page has the command line alone (`polis`, without
`serve`) and the server alone (`polis-server`) for anyone who wants a smaller program.

The bash CLI, a maintained subset of this one, installs differently: see [implementation parity](../implementation-parity.md#installing-the-bash-cli).

## Quick Start

```bash
mkdir my-site && cd my-site
export POLIS_BASE_URL="https://your.domain"   # where the site will live
polis init                                    # makes your key and the site's files, here
echo "# Hello World" > hello.md
polis post hello.md                           # signs it, moves it into the site and makes its pages
```

Then upload the folder to your host, without `.polis/` (it holds your private key) and `.env`, and run
`polis validate https://your.domain`. The rest of this page is the detail.

## Every command

Each name links to its section. `polis <command> --help` prints the same, with every flag.

| Command | What it does |
|---|---|
| [`init`](#polis-init) | Make a site here: your key, its files and its first pages |
| [`post`](#polis-post-file) | Sign a markdown file and publish it as a post |
| [`republish`](#polis-republish-file) | Publish a changed version of a post or comment |
| [`unpublish`](#polis-unpublish-path) | Take a post or comment down, keeping it as a draft |
| [`comment`](#polis-comment) | Write, sign and send a reply to someone's post |
| [`preview`](#polis-preview-url) | Read a post or comment anywhere, with its signature checked |
| [`extract`](#polis-extract-file-version-hash) | Get back an earlier version of a file |
| [`render`](#polis-render---force) | Draw the site's pages again |
| [`rebuild`](#polis-rebuild) | Rebuild the content index from the files |
| [`index`](#polis-index---json) | Show the content index |
| [`blessing`](#polis-blessing) | Review the comments waiting on your posts |
| [`follow`](#polis-follow-author-url), [`unfollow`](#polis-unfollow-author-url) | Follow or stop following an author |
| [`discover`](#polis-discover) | See what the authors you follow have posted |
| [`notifications`](#polis-notifications) | What has happened that concerns you |
| [`dm`](#polis-dm) | Direct messages |
| [`tag`](#polis-tag) | Tag your own or others' content |
| [`license`](#polis-license) | Show or set the terms your work is offered under |
| [`attest`](#polis-attest) | Signed claims about others' work and identities |
| [`projection`](#polis-projection) | Authorise a website of your own to show this site |
| [`site`](#polis-site) | Your name, language, avatar, theme, fonts and widget |
| [`did`](#polis-did) | The site's `did:web` identifier and document |
| [`validate`](#polis-validate) | Check a site, a clone or one item: signatures, keys, index, policies |
| [`register`](#polis-register), [`unregister`](#polis-unregister---force) | Join or leave a Discovery Service |
| [`clone`](#polis-clone-url-target-dir) | Copy someone's site to read offline |
| [`rotate-key`](#polis-rotate-key) | Replace your signing key, keeping its history |
| [`branch`](#polis-branch) | Continue a site at a new address, from an export |
| [`recover`](#polis-recover-sign) | Sign a sign-in recovery challenge |
| [`actor`](#polis-actor) | For an operator: the signed list of the system actors it runs |
| [`serve`](#polis-serve-options) | The web app, on this machine |
| [`mcp`](#polis-mcp---site-address) | Let an agent on this machine use a site |
| [`about`](#polis-about), [`version`](#polis-version) | The site's settings, and the CLI's version |

## What the CLI does

The polis CLI enables authors to:
- Create and sign posts and comments using Ed25519 cryptography
- Keep a version history of every published file (`.versions/`), independent of git ([one limit](#polis-extract-file-version-hash))
- Publish content as static files with frontmatter metadata
- Render markdown to static HTML with customizable templates
- Request blessings from Discovery Services for authenticated comment discovery
- Automate workflows with JSON mode for scripting and CI/CD integration

### How it behaves

The **Go CLI** is the recommended CLI for new users. It implements all commands listed below, ships as a single binary, and needs no jq, curl, OpenSSH or pandoc. (Version history still calls the system
`diff` and `patch`, `cli-go/pkg/version/history.go`; `polis serve` is not in the command-line-only download.)

- Same `--json` flag for machine-readable output (the JSON shapes are not always the same as bash's — see [json-mode.md](json-mode.md))
- **Flags and arguments in any order**: `polis post a.md --license open` is `polis post --license open a.md`. `--` ends the flags, so an argument that starts with `-` goes after it: `polis dm send <url> -- "-5 degrees here"`. ⭐ **Nothing typed is ignored:** an unknown flag, a flag without its value, or an argument the command does not take is an error, exit `1`, with nothing done. `polis help <command>` is `polis <command> --help`
- The same signed file formats as the bash CLI: either one verifies what the other signed. The rest of a site differs. A bash-made site has only the old blog shape (v3), and Go's `polis validate` reports the parts bash doesn't write
- Download a pre-built binary from the [releases page](https://github.com/polis-sites/polis/releases), or build one from source ([how](../developer/packages.md))
- ⭐ **The same operations as the site's API.** `post`/`publish`, `republish`, `tag`, `follow`, `unfollow`, `comment` (signing) and `dm send` run the very operations a site's `/v1` API serves ([the reference](../../api/developer/reference.md)), in process on the local site, with no server: the same signed files, the same rendering, the same events (to `POLIS_LOG_FILE`, when it is set). They run no post-publish hook

⚠️ **The two CLIs do not have the same commands.** `actor`, `attest`, `branch`, `did`, `dm`, `license`, `mcp`, `recover`, `serve`, `site` and `validate` are Go only. Among the shared commands, `comment`, `init`, `post` (reading from stdin), `index --json`, `notifications`, `render` and `discover --since` differ; each section below says how.

## Directory Structure

> A real site toured file by file: [a polis site, file by file](../../general/guides/a-site-file-by-file.md).

After running `polis init`, your directory will contain:

```
.
├── .well-known/
│   ├── polis                    # Public identity: public key, key history, site title, bundle pointer
│   └── did.json                 # The same key as a did:web document
├── content/
│   └── pub.polis.core/          # The core bundle's signed source
│       ├── bundle.json          # Declares each content type's directory and public mount
│       ├── index.jsonl          # Content index (one JSON entry per line)
│       ├── post/
│       │   └── 20260106/        # Date-stamped directory (YYYYMMDD)
│       │       ├── .versions/   # Version history for posts in this directory
│       │       │   └── my-post.md
│       │       └── my-post.md   # The signed post
│       ├── comment/
│       │   ├── blessed.json     # Comments you have blessed on your posts
│       │   └── 20260106/reply.md
│       ├── follow/
│       │   └── following.json   # Authors you follow
│       ├── tag/                 # Tag files
│       └── license/             # Your signed terms, once you state some
├── posts/                       # The pages (the public mount), made by polis post and polis render
│   └── 20260106/my-post.html
├── license/                     # Your terms' pages, once you state terms
├── site/
│   └── snippets/
│       └── about.md             # Your About page: replace the placeholder text
├── policies/rules.jsonl         # Public inbound policy (DMs, comments)
├── index.html                   # Site index (generated by polis render)
├── about.html                   # The about page (v5 shape)
├── styles.css                   # Active theme's stylesheet (written on render)
├── v5.js                        # The v5 shape's page script
├── sitemap.xml
├── feed.xml                     # The v5 shape's Atom feed: the newest 50 posts, in full (written on render)
├── favicon.svg
├── og.png                       # The picture a link to the site shows
├── robots.txt, rsl.xml          # Your terms for crawlers, once you state terms
├── .gitignore                   # Keeps .polis/ and .env* out of git
├── .nojekyll                    # Empty: GitHub Pages publishes dot-directories (.well-known/, .versions/)
├── .env                         # Private — your settings (POLIS_BASE_URL); never published
└── .polis/                      # Private — never published (init adds it to .gitignore)
    ├── keys/
    │   ├── id_ed25519           # Private signing key (keep secret!)
    │   └── id_ed25519.pub       # Public verification key
    ├── policies/rules.jsonl     # Private inbound policy (empty by default)
    ├── render/v5-pages.json     # What each v5 page was drawn from, so a change renders only what it touches
    ├── storage-salt             # Private salt for the site's local hashes
    ├── dispatch/, logs/, webapp/  # Working state: events, logs, the web app's settings
    └── bundles/
        ├── registry.json        # Active theme and shape (a new site: pub.polis.shapes.v5)
        └── pub.polis.core/
            ├── shapes/          # Page templates (v5; v3 and v4 for sites still on them)
            ├── themes/          # Installed themes
            ├── posts/drafts/
            └── comments/        # drafts/, pending/, denied/
```

Content directories and public mounts come from `content/pub.polis.core/bundle.json`, not from fixed paths. (Output of `polis init` plus one `polis post`, Go CLI, with `polis license reserved` for the terms files.)

## Commands

### `polis init`

Initialize a new polis directory with keys and metadata.

```bash
polis init
polis init --site-title "My Awesome Blog"
polis init --site-title "My Blog" --license reserved     # Go CLI
```

Registering with the Discovery Service is a separate step, once the site is deployed: [`polis register`](#polis-register).

**Options (Go CLI):**
- `--site-title <title>` - Set a custom site title for branding (optional)
- `--author <name>` - Your name, as readers see it (omit it to be asked)
- `--email <address>` - Email address (optional)
- `--theme <name>` - Initial theme (default: one is picked at random, never a reserved one: `sols`, `stardust`, `elwood-signal` and `elwood-noise`)
- `--license reserved|open|none` - State terms without being asked (see [`polis license`](#polis-license))

**Options (Bash CLI):** `--site-title`, plus path overrides for the files it creates — `--keys-dir`, `--posts-dir`,
`--comments-dir`, `--snippets-dir`, `--themes-dir`, `--versions-dir`, `--public-index`, `--blessed-comments`,
`--following-index`. The Go CLI accepts none of the path overrides.

**Creates** (Go CLI; bash creates the same layout):
- `.polis/keys/` - Ed25519 keypair for signing
- `.polis/bundles/` - the bundle registry (active theme and shape) and the installed shapes and themes
- `content/pub.polis.core/` - the bundle declaration, `index.jsonl`, `comment/blessed.json`, `follow/following.json`
- `.well-known/polis` - Public identity document (includes a default avatar and the genesis entry of your key history)
- `policies/rules.jsonl` - Default inbound policy
- `site/snippets/about.md` - Your About page, with placeholder text to replace
- `.gitignore` - keeps `.polis/` and `.env*` out of git (if you already have one, those lines are added to it)
- `.nojekyll` (Go CLI) - an empty file that stops GitHub Pages running Jekyll, which would drop `.well-known/`
  and every `.versions/` directory
- `.env` (Go CLI, when `POLIS_BASE_URL` is set and the site has none) - records the address for later shells

**Your name (Go CLI, interactive only):** without `--author`, `polis init` asks for the name readers will see,
and uses it as the site's title too unless `--site-title` gives one. Nothing is pre-filled: pressing enter
states no name, and `polis site set author-name "Your Name"` adds one later. A non-interactive run states the
`--author` it was given, or none; it never takes a name from the machine.

**Terms (Go CLI, interactive only):** `polis init` also asks which terms your posts are offered under.
Nothing is pre-selected: pressing enter states no terms and prints how to state some later. A
non-interactive run with no `--license` states nothing. See [`polis license`](#polis-license).

**Your site's address:** if `POLIS_BASE_URL` is set, it must be the root of a domain (`https://example.com`), with no
path, query or credentials. `polis init` refuses anything else before it writes a file: a polis site lives at the root
of its domain, so for a folder on your website, use a subdomain. Both CLIs refuse it; a site that already exists is not affected.

**Rosie (Go CLI, interactive only):** the helper who approves or turns away comments using your own rules starts
off. `polis init` asks nothing about her and says how to switch her on. She works only while the web app runs
(`polis serve`): a site you only manage from the command line has no Rosie. The web app's **enhance › Agents**
shows whether she is on, and the owner switches her with the API's `agent.set_rosie` (`POST /v1/agents/rosie`,
owner only).

**Default Avatar:**
A default avatar is automatically generated during init with a random background color and white foreground. The avatar displays as a circle with the first letter of your handle. Change it with [`polis site set avatar`](#polis-site), or in the web app under *enhance* › *You* › *Avatar*.

### `polis post <file>`

Sign and publish a new post from a markdown file.

```bash
polis post my-post.md
polis post --filename hello my-post.md        # Go CLI: choose the published filename
polis post --license open my-post.md          # Go CLI: terms for this post only
polis post --path /writing/walks walks.md     # Go CLI: the post's address on the site
```

`--path` gives the post an address of your choosing instead of `/posts/<date>/<slug>.html`: the post above is at
`/writing/walks`, and its signed source at `content/pub.polis.core/post/writing/walks.md`.

Flags go on either side of the file: `polis post my-post.md --license open` is the same command. ⚠️ **The bash
CLI has no `--license`**: it refuses one, publishes nothing, and points here.

**What it does:**
1. Computes the SHA-256 hash of the canonicalized body (`current-version`)
2. Writes the frontmatter (title, published, generator, version history, and your terms if you state any) and signs it with your Ed25519 key
3. Writes the signed file to `content/pub.polis.core/post/YYYYMMDD/` and removes the original file
4. Starts its version history in the directory's `.versions/`
5. Appends an entry to `content/pub.polis.core/index.jsonl`
6. Makes the post's page and redraws the pages that list it (Go CLI; with bash, run `polis render`)
7. Registers the post with the Discovery Service, when one is configured

**If the Discovery Service does not answer**, `post` and `republish` stop waiting after 10 seconds. The post is
published on your site either way, and they say it is not announced. With the Go CLI,
[`polis register`](#polis-register) announces it; with bash, republishing it with a change does.

**Example output (Go CLI):**
```
[✓] Moved hello.md into the site, signed, as content/pub.polis.core/post/20260106/hello.md (it is no longer at hello.md; change it with: polis republish content/pub.polis.core/post/20260106/hello.md)
[i] The site has no address yet (POLIS_BASE_URL is not set): skipped registering the post with the discovery service. Once the site is deployed, set it in .env and run: polis register
Published: content/pub.polis.core/post/20260106/hello.md
Title: Hello
Version: sha256:282b4e19...
```

Comments are not published with `post` — see [`polis comment`](#polis-comment).

### `polis republish <file>`

Republish an existing file with updated content (creates new version).

```bash
# Edit your published file
vim content/pub.polis.core/post/20260106/my-post.md

# Republish with new version
polis republish content/pub.polis.core/post/20260106/my-post.md
polis republish posts/20260106/my-post.md      # Go CLI also accepts the public mount form

# Go CLI: take the new text from another file instead of editing in place
polis republish content/pub.polis.core/post/20260106/my-post.md new-text.md

# Go CLI: move the post to a new address, or back to the default one
polis republish content/pub.polis.core/post/20260106/my-post.md --path /writing/my-post
polis republish content/pub.polis.core/post/writing/my-post.md --path default
```

A post moved with `--path` keeps its history, and its old address leads to the new one.

**What it does:**
1. Generates a diff between the old and new body
2. Appends it to the `.versions` file
3. Updates the frontmatter with the new version hash and version history
4. Re-signs the file
5. Updates the file's entry in `index.jsonl` (no duplicate entry)
6. Registers the new version with the Discovery Service, as [`polis post`](#polis-post-file) does

**Version history:**
- Stored in a `.versions/` subdirectory beside the content file
- Example: `content/pub.polis.core/post/20260106/my-post.md` → `content/pub.polis.core/post/20260106/.versions/my-post.md`
- Bash reads the directory name from `VERSIONS_DIR_NAME` (default: `.versions`); the Go CLI always uses `.versions`
- Diffs are unified diff format (compatible with `diff`/`patch` tools); the Go CLI runs the system `diff` to make them

### Your About page

`site/snippets/about.md` is the site's About page: what a visitor sees when they open the site's mark. `polis init`
writes placeholder text there; replace it with a few lines of your own, in markdown, and run `polis render`. It isn't
signed. In the web app it is *enhance* › *Your site* › *About you*.

```bash
echo "Hi, I'm Alice. I write about cities and the people who build them." > site/snippets/about.md
polis render
```

On a site still on an old shape (v3 or v4), files in `site/snippets/` are also template fragments: see
[templating](templating.md).

### `polis comment`

Create a comment in reply to a post or another comment (nested threads). ⚠️ **The two CLIs have different
`comment` commands.**

**Bash CLI — `polis comment <file> [reply-to-url]`:**

```bash
# Reply to a post (the file is your reply, without frontmatter)
polis comment my-reply.md https://alice.example.com/posts/20260106/hello.md

# Reply to another comment (nested thread)
polis comment my-reply.md https://bob.example.com/comments/20260105/reply.md

# The URL can also be given with --reply-to; with neither, you are asked for it
polis comment my-reply.md --reply-to https://alice.example.com/posts/20260106/hello.md
```

What it does:
1. Adds `in-reply-to` frontmatter (with `url` and `root-post` fields)
2. Signs the comment and writes it to `content/pub.polis.core/comment/YYYYMMDD/`
3. Registers it with the Discovery Service and requests a blessing from the post's author. If the service does not
   answer, the command stops waiting after 10 seconds and says the author has not been sent it; republishing the
   comment with a change sends it

**Nested threads:** When replying to a comment (instead of a post), bash detects this and fetches the original post URL (`root-post`) from the Discovery Service.

**Go CLI — `polis comment draft | sign | send | list | sync`:**

```bash
polis comment draft https://alice.example.com/posts/20260106/hello.md
# Created draft: <id>  — write your reply in .polis/bundles/pub.polis.core/comments/drafts/<id>.md
polis comment sign <id>          # sign the draft, publish it and send it to the post's author for blessing
polis comment send <id>          # send a pending comment again
polis comment list [drafts|pending|blessed|denied|all]
polis comment sync               # check the blessing status of pending comments and file them accordingly
```

`comment sign` does what the web app and the API do when you write a reply: it signs the comment (it moves
to `comments/pending/`), publishes it on your site, and registers it with the Discovery Service with its
blessing request. If the send fails (the service is unreachable, or does not answer within 10 seconds) or your
site is not registered with the Discovery Service yet, the comment stays signed in pending and the command exits
`1`, naming `polis comment send <id>` to send it again (after `polis register`, for an unregistered site).
[`polis register`](#polis-register) also sends every comment the service did not answer about.

`comment sync` only checks: it asks the Discovery Service whether each pending comment has been blessed or
denied, and files it accordingly. It sends nothing. Once a comment is published,
`polis republish <comment path>` signs a new version and asks for the blessing again.

**Frontmatter structure:**
```yaml
in-reply-to:
  url: https://bob.com/comments/reply.md  # Immediate parent (post or comment)
  root-post: https://alice.com/posts/intro.md  # Always the original post
```

### `polis preview <url>`

Preview content at a URL (posts or comments) with signature verification.

```bash
# Preview a post (its signed source, not its page)
polis preview https://alice.com/content/pub.polis.core/post/20260105/hello.md

# Preview a comment before blessing it
polis preview https://bob.com/content/pub.polis.core/comment/20260105/reply.md

# JSON mode for scripting
polis --json preview https://alice.com/content/pub.polis.core/post/20260105/hello.md
```

The address must be `https://`, so a site on `localhost` can't be previewed; check it with
`polis validate` instead.

**What it shows:**
- Frontmatter metadata (displayed dimmed/greyed)
- Signature verification status (valid/invalid/missing)
- **Which key verified it** — if the site has rotated its key, a post signed before the rotation is
  checked against the key the site's published key history says was current at the post's
  `published:` time, and the output says so:
  ```
  [✓] Signature verified — against a RETIRED key, not the site's current key
      verified against a RETIRED key (epoch 0, current … → …), … CLAIMED signing time … — not against
      the key the site publishes now. The signing time is the artifact's own claim and nothing here checks it.
  ```
  The site's current key is always tried first. See [key-history §4](../../signet/spec/key-history.md).
- Content hash verification (valid/mismatch)
- **Whether a Discovery Service witnessed it** — read from the site's published witness set, with the
  witness's signature checked against the key its Discovery Service publishes:
  ```
  [✓] witnessed: a discovery service countersigned these bytes at 2026-09-13T12:00:01.500Z, so they existed by then …
  [i] unwitnessed: no discovery service countersignature covers these bytes. The artifact still verifies …
  [?] a witness is published for these bytes but could not be checked — …
  ```
  ⛔ **None of these is a failure.** An unwitnessed post is a weaker claim, not a broken one, and a
  Discovery Service that cannot be reached leaves the witness unchecked. **One thing is:** a witness
  the site publishes for these bytes that does **not** verify prints
  `[x] INVALID WITNESS: …` — the site is claiming testimony it does not have, and `polis validate`
  fails `content.witnesses` for it. If a post verified only
  against a **retired** key and its earliest witness is later than that key's retirement, a `[!]` line
  says the witness and the claimed signing time disagree. See
  [witness](../../signet/spec/witness.md).
- For comments: the in-reply-to URL
- The content body

**Use cases:**
- Preview a comment before blessing it
- Preview content before responding to it
- Verify content integrity and authenticity

**JSON mode:** See [json-mode.md](json-mode.md) for response format.

### `polis rebuild`

Regenerate the **content index** (`content/pub.polis.core/index.jsonl`) from the
signed content on disk.

```bash
# Rebuild the post entries
polis rebuild --posts

# Rebuild the comment entries and reconcile the blessing list
polis rebuild --comments

# Rebuild the tag / attestation entries
polis rebuild --tags
polis rebuild --attestations

# Rebuild every content type
polis rebuild --all
```

**Flags (combinable):**

- `--posts` — rebuild the `post` entries
- `--comments` — **two jobs under one flag:** rebuild the `comment` entries of `index.jsonl` from your
  comment files, **and** reconcile `blessed.json` (preserved when readable, recovered only when missing —
  see below). They are different files with different rules; they share the flag because both are "comments"
- `--tags` — rebuild the `tag` entries
- `--attestations` — rebuild the `attestation` entries
- `--all` — every content type above

⭐ **A partial flag touches only its own type's lines.** `index.jsonl` carries
entries for every content type your site publishes, and they arrive by different
routes — a post is appended when you publish it, a comment when you bless it, a tag
or attestation whenever you write one. So
`--posts` replaces the post lines and leaves every other line **byte-identical**,
including types this CLI does not recognise. The result says so:

```
[✓] Rebuild complete!
  Content index: 31 entries
    rebuilt: 8 post
    preserved: 23 comment
```

⚠️ **`--comments` will not rebuild `blessed.json` from the Discovery Service.**
That file is authored by you, not derived: the DS records *which* comment you
blessed and never *which version*, so rebuilding from it would silently erase the
version pin and with it the "edited since blessing" signal. If the file exists it
is preserved untouched — signature and all. The DS is consulted **only to recover
a file that is missing entirely**, and entries recovered that way carry no version
pin because there was none to fetch. A file that exists but cannot be parsed is
refused rather than overwritten; move it aside if you really want a fresh one.

**What a rebuild will and will not touch:**

| Regenerated | Preserved |
|---|---|
| the entries of the types you named | every other line of `index.jsonl`, byte for byte |
| | `blessed.json` whenever it is readable |
| | your content — rebuild never writes a post, comment, tag or attestation |

A file the rebuild walks but cannot index — a post with no `published`, a tag
with no `current_version` — is skipped and **counted**, not dropped in silence:

```
    skipped: 1 post
```

#### `--notifications` (deprecated)

`polis rebuild --notifications` still works and prints a pointer. It never
rebuilt anything: it *deletes* your local notification state, and nothing
anywhere can put it back. The verb is now
[`polis notifications clear`](#polis-notifications-clear).

⚠️ It is **no longer part of `--all`**, for the same reason.

**Use when:**
- The index is out of sync with what is on disk
- You manually edited or restored published files
- Tailor (the self-hosted repair tool, see [Upgrading](#upgrading)) reports `index-rebuild`

### `polis index [--json]`

View the content index in JSONL or JSON format (read-only, outputs to stdout).

```bash
# View as JSONL (default)
polis index

# View as JSON
polis index --json

# Count posts
polis index | grep -c '"type":"post"'

# View recent 10 entries
polis index | tail -10 | jq

# Extract all post titles (Go CLI)
polis index --json | jq -r '.data.entries[] | select(.type == "post") | .title'

# Extract all post titles (Bash CLI)
polis index --json | jq -r '.posts[].title'
```

**What it does:**
- Reads `content/pub.polis.core/index.jsonl` (the Go CLI finds it through the bundle declaration)
- Default: outputs JSONL (one entry per line)
- `--json`: the Go CLI wraps every entry in `{"status", "command", "data": {"entries", "count", "skipped", "skipped_lines"}}`; the Bash CLI groups entries into `{"version", "posts", "comments"}` and drops entries of any other type
- A line that is not a JSON object is left out and **reported** by the Go CLI (`skipped` and `skipped_lines`, or a warning on stderr), never dropped in silence. The Bash CLI prints the file as-is without `--json`, and with `--json` fails on the whole file (a `jq` parse error, non-zero exit)
- Read-only operation - never modifies the index file

**Use cases:**
- Debugging index contents
- Scripting and automation
- Inspecting published content metadata

### `polis extract <file> <version-hash>`

Print any version of a file's body from its version history. What it prints is checked against the version's hash:
if the history can't give that version back, the command fails and says so, with exit `1`, and prints nothing.

```bash
# Get specific version
polis extract content/pub.polis.core/post/20260106/my-post.md sha256:abc123...

# Output to file
polis extract content/pub.polis.core/post/20260106/my-post.md sha256:abc123... > old-version.md
```

⚠️ Some versions can't be given back. Before 0.73.1, republishing with the Go CLI after editing the file in place
recorded an empty change, so the text of those versions was never kept. `polis extract` refuses them.

### Starting Fresh

To completely reset your polis installation and start over, move or remove the following files/directories, then run `polis init`:

- `.polis/` - Configuration and signing keys
- `.well-known/` - Public identity
- `content/` - Signed posts, comments, index, follow file and blessing list
- `posts/`, `comments/` - Rendered HTML
- `policies/`, `site/` - Policy and snippets

**Example:**
```bash
rm -rf .polis .well-known content posts comments policies site
polis init
```

**Note:** This will generate new signing keys. If you want to keep your identity, back up `.polis/keys/` before removing.

### `polis version`

Print the CLI version number.

```bash
polis version
```

**Example output:**
```
polis <version>
```

### `polis about`

Display site details, the CLI version, the public key, discovery registration status, and directory paths.

```bash
polis about
polis --json about
```

**Example output (Go CLI):**
```
[i] polis CLI version: <version>

=== Site Information ===
  Author: alice
  Created: 2026-01-06T12:00:00Z
  Site Title: My Blog
  Base URL: https://alice.example.com
  Theme: zane
  Posts: 3
  Comments: 1
  Following: 2

=== Public Key ===
  ssh-ed25519 AAAAC3Nza...

=== Discovery Service ===
  URL: https://ds.polis.pub
  Status: registered
  Registered: 2026-01-06T12:05:00Z

=== Directories ===
  ...
```

**Registration status (Go CLI):** `registered`, or `not registered` — which is also what a failed check
reports. With `POLIS_BASE_URL` unset, no check is made and the status is blank. The Bash CLI lays the
output out differently (SITE, VERSIONS, NOTIFICATIONS, CONFIGURATION sections) and includes metadata file
versions.

**JSON mode:** Returns structured data with all sections. See [json-mode.md](json-mode.md) for the full JSON response format.

### `polis register`

List your site in the public directory. Registration makes your site discoverable to other authors and allows you to participate in conversations across the polis network.

```bash
polis register [--allow-display-website]
```

**A display website is not a polis site.** Before registering, both CLIs ask the Discovery Service whether the
domain (or its `www.` twin) is the display website of a live projection: a website another polis site has
authorised to show its content. If it is, register warns, naming that site, because registering it would list the
same person twice. At a terminal it goes ahead only if you type `yes`; under `--json` or with no terminal it
refuses unless you pass `--allow-display-website`. If the Discovery Service cannot answer the check, register says
so and goes ahead. (The Bash CLI makes the check only when the site is not registered yet, where it registers; the
Go CLI registers again every time, so it checks every time.)

**Features:**
- **Idempotent** (Bash CLI) - Running on an already-registered site shows current status
- **Attestation verification** (Bash CLI) - Verifies the Discovery Service's signature on your registration
- **Automatic metadata** - Sends the author name from `.well-known/polis` if set; your email is never sent
- **Announces what is waiting** (Go CLI) - Announces the posts, comments, follows and unpublishes that could not be when they were made, because the Discovery Service did not answer. Each is sent as your site stands now: a follow you have undone since is not announced. Safe to run again
- **Does not wait for a service that never answers** - `register` and `unregister` stop within 15 seconds and say so; run them again
- **Offers Follow and reply** (Go CLI) - On a site whose widget is off (as `polis init` leaves it), at its first registration with a Discovery Service, register asks at a terminal whether to turn on polis.pub's widget, naming the script the pages would then load. Only `y` or `yes` turns it on, and then the site is rendered; publish it again for visitors to see it. Under `--json` or with no terminal it asks nothing and says how (`polis site set widget on`); the `--json` answer's `widget` is `on` or `off`

**Example output (new registration):**
```
[✓] Site registered successfully!

Registration Details:
  Domain: example.com
  Registry: https://ds.polis.pub
  Registered: 2026-01-18T12:00:00Z

Your site is now listed in the public directory.
Other authors can now discover your content and engage with your posts.
```

**Example output (already registered):**
```
[✓] Site already registered.

Registration Details:
  Domain: example.com
  Registry: https://ds.polis.pub
  Registered: 2026-01-15T10:30:00Z

[✓] Attestation Verification: Valid
  (Server signature verified against locally reconstructed payload)
```

The example output above is the Bash CLI's. The Go CLI prints `Site registered: <domain>` and `Registry URL: …`,
and also reconciles your follows to the Discovery Service.

**Requirements:**
- `POLIS_BASE_URL` must be set (domain is extracted from this); `DISCOVERY_SERVICE_URL` defaults to `https://ds.polis.pub`
- Your `.well-known/polis` must be accessible via HTTPS

**JSON mode:** Returns registration details including `service_attestation` for verification.

### `polis unregister [--force]`

Unregister your site from the Discovery Service. The service removes your site's registration record.
⚠️ **Records of your content, your relationships and your stream events are not deleted** by unregistering, nor are
the public keys that content is checked against.

```bash
# Interactive confirmation required
polis unregister

# Skip confirmation (for scripting)
polis unregister --force
polis unregister -f
```

**Warning displayed:**
```
WARNING: Unregistering will remove your site from the public directory.

This means:
  - Your site will no longer be publicly listed or discoverable
  - Other authors cannot find or interact with your content through the network
  - You can re-register anytime to rejoin the community

Are you sure you want to unregister example.com? (type 'yes' to confirm)
```

**Effects of unregistering:**
- Your site's registration record is deleted
- Write operations (publish, comment, bless, follow announcements) are blocked until you register again
- The service's records of your content, relationships, stream events and public keys remain
- You can rejoin anytime with `polis register`

**JSON mode:** cannot ask, so it **requires `--force`**. Without it the command refuses, exits non-zero and
unregisters nothing.

### `polis render [--force]`

Render your signed posts and comments to static HTML using the active shape and theme.

```bash
# Render all posts and comments (skips up-to-date files)
polis render

# Force re-render all files
polis render --force

# Render for another address, or with themes from another directory
polis render --base-url https://example.com
polis render --cli-themes-dir ~/my-themes
```

`--base-url` renders for that address in place of `POLIS_BASE_URL`. `--cli-themes-dir` names a fallback directory of
themes, read only where the site's installed themes lack what the render needs (by default a `themes/` directory beside
the binary, if there is one); a site made by `polis init` needs neither.

The bash CLI's render differs: it embeds each page's source and marks its snippets ([parity](../implementation-parity.md#bash-only-forms)).

**What it does:**
1. On first render, if no theme is active, selects one at random from the installed themes
2. Converts each post and comment to HTML — with pandoc in the Bash CLI, built in to the Go CLI (which also refreshes the installed shapes and themes first; a shipped file you edited is copied to `.polis/render-backup/<timestamp>/` before it is replaced, and the command says so)
3. Applies the active shape's templates and the active theme's CSS
4. Writes each page under the type's public mount (`posts/YYYYMMDD/my-post.html`, `comments/YYYYMMDD/reply.html`)
5. Writes `styles.css` and `index.html` at the site root (the v5 shape also writes `about.html`, `v5.js`, `sitemap.xml` and `feed.xml`, the site's Atom feed of its newest 50 posts, which every page links; the stream shape its scripts and a sitemap)
6. Skips files whose HTML is newer than the source (unless `--force`)


**Example output (Go CLI):**
```
Rendered 1 posts, 0 comments
Generated index.html
```

#### Themes

polis installs its themes into `.polis/bundles/pub.polis.core/themes/`; the list (twelve ship; four are reserved for
polis's own pages, so eight can be chosen) is in [Themes → What ships today](../../general/concepts/themes.md#what-ships-today). To change themes:

- **Webapp**: in the owner app, **enhance › Your site › Theme**, click **Change** and choose one (or **Randomise**). The site re-renders.
- **CLI**: `polis site set theme <name>` (Go CLI) switches and re-renders; a name it refuses lists the themes that may be chosen ([`polis site`](#polis-site)). There is no `polis theme` command. With the bash CLI, set `active_theme` in `.polis/bundles/registry.json` to the fully-qualified name (for example `pub.polis.themes.vice`), then run `polis render --force`. The Go CLI's `polis init --theme <name>` sets it at creation.

A theme picked at random (by `init` or a first render) is never a reserved one while any other theme is installed (the bash CLI falls back to them only when nothing else is).

For template syntax, variables and snippets, see [templating.md](templating.md).

**JSON mode:** See [json-mode.md](json-mode.md) for response format.

### `polis blessing`

Parent command for blessing-related operations. Must be followed by a subcommand.

#### `polis blessing requests`

List pending blessing requests for your posts. Each request is identified by the comment's version hash
(`sha256:…`), which is the argument `grant` and `deny` take.

```bash
polis blessing requests
```

**Example output (Go CLI):**
```
Pending blessing requests (1):

  Version: sha256:9f2a...
  Author: bob.example.com
  Reply to: https://alice.example.com/posts/20260106/hello.md
  Comment URL: https://bob.example.com/comments/20260106/reply.md
```

The Bash CLI prints the same requests as a table.

#### `polis blessing grant <hash>`

Approve a pending blessing request by the comment's version hash.

```bash
polis blessing grant sha256:9f2a...
```

The Go CLI also accepts the comment's URL in place of the hash (the Bash CLI accepts a short hash).

**What it does:**
1. Finds the pending request, which carries the comment URL and the post it replies to, then updates the Discovery Service's record of it to granted
2. Adds the comment to `content/pub.polis.core/comment/blessed.json`, signed with your key
3. Comment becomes visible to your audience

#### `polis blessing deny <hash>`

Reject a pending blessing request by the comment's version hash.

```bash
polis blessing deny sha256:9f2a...
```

**What it does:**
1. Updates the Discovery Service's record of the request to denied
2. Comment remains on author's site but won't be amplified

#### `polis blessing beseech <hash>`

Re-request blessing for a comment you wrote, by its version hash (retry after changes).

```bash
polis blessing beseech sha256:9f2a...
```

**Use when:**
- Original request failed
- You updated the comment and want to re-request

⚠️ **In the Go CLI, only a pending comment signed on this site.** `polis blessing beseech <version>`
finds the pending comment with that full version (`sha256:…`, no short hashes) and sends it again, exactly
as `polis comment send <id>` does. Any other version exits `1` with `NOT_FOUND` and contacts nothing. A
**denied** comment cannot be re-requested, by either CLI: the Discovery Service returns an earlier denial
(or blessing) unchanged. To ask again with changed words, republish the comment
(`polis republish <comment path>`), which signs a new version.

#### `polis blessing sync`

Copy blessings recorded at the Discovery Service for your posts into your local `blessed.json`.

```bash
polis blessing sync
```

**What it does:**
1. Fetches the blessed comments on your posts from the Discovery Service
2. Compares them with `content/pub.polis.core/comment/blessed.json`
3. Adds any missing entries (e.g., comments blessed from another device while you were offline)

**When to use:**
- After being offline for a while
- To ensure the local file matches the Discovery Service

**Example output:**
```
[✓] Synced 3 comment(s) to blessed-comments.json
```

⚠️ **Go CLI only.** The Bash CLI's `blessing sync` is deprecated and refuses with `DEPRECATED`: it read the
wrong set of blessings (this site's own comments blessed elsewhere, not the comments it blessed). For the
same reason Bash's `rebuild --comments` leaves `blessed.json` unchanged; use the Go CLI's
`polis rebuild --comments` to reconcile it.

### `polis follow <author-url>`

Follow an author. Waiting comments your rules bless are blessed now — with the default rules, the author's — and the default rules bless their future ones.

```bash
polis follow https://alice.example.com
```

**What it does:**
1. Adds the author to `content/pub.polis.core/follow/following.json`, signed with your key
2. Re-reads every comment on your posts that is pending or was denied, and blesses each one **your policies
   bless** (your own act, signed with your key). With the default `bless pub.polis.comment from following`
   that is the author you just followed; a site with no such rule blesses nothing. This is the same step the
   web app's follow runs
3. Announces the follow to the Discovery Service (`pub.polis.follow.announced`), so the author can see it — when
   the site is registered
4. Future comments from this author match `bless pub.polis.comment from following` — decided by your own site when Rosie runs there (the web app); a CLI-only site decides nothing automatically

**If the Discovery Service does not answer**, `follow` and `unfollow` stop waiting within 15 seconds. The change is
saved on your site either way, and they say it is not announced. With the Go CLI,
[`polis register`](#polis-register) announces it, and blesses or denies the comments that were waiting then.

⚠️ **The Bash CLI cannot evaluate your policies, so its `follow` blesses nothing:** comments already waiting
keep waiting, for `polis blessing requests` and `polis blessing grant`. See [implementation parity](../implementation-parity.md).

**Example output:**
```
[✓] Successfully followed https://alice.example.com
  - Added to following.json
  - Blessed 2 comment(s) your policies allow
      https://alice.example.com/comments/20260105/reply.md
      https://alice.example.com/comments/20260106/another.md
```

### `polis unfollow <author-url>`

Stop following an author, and hide their comments your rules now refuse.

```bash
polis unfollow https://alice.example.com
```

**What it does:**
1. Removes the author from `content/pub.polis.core/follow/following.json`
2. Re-reads the comments from this author that you had blessed, and denies each one your policies now refuse.
   With the default rules that is none: `review pub.polis.comment from all` still accepts them

⚠️ **The Bash CLI denies every one of them**, whatever your rules say. See
[implementation parity](../implementation-parity.md).

### `polis notifications`

List notifications about activity on your site and from authors you follow, along with your own comments
that are awaiting a blessing from a post's author. For comments awaiting **your** blessing, run
[`polis blessing requests`](#polis-blessing-requests).

```bash
# List unread notifications (default)
polis notifications

# Include notifications already read (-a is the same)
polis notifications list --all

# Bash CLI: show only some types
polis notifications list --type version_pending

# JSON output
polis --json notifications
```

The two CLIs keep notifications in different places. The Go CLI (and the web app) reads
`.polis/ds/<discovery-domain>/pub.polis.core/state/pub.polis.notification.jsonl`, which the web app's sync
writes (on polis.pub, and wherever `polis serve` runs) from the Discovery Service's events. It records the
activity about you: comments and blessing requests on your posts, blessings and refusals of your comments,
and new and lost followers, each once, keeping the newest 500. The `notifications` rules in
`.polis/bundles/registry.json` set the wording and which of those are recorded; a new post from an author
you follow is not recorded, because it is already in your network's feed. A site that only ever uses the
CLI runs no sync, so its list stays empty. The Bash CLI reads `.polis/notifications.jsonl`, where the only
notification it records itself is `version_pending` (the CLI was upgraded and metadata files need `polis rebuild`). Marking notifications
read happens in the web app; neither CLI has a command for it.

#### `polis notifications clear`

> **Go CLI only.**

Delete this site's local notification state.

```bash
polis notifications clear
```

⚠️ **This is a delete and nothing can undo it.** No source anywhere holds a copy
of your read/unread state, so there is nothing to restore it from. `polis rebuild --notifications`
points here.

### When a comment is blessed without you

Registering a comment never blesses it: the Discovery Service records the request as pending. Comments are blessed automatically only by **your own site**, applying your rules, when Rosie is switched on there (the web app — localhost, `serve`, or polis.pub). A CLI-only site has no Rosie, so every request waits for `polis blessing grant`. With the default rules, three scenarios bless automatically — your own comments on your own posts (`bless pub.polis.comment from self`), and these two:

**1. Global Trust (Following)**
When you follow an author, ALL their future comments on ANY of your posts are blessed.

```bash
# Follow Alice - her comments on your posts are now blessed by your site
polis follow https://alice.example.com
```

**2. Thread-Specific Trust**
When you have blessed a comment from an author, their future comments *on the same post* are blessed. Your site answers this from its own `blessed.json`, keyed by the thread's root post. This allows trust to be scoped to specific conversations.

```
Example:
1. Bob comments on your "Intro to polis" post
2. You bless Bob's comment (polis blessing grant sha256:…)
3. Bob comments again on "Intro to polis" → blessed by your site
4. Bob comments on your "Advanced polis" post → NOT blessed (different post)
```

**Precedence:** Global trust (following) takes priority. If you follow someone, thread-specific trust is irrelevant - they're trusted everywhere.

### `polis dm`

> **Go CLI only.** DM commands are not available in the Bash CLI due to cryptographic requirements (NaCl box encryption, X25519 key conversion).

Manage end-to-end encrypted direct messages between polis instances.

```bash
polis dm <subcommand> [options]
```

**Subcommands:**

| Subcommand | Usage | Description |
|------------|-------|-------------|
| `list` | `polis dm list` | List DM conversations with unread counts |
| `read` | `polis dm read <conversation_id>` | Read messages in a conversation (marks as read) |
| `send` | `polis dm send <recipient_url> <message>` | Send a DM to a recipient |
| `retry` | `polis dm retry [conversation_id]` | List the messages that were not delivered. It resends nothing: send the message again |
| `key` | `polis dm key <recipient_url> [--json]` | Show the recipient's messages-key fingerprint beside your own, and whether it is the key you have been writing to. See [Comparing messages keys](../../general/security/dm-encryption.md#comparing-keys) |
| `accept-key` | `polis dm accept-key <recipient_url> <fingerprint>` | Accept a recipient's changed messages key, once you have compared its fingerprint with them. Until then `send` refuses: the first key you send to is stored, and a different one is refused |
| `config` | `polis dm config` | Show the DM rules in your public and private policy files |
| `decrypt` | `polis dm decrypt [--phrase] [--conversation <id>] [--json]` | Decrypt and print your messages from a local or exported site |
| `publish-key` | `polis dm publish-key [--create]` | Publish your DM messages key into `.well-known/polis`. A site with no DM keyring (one created before encrypted DMs) gets one first; an existing keyring is never replaced. If the site already publishes a messages key but its keyring is not here, it refuses: restore that keyring, or pass `--create` to make a new one and replace the published key |

**Examples:**

```bash
# List conversations
polis dm list

# Read a conversation
polis dm read f8e7d6c5b4a3f2e1

# Send a DM
polis dm send https://bob.example.com "Hello Bob!"

# See which messages were not delivered
polis dm retry

# Show DM policy configuration
polis dm config

# Decrypt your messages from an unzipped export (prompts for your password)
polis dm decrypt
polis dm decrypt --phrase          # unlock with your recovery phrase instead
polis dm decrypt --conversation f8e7d6c5b4a3f2e1 --json
```

**Sending:** Fetches the recipient's public key from `.well-known/polis`, encrypts the message with NaCl box (X25519 + XSalsa20-Poly1305), and POSTs to the recipient's `/v1/content/dm/actions/deliver` endpoint. On delivery failure, the message is saved locally as "unsent". `polis dm retry` lists unsent messages; nothing resends them, so send the message again.

**Receiving:** Requires running the webapp or headless API server. CLI-only users can send DMs but cannot receive them (no server to accept incoming deliveries).

**Decrypting an export (`polis dm decrypt`):** point it at an unzipped `.polis` export (or a local site) to print your message plaintext. Bootstrap-epoch messages (received before you set a message password) open with no prompt — the server-held key travels in the export. Password-epoch messages prompt for your **password** (or, with `--phrase`, your **recovery phrase**); the secret is read without echo, used only for the local unwrap, and never stored or transmitted. All decryption runs locally with the same crypto as the browser. The friendlier read path is to run `polis serve` in the export and read in the web UI — see [`polis serve`](#polis-serve-options) below. The on-disk format is documented in `cli-go/pkg/dm/FORMAT.md`.

**Policy:** DM acceptance is controlled by policy rules — the public `policies/rules.jsonl` and the private `.polis/policies/rules.jsonl`. By default, `allow pub.polis.dm from following` + `deny pub.polis.dm from all` (in the public file) restricts DMs to followed domains. See [policies.md](policies.md) for common recipes and the [policy grammar](../../general/reference/policy-grammar.md) for every verb and source. Use `polis dm config` to view current rules.

All subcommands support `--json` for machine-readable output.

### `polis tag`

Manage tags on content. Tags are lightweight labels you apply to posts and feed items for personal organization.

```bash
polis tag <subcommand> [options]
```

**Subcommands:**

| Subcommand | Usage | Description |
|------------|-------|-------------|
| `list` | `polis tag list` | List your tags, with how many targets each has |
| `show` | `polis tag show <name>` | Show all content tagged with a specific tag |
| `apply` | `polis tag apply <name> <target-url>` | Apply a tag to a target URL. A tag name keeps only lowercase letters, digits and hyphens; if the name given has to change, the command says the name it stored |
| `remove` | `polis tag remove <name> <target-url>` | Remove a tag from a target URL |
| `delete` | `polis tag delete <name>` | Delete a tag and all its associations |

**Examples:**

```bash
# List all tags
polis tag list

# List all content tagged "favorite"
polis tag show favorite

# Tag a post
polis tag apply favorite https://alice.com/posts/20260301/on-gardens.md

# Remove a tag from a post
polis tag remove favorite https://alice.com/posts/20260301/on-gardens.md

# Delete a tag entirely
polis tag delete old-topic
```

All subcommands support `--json` for machine-readable output.

`apply`, `remove` and `delete` also bring the tag's line in `index.jsonl` up to date, so anyone
reading your index can find the tag without you running `polis rebuild`. ⚠️ **The Bash CLI's tag commands
do not** — a tag changed with bash keeps a stale index line until a Go CLI write or `polis rebuild --tags`.

### `polis clone <url> [target-dir]`

Copy someone else's live polis site to a local folder, to **read and analyse it offline** — for example
with [`polis validate ./alice`](#polis-validate). ⚠️ **A clone is not a way to serve their content or
settings as your own.** It carries no keys and no policies, and it is not your site.

**Usage:**
```bash
polis clone https://alice.polis.pub               # target dir derived from domain
polis clone https://alice.polis.pub ./alice       # explicit target dir
polis clone --full https://alice.polis.pub        # re-download all content
polis clone --diff https://alice.polis.pub        # only download changes (default after first clone)
```

Flags go on either side of the URL.

**Flags:**
- `--full` — re-download all content, ignore cached state
- `--diff` — only fetch new/changed content (default if the target was previously cloned)

If neither flag is given the clone package decides based on whether a clone-state file exists in the target.

**What a clone contains.** The site's identity document, stored as the exact bytes it published;
every bundle declaration it names, at the path it names; posts and comments from its index; the
follow file and the blessing list; the signed licence document if the site points at one; and
`.well-known/did.json` if it publishes one. **Content directories come from the site's own bundle
declaration**, so a site that moved a directory clones correctly rather than appearing empty.

It fetches the **canonical** path (`content/…/post/…/slug.md`), never the rendered mount (`/posts/…`).
The canonical path holds the signed source; the mount serves a projection of it, and what you verify
is the source.

**What a clone cannot contain, and says so.** `pub.polis.tag` and `pub.polis.attestation` records are
flat files, found only through the source's `index.jsonl` — HTTP does not list directories. A clone
collects every one the index lists. When the index lists none of a type, the clone reports that type
under *"Not collected"* rather than omitting it silently: an index is only as fresh as the site's last
write or heal, so **no entries means nothing indexed, never nothing exists**, and a later
[`polis validate`](#polis-validate) must not look like it found nothing wrong with artifacts nobody
fetched. To check one you know the address of, use `polis validate <url>`.

**A clone never carries `.polis/`** — no private key, no salt, no keyring. So a clone is a real site
directory with genuinely reduced visibility, and `polis validate ./alice` reports the owner-only
checks as NOT CHECKED rather than passed.

**A clone never writes outside its folder.** Every path it writes comes from the source site — index
entries, bundle declarations, the licence pointer — so each is checked first. An absolute path, a path
that climbs out (`../`), or one that would leave through a symlink already inside the folder is skipped
and reported (*"Refused"*, or `rejected_paths` in JSON mode); the rest of the clone continues.

### `polis rotate-key`

Rotate your site's Ed25519 signing key. Generates a fresh keypair, signs a handover with the **old**
key, tells the Discovery Service, publishes the new key in `.well-known/polis` — and **appends the
handover to your site's own key history**, so what you signed under the old key stays verifiable from
your site alone (with two exceptions, below).

**Usage:**
```bash
polis rotate-key
```

⭐ **This is why rotating is safe.** Your site publishes `public_key_history` beside `public_key`:
every key you have held, when it was current, and the signature the previous key made handing
authority to the next. Anyone can walk that chain from your current key back to your first one, resolve
a post you signed two years ago to the key that was current when you signed it, and verify it — **with
no service to ask.** The same walk resolves an attestation by its `asserted` time and a tag file or
licence by its `updated` time. ⚠️ **The exceptions are your follow file and your blessing list:** they
carry no signing time, so they verify against the current key only. `polis rotate-key` re-signs both with the new
key, provided each verified under the old one.

Nothing to do to enable it. `polis init` writes the first entry; each rotation appends one.

**If a rotation is interrupted, run `polis rotate-key` again.** It finishes the rotation it finds
rather than starting a second one. The new key is staged at `.polis/keys/id_ed25519.new` before the
Discovery Service is told. From the moment it is installed until the handover is recorded, the retired
key is kept at `.polis/keys/id_ed25519.prev`, because the handover must be signed by it. ⛔ Never move
either file into place by hand. A run also **refuses to start** when your key on disk is not the key
`.well-known/polis` publishes. Nothing is changed then; run `polis validate`, because a handover signed
by any other key would break your key history for good.

**No old key is kept once a rotation finishes, and there is no `--delete-old-key`.**

The published key history keeps the **public** halves of every key you have held, which is what a verifier
needs to check old signatures; a spare copy of a retired private key would only be something to lose. ⚠️ An
`id_ed25519.old` that an older polis left on disk is left alone; nothing deletes it for you.

**Effect on your DID document:** `.well-known/did.json` now carries every key you have held — retired
keys stay in `verificationMethod` so a resolver can still verify what they signed, and drop out of
`assertionMethod`, which names only the key that speaks for you now. The Go CLI and the webapp
republish it automatically. The bash CLI **removes** it and tells you to run `polis did --write`,
because it has never written that file. Either way the rotation itself always succeeds: rotating a
compromised key is a security operation and is never blocked by a derived file. A **stale** document is
worse than an absent one — it answers `200` with a key you no longer hold, and a resolver cannot tell.

**Check it afterwards:**
```bash
polis validate                              # verifies the chain from your directory
polis validate https://yoursite.example     # verifies it the way a stranger would
```

**Your old posts keep verifying.** After a rotation, `polis validate` and `polis preview` check a
post first against your new key and then, if that fails, against the key your published history
says was current at the post's claimed signing time (its `updated:`, else its last version-history
entry, else `published:`) — and they say when that is what happened
(*"1 of them against a RETIRED key, at a claimed signing time"*). ⚠️ From a **directory**, this needs
your `.well-known/did.json`, because the handover signatures are made over your domain and nothing
else in the directory states it; without one, `polis validate` reports the old posts as not verifying
and says why. `polis validate https://yoursite.example` has no such gap.

**The rotation is witnessed.** When your site is registered, the Discovery Service countersigns the
rotation and `rotate-key` records that countersignature inside your new key-history entry. `polis
validate` then verifies it (`identity.key_history_witness`), which dates the rotation independently of
anything your site says about itself. No witness — an unregistered site, or a Discovery Service that
issued none — is a weaker claim, never an error.

⚠️ A witness cannot show a rotation that was **left out** of the chain, so `polis validate` also
compares your chain with the Discovery Service's own record of your keys: the service your site's
witness set names (a site that publishes no witness set names none, and nothing is assumed). It
passes when both hold the same keys in the same order, and fails, naming the first difference, when a
key is left out, reordered, or never reached the service. When the service cannot be identified or
reached, or has no record of your site, the check says which and is not applicable: a clean report
that silently skipped the comparison would claim more than it checked.

Must be run from a polis site directory. Full format:
[`docs/signet/spec/key-history.md`](../../signet/spec/key-history.md).

### `polis branch`

Turn an export of **your** site into a new site at a new address, ready to deploy there. Go CLI only.

**Usage:**
```bash
polis branch export.zip --to https://new.example [--out DIR | --archive FILE] [--from-domain D] [--without-private] [--recovery-key PATH]
```

Flags may come before or after the export. The export is a zip archive or a directory, and it must hold the site's
private key (`.polis/keys/id_ed25519`).

What it does, all on your machine:

- makes a new key, and signs the handover to it with the exported key **under the origin's domain**, so
  everything the site signed before still verifies at the new address. The new key-history entry
  records that domain (`signing_domain`), and so does every earlier handover that did not;
- re-signs the follow file and the blessing list under the new key, if they verified under the old one
  (as `polis rotate-key` does). No other signed file changes;
- sets `POLIS_BASE_URL` in the new site's `.env`, publishes `.well-known/did.json` for the new host, and
  re-renders the pages for the new address;
- checks the result with the same checks as `polis validate`, and writes nothing if it fails a check
  the export passes.

**What does not cross:** the DM keyring and conversations (the new site publishes no
`public_key_messages`; set DMs up again there), retired and staged keys, the origin's discovery-service
registration and state (your discovery-service preferences do cross), logs, the origin instance's
owner sign-in enrolments and deploy credentials, and what the origin's owner gave to others: its API
keys (`.polis/api-keys.json`), its Kay connection with the v0 key (`.polis/kay/`) and its record of
API-key calls (`.polis/mcp/`). Mint new API keys on the new site. Of the identity keys, only the new one is in the output.

⛔ **It refuses without the private key.** Without it the handover cannot be signed, and the result
would be a mirror of the content, not a branch of the site. It also refuses when the key is not the one
the export's `.well-known/polis` publishes. The origin's domain is read from the export's
`.well-known/did.json`; pass `--from-domain` when there is none.

**The private residue** (private policies, theme, settings, hooks, drafts, pending comments) crosses
when the export has it. Without it the command refuses, unless you pass `--without-private`, which
resets every item to its default and lists each one, policies first.

**Nothing is sent anywhere.** No Discovery Service is told, and the origin site is not changed: it
carries on under its own key, and both sites are valid. Deploying the result is a separate step. ⚠️ Your
export still holds the retired private key; delete it once the branch is deployed.

Writes a directory named after the new address by default, `--out DIR` for another directory (which
must be empty), or `--archive FILE` for a zip archive.

**Your recovery key.** The branch also makes the key you prove the new site is yours with: the first
time you sign in there, and whenever you lose access. ⛔ Its private half is written **outside** the new
site, at `~/.polis/recovery/<new host>` by default (`--recovery-key PATH` for another place), with mode
0600; the path is printed once. It never goes inside the branch output or the export, and the command
refuses a path that already exists rather than overwrite it. The public half goes in the new site at
`.polis/deploy/recovery.pub`, for the deploy step to set on the instance as `POLIS_RECOVERY_KEY` before
it first starts. Sign the setup screen's challenge with [`polis recover sign`](#polis-recover-sign).
For a remote instance, `--custody server` (the default) is the only custody built: the instance holds
the identity key and you hold a recovery-only key. A branch you put on a static host instead keeps the
identity key in its `.polis/keys/`, with you, and needs no recovery key.

⛔ **Refuses, writing nothing,** when the export is not a polis site, holds no private key or a key
that isn't the one it publishes, has no origin domain (and no `--from-domain`), or has no private residue
(without `--without-private`); when `--to` is missing, isn't an http(s) site root, or is the origin's own
address; when both `--out` and `--archive` are given, the output directory isn't empty, or the recovery
key path already exists; and when the new site fails a check the export passes.

### `polis branch deploy`

Put a site `polis branch` wrote live on a host, at the address it was branched to. Go CLI only.

**Usage:**
```bash
polis branch deploy <branch-output> [--config FILE] [--platform NAME] [--token-file PATH]
                    [--team TEAM] [--region REGION] [--project NAME] [--build DIR] [--wait DURATION]
```

It creates the instance and its private store, seeds the site into the store (the identity key first,
`.well-known/polis` last), sets the instance's configuration (your recovery public key included), hands
over the instance's deploy token, and deploys the instance's code. Then it visits the address, which
starts the instance, and waits (`--wait`, five minutes by default, `0` to skip) for the instance to
deploy the site's pages itself. It ends with the address and how to sign in.

- **The address** comes from the branch output (`POLIS_BASE_URL` in its `.env`), so you never type it
  twice. On a platform that gives each instance an address from its name, the name comes from the
  address: `https://alice.vercel.app` makes the instance `alice`. For any other address, name the
  instance with `--project`; the address is attached to it as a domain, and the DNS records to create
  are printed.
- **The settings** are what the branch can't know: `platform` (`vercel`), `token-file`, `team` (by id or
  slug), `region`, and `project` (only for an address the platform doesn't make from a name). They come
  from `--config FILE`, then the flags (a flag wins), and a value still missing is asked for at a
  terminal. In a script, every missing value is refused by name. The config file holds those keys and
  nothing else:

  ```toml
  # deploy.toml
  platform   = "vercel"
  token-file = "~/.config/polis/vercel-token"
  team       = "my-team"
  region     = "iad1"
  ```

- ⛔ **The token is read once from its file and never saved, printed or logged.** The file must be
  readable by you alone (`chmod 600`), and the config names the file, never the token.
- **The code** is the released build matching this polis version, or a local build output with
  `--build DIR`.

⛔ **Refuses, having changed nothing,** when the directory isn't a branch output (it needs
`.well-known/polis`, the site key, `.polis/deploy/recovery.pub` and `POLIS_BASE_URL`; unpack an
`--archive` branch first), when a setting is missing with no terminal to ask at, when the config holds
any other key or a token itself, when the token file is readable by others or empty, and when there is no
released build of this version and no `--build`. ⛔ **Refuses, and removes the empty instance it
made,** when the platform didn't give the instance the branch's address, because the name is taken:
branch again with another `--to`. ⛔ **Refuses, and leaves the instance as it was,** when the instance
already holds a site. Each instance is set up once; after that it deploys itself every time you publish,
so this command never redeploys it.

Nothing is announced to a Discovery Service.

### `polis branch announce`

Tell your Discovery Service where a branched site came from, so the software of people who follow the
original can offer them the new address. Go CLI only. Optional: the branch is valid without it.

**Usage:**
```bash
polis register && polis branch announce
```

Run it in the branched site's directory (`POLIS_BASE_URL` set to its new address), **after** `polis
register`. It presents the handover in the site's key history (the original's key signing over to this
site's key, under the original's domain), and the Discovery Service checks it against the key it saw the
original holding at that time, then publishes a `pub.polis.site.branched` event. The service's witness is
kept at `.polis/ds/<service host>/branched.json`.

⛔ **It shows descent, never consent:** it says this site descends from the original, not that the
original's owner agrees, and **it changes nothing of the original's**: no follow is moved and nothing is
frozen. ⚠️ Nothing runs it for you yet. `polis branch deploy` mentions it once, and the rest is up to you.

**Refuses** when the site's key history holds no handover from another domain (it wasn't made by `polis
branch`), when the site isn't registered with the Discovery Service yet, and with the service's reason when
it declines the announcement.

### Branching and deploying, end to end

```bash
# 1. On your current host, export your site with its private key (the export is a zip).
# 2. Branch it to the new address, on your machine:
polis branch export.zip --to https://alice.vercel.app --out ./alice
# 3. Put it live there:
polis branch deploy ./alice --config deploy.toml
# 4. Open https://alice.vercel.app and sign in. Save the setup screen's challenge as challenge.txt, then:
polis recover sign --domain alice.vercel.app --challenge challenge.txt
```

Paste the signature back into the setup screen. Then delete the export: it still holds the retired
private key. Both sites stay valid, and the origin is unchanged.

### `polis recover sign`

Sign a sign-in recovery challenge with the key you hold, and print the signature to paste back. Go CLI
only.

**Usage:**
```bash
polis recover sign --domain HOST [--challenge FILE] [--key PATH]
```

The challenge is the message the setup or recovery screen shows under **Copy message only** (three
lines, the first `pub.polis.recovery.challenge.v1`). The challenge JSON from `/api/recover/challenge`
is accepted too. Give it in any of three ways:

```bash
polis recover sign --domain alice.vercel.app --challenge challenge.txt   # a file you saved it in
pbpaste | polis recover sign --domain alice.vercel.app                   # a pipe (on Linux: xclip -o -selection clipboard)
polis recover sign --domain alice.vercel.app                             # pasted at a terminal, then Ctrl-D
```

Where nothing is piped in and there is no terminal to paste at (an editor's or an agent's command
runner, say), it says so and names the first two forms. The signature is made under the
`polis-recovery` namespace, never `file`, so it can't pass as a content signature, and a content
signature can't pass as it.

- ⛔ **`--domain HOST` is required**: the site you are signing in to. A challenge for any other site is
  refused. The challenge names a site too, but a page pretending to be yours could relay your real
  site's challenge, so the site has to come from you.
- **The key** defaults to `~/.polis/recovery/<host>`, where `polis branch` writes it. `--key PATH`
  names another, for example your identity key on a site where you hold it.
- ⛔ **It refuses anything that isn't a challenge**, so it never signs arbitrary text under the
  recovery namespace, and it refuses a key file that others can read (`chmod 600` it).

It does the same as `ssh-keygen -Y sign -n polis-recovery -f <key>` over the message, which the screen
also shows, without needing `ssh-keygen`.

### `polis license`

State, change, or withdraw the terms under which your posts may be used. Terms are **signed with your
key** and **materialised into each post's frontmatter at publish time**, so they travel with the work
when it is quoted, mirrored, or scraped — unlike `robots.txt`, which stays behind on the server.

With no argument it reports the current terms without changing anything.

**Usage:**
```bash
polis license                          # show the terms this site currently states
polis license reserved                 # the recommendation (see below)
polis license open                     # anyone may use the work for anything
polis license none                     # withdraw: publish no terms from here on
```

**Profiles:**

| Profile | Machine values | Means |
|---------|----------------|-------|
| `reserved` | `train-ai=n search=y ai-input=n attribution=required` | Read and quote freely with a link back. Search engines may index your work and send people to it. AI training and answer-engine summaries require asking. |
| `open` | `train-ai=y search=y ai-input=y` | Anyone may use your work for anything, including AI training. |
| `none` (`unstated`) | — | Publish no terms. Readers fall back to their own assumptions. |

A profile is a **name for a selection** from other people's vocabularies — IETF AIPREF for the
preference layer (`train-ai`, `search`), RSL for the licence-terms layer (`ai-input`, `attribution`).
polis writes no licence text of its own.

⚠️ **Terms are not retroactive.** Posts already published keep the terms they were signed with —
stating or withdrawing terms applies from here on. Nothing rewrites your archive, and nothing should:
re-signing old work would assert you said something at a time you did not.

**Absent is a defined state, not a gap.** A site that states nothing has *not said* — which is
different from permitting or denying. Stating nothing is a legitimate choice, and it is where every
site starts: `polis init` **asks** but pre-selects nothing, so pressing enter states no terms and
tells you how to state some later. A non-interactive `polis init` with no `--license` states nothing,
and a site created by hosted signup on polis.pub states nothing until its author chooses.

**The site is rendered as part of the change**, so every page that states your site's terms states the
new ones at once: `robots.txt`, `rsl.xml`, your public terms page and, on a v5 site, the home page,
the about page and the feed. Those surfaces are always **generated** from `license.json` and never
authored beside it. If the render fails, the terms still stand and the command says to run `polis render`.

**`polis license none` cleans up after itself.** Withdrawing removes the signed licence, the pointer
to it, *and* the surfaces generated from it — `robots.txt`, `rsl.xml`, and the terms page — and the
site is rendered again, so its home page, about page and feed stop stating them too. Afterwards
your site is indistinguishable from one that never stated terms, which is the point: an empty
`robots.txt` would be a statement of its own, and a terms page left standing would go on asserting
terms you no longer state. Anything of your own in the terms directory is left
alone.

**JSON mode:** `polis --json license` and `polis --json license <profile>` both emit the resulting
terms — see [JSON Mode](json-mode.md#polis-license).

Must be run from a polis site directory. Stating terms needs your private key; `POLIS_BASE_URL`
supplies the `terms` and `contact` URLs written into the licence.

**Related:** [Set your terms](../../signet/guides/set-your-terms.md) (guide) ·
[the licence spec](../../signet/spec/license.md) (format and wire surfaces)

### `polis attest`

Make a signed claim about **someone else's** work or identity. Everything else polis signs is about
your own content; this is the one that points outward — *on this date, I asserted this about that.*

One claim, one file, one signature, published at a permanent URL that anyone can fetch and check
against your published key. Issuing or withdrawing also adds the record to your `index.jsonl`, which
is how someone who does not already know a record's URL can ask your site what it has attested.

**Usage:**
```bash
polis attest <subcommand> [options]
```

**Subcommands:**

| Subcommand | Syntax | Description |
|------------|--------|-------------|
| `issue` | `polis attest issue --predicate <p> --subject <id> [options]` | Issue a new attestation |
| `list` | `polis attest list` | List attestations this site has issued, oldest first |
| `show` | `polis attest show <id>` | Show one attestation and its signature status |
| `verify` | `polis attest verify [id]` | Verify issued attestations against the site's published key |
| `withdraw` | `polis attest withdraw <id>` | Retract a claim you issued. **Writes a new record and deletes nothing** — the withdrawn claim stays published and still verifies |
| `register` | `polis attest register <id>` | Announce a record this site **already issued** to the Discovery Service — one written without it (`polis actor register`'s disclosures), or whose registration at issue time was skipped. **Refuses, and says why**, when no Discovery Service is configured, the site is not registered with it, the record's issuer is another site, or its signature does not verify. Safe to repeat |

**`issue` options:**

| Flag | Description |
|------|-------------|
| `--predicate <p>` | What is being asserted. **Fully qualified**, always — `pub.polis.attestation.same-as`, not `same-as` |
| `--subject <id>` | What the claim is about — an `https` URL |
| `--subject-type <t>` | `uri` (a work) or `identity` (a party). Default: `uri` |
| `--subject-version <h>` | Pin a `uri` subject to exact bytes: `sha256:` + 64 hex |
| `--payload k=v` | Predicate-specific detail. Repeatable; values are strings; only the first `=` separates |
| `--asserted <ts>` | RFC 3339 with a `Z`. Default: now |

**Reserved predicates:**

| Predicate | Subject | What it says |
|-----------|---------|--------------|
| `pub.polis.attestation.same-as` | identity | this identity and that one are the same party |
| `pub.polis.attestation.integrity` | identity | an integrity **observation** — ⛔ the finding is in the payload: `result` (`verified` \| `not-verified`), `vantage` and `observed` are **required**, and `issue` refuses the record without them. A reader that cannot read the payload must not interpret it. See [the spec, §4.1](../../signet/spec/attestation.md#41-integrity-is-an-observation-and-its-result-lives-in-the-payload) |
| `pub.polis.attestation.correction` | uri + pin | this specific version of this work is corrected |
| `pub.polis.attestation.used-under-terms` | uri | I used this work, under these terms, on this date |
| `pub.polis.attestation.agent-disclosure` | identity | this identity is an automated agent, operated by X, scoped to Y |
| `pub.polis.attestation.endorsement` | identity | I vouch for this party |
| `pub.polis.attestation.withdrawal` | uri + pin | the record at this URL is retracted by its issuer — ⛔ **issued only by `polis attest withdraw`**; `issue` refuses it |
| `pub.polis.attestation.custody` | identity | an **operator** declares it holds this site's identity key — payload `holds=identity-key` and `attribution=as-tenant\|co-signed` required. See [custody §12](../../signet/spec/custody.md) |
| `pub.polis.attestation.custody-grant` | identity | a site grants custody of its key to an operator — payload `scope=custodial` and `basis=hosting-terms\|user-signed` required (example under [`polis actor`](#polis-actor)) |
| `pub.polis.attestation.grant` | identity (your own site) | you grant a user agent the behaviours it names — payload `agent`, `provider`, `behaviours` (e.g. `rosie/1`) and `basis` required; `issue` refuses a grant about any other site. See [delegation](../../signet/spec/delegation.md) |

The list is **reserved, not a registry.** A predicate of your own — `com.yourdomain.reviewed` — is
issued, published and verified exactly like the reserved ones, and readers that do not recognise it
must still verify and display it. The one exception on the write side is `withdrawal`: `issue`
refuses it, because only `withdraw` checks that the claim is yours and not already withdrawn.

**Examples:**
```bash
# vouch for someone
polis attest issue --predicate pub.polis.attestation.endorsement \
  --subject https://maya.example --subject-type identity

# a correction pinned to exact bytes, so an edit cannot move it
polis attest issue --predicate pub.polis.attestation.correction \
  --subject https://site.example/posts/20260901-claim.md \
  --subject-version sha256:9f2a... \
  --payload "note=the figure cited was revised by the source"

polis attest list
polis attest show 20260828T235009Z-f0be117c4e29310d
polis attest verify
polis attest withdraw 20260828T140200Z-3f2a9c1d4e5b6a70
```

⚠️ **Pin anything you claim about a mutable work.** Without `--subject-version` your claim is about a
URL, and the URL's contents can change under it. With one, the claim is permanently scoped to the
bytes you actually saw — and the pin is inside your signature, so it cannot be repointed.

**`verify` reports four states**, and they are different facts: `valid`, `unsigned` (there is no
signature — a fact, not a problem), `invalid` (there is one and it does not verify — worth chasing),
and `unknown` (it could not be checked). The command exits non-zero **only** for `invalid`.
A record signed before a key rotation is checked against the key your site's published history says
was current at its `asserted` time; when a retired key verified it, `verify` and `show` say so (`retired`
and `signature_key` in `--json`).

⚠️ **There is no `delete`.** Withdrawing a claim is a signed record saying so, never a file deletion —
a `404` read as a retraction would make every outage, moved site and lapsed domain read as one too,
and the evidence would be gone.

**JSON mode:** every subcommand supports `--json` — see [JSON Mode](json-mode.md#polis-attest-issue).

Must be run from a polis site directory. Needs your private key, and `POLIS_BASE_URL`, which supplies
the `issuer` — a claim has to say who made it.

**Related:** [Make a claim about someone else's work](../../signet/guides/attest.md) (guide) ·
[the attestation spec](../../signet/spec/attestation.md) (wire format)

### `polis actor`

**For an operator that runs system actors.** Most sites never need this.

Software that acts on the network — a verifier, a cache custodian, a repair process — needs an
identity of its own, or it borrows a tenant's and the network cannot tell the difference. `polis
actor` publishes the operator's signed list of the actors it runs: which domains are ours, whose
authority each exercises, and what we **expect** each to do.

⛔ **EXPECTED, NEVER ALLOWED.** This is not an allow-list and nothing enforces it — the operator holds
its actors' keys, so no published list can stop one doing anything. What it buys is that **anyone can
notice** when an actor does something outside it. The remedy is social.

⭐ **A self-hoster running their own actors is an operator**, and everything here works the same for
them — ⚠️ **except becoming one.** `polis actor register` only updates a site that is already an
operator; it does not turn a site into one. Setting up a new operator is not available from this
command for now.

**Usage:**
```bash
polis actor <subcommand> [options]
```

**Subcommands** — run from the **operator's** site:

| Subcommand | Syntax | Description |
|------------|--------|-------------|
| `register` | `polis actor register <domain> --authority <a>` | Add or update an actor **on a site that is already an operator**. Writes the registry, records a permanent disclosure, and announces it. ⚠️ **On any other site it does nothing, and says why** |
| `withdraw` | `polis actor withdraw <domain>` | Remove an actor. **Issues a withdrawal record** — a removal without one reads as drift forever |
| `list` | `polis actor list` | Show the registry |
| `verify` | `polis actor verify [--tenants-dir <d>]` | Check the registry's signature, and each entry's countersignature |
| `announce` | `polis actor announce <domain>` | Publish `pub.polis.actor.registered` for an actor **already** in the registry, and nothing else. Refuses unless the registry verifies against this site's key and the pointer is published |

Run from an **actor's** site:

| Subcommand | Syntax | Description |
|------------|--------|-------------|
| `declare-operator` | `polis actor declare-operator <domain>` | Name the operator accountable for this actor |

Run from **anywhere** — no site, no key, nothing but HTTPS:

| Subcommand | Syntax | Description |
|------------|--------|-------------|
| `verify` | `polis actor verify <action-url-or-file> [--operator <domain>]` | **The stranger's check** ([`custody.md` §7](../../signet/spec/custody.md#7--how-a-stranger-checks--with-nothing-but-curl-and-a-signature-verifier)). Given one signed attestation: does it verify against its signer's key, does the operator list the signer, did the actor countersign its entry, and is the action among its expected actions |

⛔ **Three different findings, never one verdict.** A **lookalike** — the operator does not list the
signer; conclusive. An invalid **countersignature** — the operator changed the entry after the actor
agreed to it. A **deviation** — a listed actor did something off its list; ⚠️ **information, not a
blocked operation**, because nothing enforces the registry. An absent countersignature is a weaker
claim and is not a finding, and neither is a fetch that failed.

`--operator <domain>` asks that operator instead of the one the signer claims — which is how a
lookalike that simply claims nobody is caught. A signer that publishes its own registry is checked
against it. The action may be a URL **or a file**: a record that was never published is still signed.
Only `pub.polis.attestation` records are accepted today. Exits `1` when there is any finding.

| Subcommand | Syntax | Description |
|------------|--------|-------------|
| `verify --custody` | `polis actor verify --custody <domain> [--operator <domain>] [--ds <url>]` | **A site's own check of custody** ([`custody.md` §12.5](../../signet/spec/custody.md#125--how-the-tenant-checks--and-what-is-honestly-independent)) — run it from your own machine. *What does this helper do?* — the operator's signed declarations about the site, verified against the operator's key. *What did I allow?* — the site's custody grants, verified against its own key, withdrawals followed. *Who did this?* — the site's events at a Discovery Service, with who signed each and under what authority, as the service recorded them; those signed with the site's key split into **by you** and **by an agent under a grant** (the agent marker, each act listed with the grant it cites) |

`--operator` names the operator whose declarations to read; without it, the operator the site's newest
standing grant names is used, else the newest operator the Discovery Service names as having registered a
custody declaration about the site (a pointer only: the declaration is read from that operator's site and
verified against its key). With none of these, no declaration is read. Beside each agent act is the
service's record of the grant it cites, and the output says what that state means: ⚠️ `not-found` is about
the service's records, not the grant, and a grant that is published on the site but was never registered
with the service reads that way. `--ds` defaults to
`DISCOVERY_SERVICE_URL`, else `https://ds.polis.pub`. ⚠️ **It verifies records, not events:** the event
list is the Discovery Service's own recording, and the service holds only recent events. The only
findings are declarations or grants whose signatures do not verify — a missing declaration, a withdrawn
grant or an unreachable service are notes. Exits `1` when there is any finding.

⛔ **It makes custody visible; it does not reduce it.** An operator can withhold records from this
check but cannot forge one that passes.

To **grant** custody of your own key, or withdraw a grant, use `polis attest`:

```bash
polis attest issue --predicate pub.polis.attestation.custody-grant \
  --subject https://polis.polis.pub --subject-type identity \
  --payload scope=custodial --payload basis=user-signed
polis attest withdraw <id>
```

Withdrawing adds a signed withdrawal and writes a `withdrawn_by` pointer onto the grant; it deletes
nothing.

**`register` options:**

| Flag | Description |
|------|-------------|
| `--authority <a>` | **Required.** `operator` — the actor acts on the operator's own authority. `user` — it exercises a tenant's, and may do so only under that tenant's grant |
| `--expects <type>` | A fully-qualified action type expected of this actor. Repeatable. **Descriptive, never permissive** |
| `--countersign-with <dir>` | The actor's own site directory. Its key countersigns the entry, and its `operator` pointer is written |
| `--no-attest` | Skip the permanent disclosure record |
| `--no-announce` | Skip the network announcement |

**`withdraw` options:** `--no-attest` and `--no-announce`, as above: skip the withdrawal record, or its announcement.

**One command, three artifacts** — the same fact at three lifetimes:

| Artifact | Lifetime | Job |
|---|---|---|
| The registry **file** | current state | *what is true now* — one fetch |
| An **`agent-disclosure` attestation** per actor | **permanent** | *what was claimed, and when* |
| A **`pub.polis.actor.registered`** stream event | ~90 days | **delivery** — it tells people who were not looking |

⛔ **The event is not authoritative.** It carries a pointer, not the facts. It says *"go look"*; the
file says what is true.

**The countersignature is the interesting part.** An entry the actor has countersigned says *"and the
actor agrees to this scope"*, and ⭐ **the operator cannot then widen it unilaterally** — widening
breaks the countersignature until the actor re-signs. Narrowing and removal need no consent, because
you must always be able to disown a broken actor.

**Examples:**
```bash
# From the operator's site
polis actor register judge.polis.pub --authority operator   --expects pub.polis.attestation.integrity   --countersign-with /data/tenants/judge

polis actor list
polis actor verify --tenants-dir /data/tenants
polis actor withdraw judge.polis.pub

# Announcement LAST: register without it, verify the file live, then announce.
# Re-running register instead would write a second permanent disclosure record
# and announce "reregistered" where the first announcement means "registered".
polis actor register judge.polis.pub --authority operator --no-announce
polis actor announce judge.polis.pub

# From the actor's own site, when it lives elsewhere
polis actor declare-operator polis.polis.pub
```

⚠️ **An entry names a DOMAIN, not a key.** Domains survive rotation; keys do not. The actor's own
`.well-known/polis` carries its current key.

⚠️ **`declare-operator` writes a CLAIM, not a fact.** A site can name any operator it likes; what
makes it mean something is that operator's registry listing the domain back.

**JSON mode:** every subcommand supports `--json`.

Must be run from a polis site directory. Needs the site's private key and `POLIS_BASE_URL`, which
supplies the `operator` origin a verifier fetches.

**Related:** [an operator's actors, and what it says about them](../../signet/spec/custody.md)
(spec) · [the actor roster](../../general/concepts/actors.md)

### `polis projection`

A website you build may read this site's published files and show them its own way: with the
[JavaScript SDK](../../../sdk/packages/sdk/README.md), say. Authorising it makes the display provably yours: the
website serves a small file naming this site, and this site signs a record naming the website. Go CLI only.

```bash
polis projection check example.com     # does the website name this site yet? prints the file to serve if not
polis projection add example.com       # authorise it, once its file names this site
polis projection list                  # the websites this site has authorised
polis projection remove example.com    # withdraw it (adds a record, deletes nothing)
```

The file the website serves, at `https://example.com/.well-known/polis-projection`:

```json
{"v": "pub.polis.projection.v1", "sources": ["https://your.domain"]}
```

`add` refuses until that file names this site. Each `add` and `remove` signs a `projection` attestation
([the spec](../../signet/spec/attestation.md#42-projection-authorises-a-display-site-and-the-display-confirms))
and registers it with the Discovery Service, which answers who authorised what (`GET /v1/projections`). Anyone can
check both halves with `polis validate https://example.com`. ⚠️ It proves which display you authorised; it doesn't
stop anyone copying what you publish.

### `polis did`

Show the site's `did:web` identifier and DID Document. polis publishes the site's public key twice —
as an OpenSSH line in `.well-known/polis`, and as a W3C DID Document at `.well-known/did.json` — so a
polis site is also a resolvable `did:web` identity that anyone can look up or issue a credential to.

The document is written automatically by `polis init` and refreshed by `polis rotate-key` — which
also adds any retired keys to `verificationMethod` while leaving `assertionMethod` naming only the
current one; this
command exists to read it, and to repair it.

**Usage:**
```bash
polis did                              # print the DID, its URL, and the document
polis did --write                      # (re)generate .well-known/did.json
polis did --host alice.example         # override the host (default: from POLIS_BASE_URL)
```

**Flags:**
- `--write` — write the document to `.well-known/did.json`
- `--host <host>` — canonical host to build the DID from; defaults to the host in `POLIS_BASE_URL`

The `On disk` line reports whether the published document still matches the site's current key. A
stale document is the one failure a resolver cannot see — it answers `200` with a key the site has
retired — so if it says *missing or stale*, run `polis did --write`.

Requires a canonical host: set `POLIS_BASE_URL` or pass `--host`. Must be run from a polis site
directory.

### `polis validate`

⚠️ **Go CLI only.** The bash CLI has no `validate` command.

Check a polis site — yours or anyone's — across six families: **signed content integrity**, **index
consistency**, **policy file parseability**, **key/handle alignment**, **bundle registry health** and
**agent act accountability**.
Every check is the same code the hosted actors (Patrol, Medic, Judge) run on the fleet, not a
reimplementation that agrees with them.

**Bundle registry health** (`bundle.registry`, your own site only) fails when
`.polis/bundles/registry.json` does not parse, or when its `active_theme` or `active_shape` is not a
fully-qualified name (`pub.polis.themes.vice`, `pub.polis.shapes.v4`) of a theme or shape the renderer can
find: a shape under `.polis/bundles/pub.polis.core/`, a theme there, in the site's `themes/`, or in the CLI's
own themes directory (where a legacy theme may still live). The finding names the bad value and lists what is installed, so a
hand edit can be checked before the next render. A reserved theme (`sols`, `stardust`) is installed and
passes: it is kept out of the theme picker, not out of the registry.

**Agent act accountability** (`agents.acts`, your own site only) checks every post, comment and blessing
marked as an agent's (`agent:` and `grant:`):
- the grant it cites is on the site, verifies, and names the same agent;
- it was signed after the grant was made and before any withdrawal;
- the grant allowed it: `publish` for a post, `comment` for a comment, `bless` for a blessing;
- a marked post or comment has its write in the site's act log (`.polis/connections/acts.jsonl`).

Each finding names the file and what failed. An act it cannot decide (an unreadable signed time, a
withdrawal whose time is not on the site, or a post older than the act log's newest 2,000 entries) is
listed as not decided, never as a failure. It cannot see an agent that used your full key. A
site checked by its address has no act log to read, so the check comes back NOT CHECKED. A clone has no act log
either, because the log is private: there the first three checks still run, and the report says the act log wasn't
there to check. On your own site, a missing act log is a failure.

**Two forms, and neither one writes anything:**

```bash
polis validate                                  # this directory
polis validate ./alice                          # any directory — including a clone
polis validate https://alice.example            # a whole site, over the network
polis validate https://alice.example/content/pub.polis.core/post/20260101/hello.md
polis validate https://alice.example/content/pub.polis.core/attestation/20260115T100000Z-3f2a9c1d4e5b6a70.json
polis validate --json https://alice.example
```

The shape of the argument selects the form: a path (or nothing) checks a directory, a URL fetches.

**A display website** (a site of your own that shows a polis site's content, through the polis SDK) is
not a polis site, so it has no `.well-known/polis`. Pointed at one, `polis validate` looks for its
`/.well-known/polis-projection` instead (read where it is served, never through a redirect) and checks
the **display website** family:

- `display.confirmation`: the file parses and names the polis site(s) the website displays;
- `display.authorised`: each named site's half, a signed projection record naming this website,
  verified against the site's key (through its key history) and not withdrawn. It is found through the
  Discovery Service, or in the site's own index when the service has none. ⭐ This is the check that
  matters: the confirmation file is unsigned and anyone can publish one, so a file with no such record
  **fails**. A record whose key could not be fetched is NOT CHECKED;
- `display.posts`: the site's three newest posts are served at their addresses on the website
  (redirects that stay on the website are followed), since that is where polis.pub sends readers.

Then each named site is validated as a whole, beneath the website's checks, and one overall line closes
the run. An address with neither file says it is neither a polis site nor a display website.

**A bare domain and its `www.`** (`danawrites.com` redirecting to `www.danawrites.com`, or the
reverse): the confirmation file is read where it is served, so an address that redirects is not itself
a display. `polis validate` follows that **one** redirect to the same domain with or without `www.`,
checks the website there, and says so: the result is about the address the file is served at, never
the one you typed, because a projection names one exact origin. A redirect to another domain is not
followed; the answer names where it leads, to validate that instead.

```bash
polis validate www.danawrites.com   # the website, then dana.polis.pub
```

**A whole site over the network checks its newest 300 items** (posts, comments, attestations and tags,
by publication date). Each item is one request, and a host limits how many one address may make:
polis.pub allows 3000 an hour, across all its sites. A site with more items says so in its note
(*"fetched the newest 300 of the 2,400 items … the other 2,100 were NOT checked"*), and `--json` gives
the counts as `items`. `--all` fetches every one:

```bash
polis validate --all https://alice.example   # one request per item; a large site may be refused part-way
```

**A refusal is not a finding.** If the site answers 429 (rate limited) or 503 (unavailable), the run
stops, says when to try again from the site's `Retry-After` (`refused` and `retry_after` in `--json`),
and says nothing about whether it is a polis site. Items refused part-way through a run are NOT
CHECKED, never failed, and the run stops asking once it has been refused.

A URL that addresses one artifact checks just that artifact — two fetches, the artifact and the
site's `.well-known/polis` for its key, with the key cached per domain so many artifacts on one site
still cost one key fetch.

The artifact may be either signing family. A **post or comment** is checked against the key of the
site that served it. A **JSON record** — an attestation, tag file, follow file, blessing list or
licence — is checked by its own package's predicate against the key of the site that **signed** it:
an attestation's `issuer`, otherwise the host that served it. An actor registry is not one of them;
check it with [`polis actor verify`](#polis-actor). Where the record carries a `current_version` that this command can recompute (attestations
and tag files), `content.hash` checks it.

**A record signed before a key rotation still verifies.** Like a post, a JSON record is checked
against the signing site's current key first, then against the key the site's published history says
was current at the record's **claimed** signing time — an attestation's `asserted`, a tag file's or a
licence's `updated` — and the output says when a retired key did it. ⚠️ A **follow file** and a
**blessing list** carry no signing time, so no retired key can be selected for them: they verify
against the current key only. `polis rotate-key` re-signs both with the new key, provided each
verified under the old one, so this only arises for a file the rotation did not re-sign: one signed
before the rotation then reads as not verifying, and the output says why. (Rewriting either file
re-signs it with the current key.)

**It never clones.** Cloning is [`polis clone`](#polis-clone-url-target-dir)'s job, and the two
compose:

```bash
polis clone https://alice.example ./alice
polis validate ./alice
```

**Every check reports one of four outcomes — and NOT CHECKED is the point.**

| | |
|---|---|
| **passed** ✓ | the check ran and found nothing wrong |
| **failed** ✗ | the check ran and found something wrong |
| **warning** ! | the check ran and found something about the site's **surroundings** — see below |
| **NOT CHECKED** – | the check did not run, and the output says why |

A clean result means *"I checked and it was fine"* — never *"I did not check."* What can be checked
depends on **what is there**, not on which form you used: your own site has `.polis/`, so key
permissions and private policies can be examined; a clone or a remote site does not, so those come
back NOT CHECKED with the reason spelled out. Validating a clone can never look identical to
validating your own site.

**Unsigned is not a failure.** Most artifacts on most sites carry no signature, and absence of terms
means terms were never stated. Only *present-and-failing* is a finding — but a passing check still
tells you how many artifacts were unsigned, because *"12 verified"* and *"12 verified, 3 unsigned"*
are different facts.

**Index consistency covers every entry type the index carries** — posts, comments, tags and
attestations, each hashed by its own rule. A clean result names what it checked, and an entry of a
type with no rule is reported as not checked rather than skipped. **A line of `index.jsonl` that does
not parse is a failure naming its line number**, in both forms — never skipped, so a half-garbage index
cannot read as clean over the half that parses. Likewise a tag or attestation file that does not parse
fails `content.tags` / `content.attestations`, by name.

**The two forms mean the same thing by the same check name.** A directory and a URL run the same
checks over the same site, and a check both can run gives the same verdict — `go test` compares
them on every build. What only one form can see is said in the other:

| Only a directory | Only a URL |
|---|---|
| **phantoms** — a file on disk the index does not list (HTTP does not list directories) | **what the edge serves** — `content.license_robots`, `content.license_rsl`, `identity.private_files_served` |
| key files, key permissions, private policies, the bundle registry | |

Those come back NOT CHECKED in the form that cannot see them, with the reason — never passed.

A **site-wide** URL run verifies the **attestations and tag files the site's index lists**, each
against the key of the site that signed it, and says how many it could not check (a listed record
that does not serve, or whose issuer's key could not be read). It can only find what the index lists:
an index is only as fresh as the site's last write or heal, so a count of zero means *nothing
indexed*, never *nothing exists*.

A file that is **not there** is NOT CHECKED, not passed: a site with no `following.json` or
`blessed.json` has nothing wrong with it, and nothing was verified either.

#### Does the public surface still say what you said?

A URL run additionally fetches your **public** `robots.txt` and `rsl.xml` and compares them to your
**signed** licence. This is the one question nothing else can answer: the hosted Judge fetches over
loopback, upstream of any CDN, so an intermediary that rewrites `robots.txt` on the public wire is
invisible to it. `polis validate <url>` is the only form that sees what the world sees.

It reports three things, and the middle one is not what most people expect:

1. **Presence** — your own generated section is in the served file, intact.
2. **Precedence** — ⚠️ *not* whether your section is present, but whether it is **consulted**. Under
   RFC 9309 a crawler obeys the group whose `User-agent` match is most specific. A third party adding
   `User-agent: GPTBot` / `Disallow: /` does not sit alongside your `User-agent: *` group; it
   **replaces** it for that agent. Your directives can be in the file and never read.
3. **Direction** — which way a third party moved your terms, judged against what you **signed**, not
   against the file's own text.

⭐ **A note about a restrictive intermediary is NOT a problem to fix.** Many hosts (Cloudflare among
them) inject a managed block that blocks AI crawlers. If you reserved your terms, that block moves
them the same way you did: it is reported in full, as a **passed** check whose detail says *"Aligned,
and NOT a problem to fix."* You do not need to do anything, and there is nothing to escalate.

The same block against a site whose terms are **open** is a **warning** — the edge is refusing what
you granted. So is any third-party directive that **grants what your licence refuses**, which is the
serious direction: somebody answering a licence question on your behalf.

⛔ **Warnings never fail the run and polis repairs nothing here.** A managed `robots.txt` usually
belongs to your host, not to you, and polis will not tell you what your terms should be. This is a
report.

#### Does the site serve anything private?

A URL run asks the site for every name it must never serve — `.polis/keys/id_ed25519` and the rest of
`.polis/`, `.env`, a `.git` or `.ssh` directory at any depth, key files such as `id_rsa` or `*.pem`,
editor backups — including encoded spellings such as `/%2Epolis/…`, which a server that decodes before
routing would treat as the same file. The full list is in the
[security model](../../general/security/security-model.md#what-is-never-served).
`identity.private_files_served` **fails** if any of them comes back: a `2xx` response that is not your
home page, or any response holding a private key. Neither has an innocent reading. A name the server
**refused (429), failed on (5xx) or never answered is NOT checked**, and is listed as such. It is never
counted as "not served", and a run where nothing could be checked reports the check as not applicable.

This is the check for a **self-hosted site on a static host**, which serves your directory with no
polis server in front of it; a directory run cannot answer it, because the question is about the
server and not the files. If it fails, fix the host first (stop it serving those names), then
**rotate your key** with `polis rotate-key` if a key was among them: anyone could have copied it.

The finding names the URL and the status only. The response is read only far enough to look for a
key header, and is never printed or kept. Version history (`.versions/` beside a post) is public by
design and is never asked for.

**Exit status:** `0` when nothing checked was found wrong, `1` when something failed or the run could
not start. Neither NOT CHECKED nor a warning affects the exit status — one is an honest gap, the other
is a fact about your surroundings. Only **failed** is a defect in the site.

### `polis discover`

List new posts from the people you follow.

**Usage:**
```bash
polis discover                                       # check all followed authors for new activity
polis discover --author https://alice.polis.pub      # check just one author
polis discover --json
```

**Flags:**
- `--author <url>` — limit discovery to one specific author
- `--since <date>` — **Bash CLI only**: show items since a date instead of since the last check

Reads `following.json` to determine who to check. **Go CLI:** with a Discovery Service
(`DISCOVERY_SERVICE_URL`, default `https://ds.polis.pub`) it reads that service's stream of the followed
sites' posts and comments. With `DISCOVERY_SERVICE_URL=none`, or when the Discovery Service does not
answer, it reads each followed site's own public index (`content/pub.polis.core/index.jsonl`), which a
polis server and a static host both serve, and lists the posts it has not shown before. Each site is read
at most once every five minutes and at most twenty sites per run; a site that does not answer is said,
keeps what was already read from it, and is tried again later. Under `--json`, `data.source` is
`discovery` or `sites`. **Bash CLI:** always reads each followed site directly (its `.well-known/polis`,
then its index), with no Discovery Service. See [What works without a Discovery
Service](../../general/concepts/without-a-discovery-service.md).

### `polis unpublish <path>`

Unpublish a post or comment — a *clean break* operation that severs all ties between the published identity and the content. Differs from `unregister` (which removes the site's registration) and from deleting the file (which leaves DS state behind).

**Usage:**
```bash
polis unpublish content/pub.polis.core/post/20260201/my-post.md
polis unpublish content/pub.polis.core/comment/20260201/comment-id.md
polis unpublish <path> --yes                         # Go CLI: skip confirmation
polis unpublish --url <discovery-service-url>        # Go CLI: remove one discovery-service registration only
```

**Flags (Go CLI; before or after the path):**
- `-y`, `--yes` — skip the confirmation prompt. The Bash CLI never prompts.
- ⚠️ **Under `--json`, `-y` is required.** `--json` cannot show a prompt, so an unpublish without `-y` refuses, exits non-zero and unpublishes nothing — choosing an output format is not consent. This holds for `--url` too.
- `--url <url>` — unpublish that exact URL at the Discovery Service and touch no local file — for a stale or duplicate registration
- `--type pub.polis.post|pub.polis.comment` — the content type for `--url`, when it cannot be inferred from the URL

**What it does (Go CLI):** tells the Discovery Service, removes the file, its earlier versions, its index entry and its page, and saves its text, stripped of signature and versions, as a draft (the path is printed, and under `--json` it is `draft_path`). For a post this is the same code the API's owner-only `post.unpublish` runs.

**If the Discovery Service does not answer**, the command stops waiting after 10 seconds. The post is off your site
either way, and it says the service may still list it. With the Go CLI, [`polis register`](#polis-register) tells
it; after the Bash CLI's `unpublish`, use the Go CLI's `polis unpublish --url <url>`.

**Semantics:** Post unpublish cascades blessing state in the DS (blessed → orphaned, pending → denied). Comment unpublish resets the comment's blessing to `pending`. Republishing later is treated as a brand-new publication — orphaned blessings are NOT restored. See [Unpublish Lifecycle](../../ds/developer/unpublish-lifecycle.md) for full state transition rules.

### `polis site`

> **Go CLI only.**

Edit your site's identity document, switch its theme, choose what its pages ask of third parties, say where it is published, and recover a signed file a newer polis wrote.

```bash
polis site set author-name "Alice Example"
polis site set language pt-BR
polis site set avatar --bg '#8766aa' --fg '#ffffff' --pattern rings
polis site set avatar --clear
polis site set theme vice
polis site set fonts system
polis site set widget off
polis site set following-latest off
polis site set hosting static
polis site rewrite-unsigned content/pub.polis.core/follow/following.json
```

- `site set author-name` and `site set avatar` change `.well-known/polis` and keep every other member of it
  (avatar flags: `--bg`, `--fg`, `--border`, `--border-w 0-3`, `--pattern none|rings|cross|grid|dots|stripes|diamond|halves`,
  `--pattern-color`, `--clear`).
- `site set language <tag>` states the language the site is written in, as a BCP 47 tag (`fr`, `pt-BR`,
  `zh-Hant-TW`), stored as `language` in `.well-known/polis`. Every page of a v5 site then says it in
  `<html lang>` (run `polis render`); `""` removes it, and a site that states none says English (`en`), as every
  page did before. Only the tag's shape is checked. With `--json` the envelope's `data` is `{"language": …}`.
  ⚠️ A post cannot yet state a language of its own, and the unsupported blog (v3) and stream (v4) shapes keep
  saying `en`.
- `site set theme <name>` makes another of the site's themes the active one, writes its stylesheet and renders the
  site with it. It is the same switch the API's `site.set_theme` (`POST /v1/site/theme`) runs, so it refuses what
  that refuses: a reserved theme (`sols`, `stardust`, `elwood-signal`, `elwood-noise`), a theme the site does not have, and one the site's
  shape cannot draw. A refusal names the themes that may be chosen. If the render fails the theme stays switched;
  run `polis render`. With `--json` the envelope's `data` is `{"theme": …, "rendered": true|false}`. There is no command to
  change the shape.
- `site set fonts <site|system>`, `site set widget <on|off>` and `site set following-latest <on|off>` choose
  what the site's public pages ask of anyone else: whether they draw in web fonts (`site`, the default: the site's
  own copy of its theme's fonts, written into `/fonts/` with their licences; or `system`, the reader's own; either
  way no one else is asked; `google` was a choice before 0.74.0 and is refused now), whether they load polis.pub's comment and follow
  widget (off on a site `polis init` made from 0.81.0, which `polis register` offers to turn on; on for a site made
  before, except with the Discovery Service off: see below), and whether the following page asks each followed site for its latest post (default on).
  Each records the choice in `.polis/bundles/registry.json` (`fonts`, `widget`, `following_latest`; a default is
  stored as absent, except the widget's `on` and `off`, which are kept as said; `polis init` writes `off`) and renders the site. With
  `DISCOVERY_SERVICE_URL=none` a page carries no widget unless the owner ran `polis site set widget on`, because a
  comment or follow made through it could never reach them; the command says so when it is set that way. With the widget and following-latest off a page fetches nothing from
  any other origin. What each sends, and to whom: [What your pages ask of others](../../general/security/registration-and-privacy.md#what-your-pages-ask-of-others).
  With `--json` the envelope's `data` is `{"setting": …, "value": …, "rendered": true|false}`. ⚠️ Only the v5
  shape reads them; the unsupported blog (v3) and stream (v4) shapes render as before.
- `site set hosting <auto|static|server>` says where the pages are published, and renders the site for it: `static`,
  a plain file host such as GitHub Pages; `server`, a polis server; `auto`, the default, lets polis guess. On `auto`
  the command line draws for plain files, unless `POLIS_MODE` (in the environment or the site's `.env`) names a mode
  other people can reach; a server draws the site it serves for itself. `init` and `render` say when they are guessing.
  Drawn for plain files, comments and following are pages at `/comments` and `/following`, the front page has every
  post, there is no search, `404.html` answers a missing address (one you wrote is kept), and `api/capabilities`
  records what polis assumed. Following or unfollowing a site then renders the site again. The choice is stored as
  `hosting` in `.polis/bundles/registry.json`, and `polis branch` clears it, because the new address may be on
  another kind of host. It has no effect on polis.pub, which knows. The two ways compared:
  [drawn for plain files, or for a server](../../general/guides/a-site-file-by-file.md#drawn-for-plain-files-or-for-a-server).
- `site rewrite-unsigned <path>` is the escape hatch for a signed file carrying a field this version of polis
  does not recognise. Every command that would rewrite such a file refuses rather than drop the field and re-sign.
  This one rewrites it, drops what it cannot read, and leaves the file **unsigned** — it never signs. See
  [signing base §6.2](../../signet/spec/signing-base.md).

### `polis mcp [--site <address>]`

Serve MCP over stdio, so an agent on this machine (Claude Code or Desktop launches it) can act on a site. The tools are generated from the site's own API description (`<address>/v1/openapi.json`), and every call goes to the site's `/v1` with the token in `POLIS_TOKEN`. Go CLI only.

**Usage:**
```bash
POLIS_TOKEN=polis_… polis mcp --site https://alice.polis.pub
POLIS_TOKEN=polis_… polis mcp                 # the site in POLIS_BASE_URL
```

⭐ **Give it a personal token, never your full key.** Make one in the owner app, **enhance › Agents › Tokens › Make a token**, ticking only what the agent needs: it is shown once. Making it writes your signed grant for the connection, and everything the agent writes is marked with it ([minting a key](../../api/developer/reference.md#authentication)). Disconnecting it under **enhance › Agents** stops it at its next request. The tools offered are only what the token's grant allows; owner-only operations and messages are never tools, and the `how_do_i` tool gives you the steps for them instead. See [personal tokens and grants](../../api/developer/reference.md#personal-tokens-and-grants), [MCP and agent access](../../api/developer/mcp.md), and, for setting it up step by step, [Connect your AI to your site](../../webapp/user/connect-your-ai.md).

### `polis serve [options]`

Start the polis HTTP server (the webapp). The one-line install includes it. If `polis serve` says it needs the bundled
binary, your `polis` is the command-line-only download: run the install line again.

**Usage:**
```bash
polis serve                            # bind to default port
polis serve --port 8080                # custom port
polis serve --data-dir /path/to/site   # serve a site outside cwd
polis serve --dev                      # developer mode: run as a reachable instance, for testing
polis serve --help                     # show all options
```

**Options:**

| Flag | Description |
|------|-------------|
| `-d, --data-dir <path>` | Site directory to serve (default: current directory) |
| `-p, --port <n>` | Port to bind on localhost (default: auto-pick) |
| `--dev` | **Developer mode** — run as a reachable instance (`remote-client-signed`) while the owner is still recognised as on a laptop: the site then takes delivery of messages, for testing. See *Messages on localhost* below |
| `--mirror` | Serve a read-only clone (data tenancy); default is `--owner` |
| `--reader` | Reader surface; default is `--editor` for `--owner` |

**Where things are.** `polis serve` prints your site's address (`http://localhost:<port>/`, its public front page, as on polis.pub) and a one-time link to your app at `/_/`, which your browser opens. `--reader` serves the public site alone, with no app.

**What the local server trusts.** Loopback alone is not the owner. A request is the owner when it reaches the localhost listener and presents this start's secret: the HttpOnly cookie the one-time link sets (the link works once; restart for another), or the header `X-Polis-Launch-Secret` holding the contents of `.polis/serve/launch-secret` (written at each start, readable by your account only) for a script. Everything else that can reach the port (another account, a container, a forwarded port) gets the public site only. ⚠️ A program running as your own account can read that file and your private key, so it is out of scope. The CLI's own commands don't go through the server and need no secret. Details: [Webapp User Manual, Security](../../webapp/user/user-manual.md#security).

**Reading an exported archive offline:** unzip your `.polis` export, run `polis serve` inside it, open the one-time link it prints, and enter your message password to read your DMs in the same web UI you use hosted — no network, no CLI crypto. (For a scriptable extract, see [`polis dm decrypt`](#polis-dm) above.)

**Messages on localhost.** The web app's *message* section works as it does on any site. A message is sealed in your
browser and delivered straight to the recipient's site, so it is delivered only if that site can be reached from here, and
a reply reaches you only at an address the sender's site can reach: a site on `localhost` can send but won't hear back.
Under `--dev` its API takes delivery (`dm/actions/deliver`) and leaves sending out of its description, as a reachable
site whose owner signs elsewhere does. You can still send from the *message* section, but only to a site at a public
address: another site on this computer is refused. To send between two local sites, run the sender without `--dev`.

See the [Webapp User Manual](../../webapp/user/user-manual.md) for full usage. Webapp-only and bundled-binary build instructions are in [docs/cli/README.md](../README.md).

## File Frontmatter

Published files carry YAML frontmatter. A post, as the Go CLI writes it (captured from `polis post` and
`polis republish` in a fresh site):

```yaml
---
title: Hello
published: 2026-09-16T17:25:59Z
updated: 2026-09-16T17:26:05Z            # only after a republish
generator: polis-cli-go/0.67.0
current-version: sha256:82acffe7...
version-history:
  - sha256:37386c0a... (2026-09-16T17:25:59Z)
  - sha256:82acffe7... (2026-09-16T17:26:05Z)
signature: U1NIU0lHAAAAAQAAADMAAAALc3No...
---

# Hello

The post body follows the frontmatter.
```

A `license:` block sits before `signature:` when the site states terms (see [`polis license`](#polis-license)).
A comment adds `type: comment`, a nested `in-reply-to` block and, written after signing, `author`:

```yaml
in-reply-to:
  url: https://bob.example.com/content/pub.polis.core/post/20260105/intro.md   # immediate parent
  root-post: https://bob.example.com/content/pub.polis.core/post/20260105/intro.md
```

- **There is no URL field on a post.** Its canonical URL is `POLIS_BASE_URL` + its path.
- `signature` is stored **unarmored** (bare base64 of an SSHSIG); see [Signature Verification](#signature-verification).
- Which of these fields the signature covers is defined, per type, by the
  [signing-base spec](../../signet/spec/signing-base.md) — not by this page.
- Every field, which are required, and the `author` form (a bare domain) are specified in
  [post and comment frontmatter](../../spec/frontmatter.md); the one address to reply to is
  [object identity](../../spec/object-identity.md).

## Version History

Every published file has a sibling history file at `.versions/<filename>` in the same directory, created
by the **first** `polis post` and appended to by each `polis republish`. The first version is stored in
full; each later one as a unified diff of the body against its parent, or in full when the change could not be
worked out. [`polis extract`](#polis-extract-file-version-hash) prints any version from it, checked against its hash.

**Example** (captured from a post published once and republished once):
```
# VERSION_FILE_FORMAT=1.0
# CANONICAL_FILE=content/pub.polis.core/post/20260916/hello.md
# CURRENT_HASH=sha256:82acffe7...

[VERSION sha256:37386c0a...]
TIMESTAMP=2026-09-16T17:25:59Z
PARENT=none
FULL_CONTENT_START
# Hello

First body.
FULL_CONTENT_END

[VERSION sha256:82acffe7...]
TIMESTAMP=2026-09-16T17:26:05Z
PARENT=sha256:37386c0a...
DIFF_START
…unified diff…
DIFF_END
```

⚠️ Before 0.73.1, the Go CLI wrote an **empty** diff when the published file was edited in place and then
republished, so the text of that version was never recorded. It now records the change from the previous version, and
`polis extract` refuses a version whose text the history doesn't hold.

The bash CLI names the history directory from `VERSIONS_DIR_NAME` (default `.versions`); the Go CLI always
uses `.versions`.

## Configuration

Both CLIs read settings from **environment variables**, filled in from a **`.env` file** for any variable
not already set, then fall back to **built-in defaults**. Directory layout is fixed by the bundle convention
(`content/pub.polis.core/…`).

### Environment Variables

```bash
# Your site's URL — needed by publishing, blessing, following, rendering and anything that names your domain
export POLIS_BASE_URL="https://yourdomain.com"

# Discovery service (optional — defaults to https://ds.polis.pub; "none" switches it off)
export DISCOVERY_SERVICE_URL="https://ds.polis.pub"

# Go CLI: write a JSON line for each command and each event it causes to this file (optional)
export POLIS_LOG_FILE="$HOME/polis-cli.log"

# Go CLI: the token polis mcp uses to call a site's API (see polis mcp)
export POLIS_TOKEN="polis_..."
```

**Global flags (Go CLI)**, before or after the command: `--json` prints the answer as JSON ([JSON mode](json-mode.md)),
and `--data-dir <path>` works on the site at `<path>` instead of the current directory:
`polis --data-dir ~/my-site post hello.md`.

**Bash CLI only** — directory overrides, read at startup by the bash `polis` script; the Go CLI ignores them:

```bash
export KEYS_DIR=".polis/keys"
export POSTS_DIR="content/pub.polis.core/post"
export COMMENTS_DIR="content/pub.polis.core/comment"
export VERSIONS_DIR_NAME=".versions"
```

Add to `~/.bashrc` or `~/.zshrc` for persistence.

### Running with no Discovery Service

A Discovery Service is optional. Set `DISCOVERY_SERVICE_URL=none` (in the environment or the site's `.env`;
any case) and the CLI talks to no Discovery Service at all: unset still means `https://ds.polis.pub`, so
nothing changes for a site that sets nothing.

```bash
echo 'DISCOVERY_SERVICE_URL=none' >> .env
```

With it off, every command does its local part and says in one line on stderr what it skipped, for example:

```
[i] Discovery service is off (DISCOVERY_SERVICE_URL=none): skipped registering the post with the discovery service
```

**Still works, entirely on your own site:** publishing, republishing and unpublishing posts; writing,
signing and publishing comments (published here, not sent for blessing); following and unfollowing (the
signed follow list is yours); tags, attestations, the licence and key rotation (the rotation is recorded in
your own key history); rendering and serving; `polis validate` and verifying signatures through each site's
key history; `polis about` (it shows `URL: none`); and your own site's PQL.

**Left out**, because each goes through a Discovery Service today. [What works without a Discovery
Service](../../general/concepts/without-a-discovery-service.md) says which need one for now, until comments
can travel without one, and which need one by nature:

| Feature | What happens with `none` |
|---|---|
| Registering your site (`register`, `unregister`) | refused, saying the Discovery Service is off |
| Telling the network about a post, comment, tag, follow, attestation or key rotation | skipped, and said |
| Sending a comment to a post's author for blessing; blessing requests (`blessing requests/grant/deny/sync`, `comment sync`) | the comment is published here only; the blessing commands refuse |
| Re-checking blessings against your rules when you follow or unfollow | skipped, and said |
| Your comments awaiting a blessing in `notifications` | not fetched; local notifications are still listed |
| Reading the posts of the sites you follow (`discover`) | read from each site's own index instead of the Discovery Service's stream; comments are not listed |
| Witness countersignatures, and comparing your key history with a Discovery Service's record (`validate`) | not checked (reported as not checked) |
| `polis branch announce`, `polis attest register` | refused |
| `polis actor verify --custody` | the custody declarations and grants are checked; your events are not read (pass `--ds <url>` to read them from one) |

⚠️ **The bash CLI honours `none` too, but says less:** it sends nothing to a Discovery Service, and its
discovery-service steps report "Discovery Service not configured" rather than the line above.

### Using a `.env` File

Both CLIs load **one** `.env` file, never overriding a variable already set in the environment:
1. `.env` in the current working directory, if present — per-site configuration
2. otherwise `~/.polis/.env` — shared across sites

```bash
# Per-site config (in your polis site directory)
echo 'POLIS_BASE_URL=https://alice.example.com' > .env

# Or shared config
mkdir -p ~/.polis
echo 'DISCOVERY_SERVICE_URL=https://ds.polis.pub' > ~/.polis/.env
```

The Go CLI's `init` writes the site's `.env` itself when `POLIS_BASE_URL` is set and the site has none
(`POLIS_BASE_URL=…`, mode `0600`), so a later shell in the site directory still knows the address. An
existing `.env` is never touched. The bash CLI's `init` writes a `.env.example` template instead.

Example `.env`:
```bash
POLIS_BASE_URL=https://alice.example.com
DISCOVERY_SERVICE_URL=https://ds.polis.pub
```

**Security Note:** Never commit or upload `.env` files. The `.gitignore` that `polis init` writes
ignores `.env*` — including the bash CLI's `.env.example` — and all of `.polis/`; any other way of deploying
must leave them out too (see [Deploying](#deploying-never-upload-polis-or-env)).

### Site Title

Set a custom site title for branding in rendered HTML and comment attribution:

```bash
polis init --site-title "My Awesome Blog"
```

The site title is stored as `site_title` in `.well-known/polis` and used:
- In HTML page titles and headers (`{{site_title}}` template variable)
- When displaying your comments on other people's posts
- In `polis about` output

If `--site-title` is omitted, the Go CLI's `init` uses the author name (`cli-go/pkg/site/init.go`); the bash
CLI writes no `site_title`.

### Directory Paths

Directory paths are **fixed** by the bundle convention: content lives under `content/pub.polis.core/`
(`post/`, `comment/`, `follow/`, `index.jsonl`), keys under `.polis/keys/`. `.well-known/polis` has no
`config` section any more, and neither CLI reads one. ⚠️ The bash CLI's `init --posts-dir` / `--comments-dir`
/ `--keys-dir` / `--versions-dir` flags and its directory environment variables still change where it
writes, but nothing else — the Go CLI, the web app, the hosted service, validation — looks anywhere but the
fixed paths, so a site initialised with them is not portable.

## JSON Mode

Commands support `--json` for machine-readable output. The response shapes differ between the CLIs:

```bash
polis --json post my-post.md | jq -r '.data.version'        # Go CLI
polis --json post my-post.md | jq -r '.data.content_hash'   # Bash CLI
```

See [json-mode.md](json-mode.md) for response schemas, errors, and scripting examples.

## Publishing Workflow

### 1. Write Content
```bash
vim my-thoughts.md
```

### 2. Publish Locally
```bash
polis post my-thoughts.md
# signs it and moves it to content/pub.polis.core/post/<YYYYMMDD>/my-thoughts.md
```

### 3. Commit to Git
```bash
git add .
git commit -m "Add: my-thoughts.md"
```

`git add .` honours the `.gitignore` that `polis init` wrote, so `.polis/` (your private key) and `.env`
stay out of the repository. Never `git add -f` them.

### 4. Push to Static Host
```bash
git push origin main
```

The first time, point the repository at your host's repository and push with `-u`:

```bash
git branch -M main
git remote add origin https://github.com/YOUR-NAME/YOUR-REPO.git
git push -u origin main
```

Deploying some other way (rsync, an upload)? It must leave `.polis/` and `.env*` out:
[host your own site](../../general/guides/self-hosting.md#what-to-upload-and-what-never-to).

### 5. Check what the world sees
```bash
polis validate https://example.com
```

Run it after every change to how you deploy. It fetches the site from outside and fails
`identity.private_files_served` if the host serves your key or any other private file
([details](#does-the-site-serve-anything-private)).

### 6. Blessings (if commenting)


Both CLIs send the blessing request when the comment is signed: the bash CLI's `polis comment`, and the
Go CLI's `polis comment sign` (see [`polis comment`](#polis-comment)). To look after requests on **your own** posts:

```bash
polis blessing requests           # pending requests on your posts
polis blessing grant <version>    # bless one (the comment's sha256:… version hash)
polis blessing deny <version>
```

## Common Use Cases

### Creating a Blog Post

Write `why-decentralization-matters.md` in your editor, then:

```bash
polis post why-decentralization-matters.md
```

Commit and deploy the site as in the workflow above.

### Replying to Someone's Post

**Bash CLI** — write the reply to a file, then sign it and send the blessing request in one step:

```bash
polis comment my-reply.md https://alice.example.com/content/pub.polis.core/post/20260106/hot-take.md
```

**Go CLI** — draft, write, then sign, which also sends the blessing request:

```bash
polis comment draft https://alice.example.com/content/pub.polis.core/post/20260106/hot-take.md
# edit the draft file it names, then:
polis comment sign <id>
```

Either way no editor is opened for you, and the comment stays pending until the post's author blesses it.

### Updating a Post
```bash
# Edit the published file directly
vim content/pub.polis.core/post/20260106/my-post.md

# Republish as a new version
polis republish content/pub.polis.core/post/20260106/my-post.md
```

### Viewing Version History
```bash
# Every version of the file
cat content/pub.polis.core/post/20260106/.versions/my-post.md

# Print the first version (versions in between are not reliable yet)
polis extract content/pub.polis.core/post/20260106/my-post.md sha256:abc123...
```

## Security Notes

### Private Key Protection
- **Never commit `.polis/keys/id_ed25519`** (private key)
- The `.gitignore` that `polis init` writes already ignores all of `.polis/`; keep it that way
- Public key (`.polis/keys/id_ed25519.pub`) is safe to share — it is published in `.well-known/polis`

### Deploying: never upload `.polis/` or `.env`

Your site directory holds your private key (`.polis/keys/id_ed25519`) beside what you publish, so **every
deploy leaves `.polis/` and `.env*` out**; the `.gitignore` that `polis init` writes does it for git. What to
upload, the other ways to upload, and what to do if the key was ever served:
[host your own site](../../general/guides/self-hosting.md#what-to-upload-and-what-never-to). Then check from
outside with `polis validate https://example.com` ([details](#does-the-site-serve-anything-private)).

### Signature Verification

Anyone can verify a published post with stock OpenSSH — no polis software required.
**The commands below were run as written against a live post on 2026-12-20.** They work on Linux and macOS.

> ⛔ **`ssh-keygen -Y verify -f` takes an `allowed_signers` FILE, not a bare public
> key.** Passing the key directly fails with a bare `Could not verify signature.`,
> which reads like a bad signature and is not.
>
> ⛔ **The `signature:` in frontmatter is stored UNARMORED.** `ssh-keygen` will not
> parse it until the PEM header and footer are put back — otherwise it reports
> `Couldn't parse signature: missing header`.

```bash
POST=https://vdibart.polis.pub/content/pub.polis.core/post/20260828/this-post-carries-its-own-terms.md
SITE=https://vdibart.polis.pub
curl -sS "$POST" -o post.md

# 1. allowed_signers — principal, key type, key. NOT the raw .public_key line.
curl -sS "$SITE/.well-known/polis" \
  | jq -r '"polis " + .public_key' | cut -d' ' -f1-3 > allowed_signers

# 2. re-armor the bare base64 signature into an SSHSIG PEM
{ echo '-----BEGIN SSH SIGNATURE-----'
  sed -n 's/^signature: //p' post.md | fold -w 70
  echo '-----END SSH SIGNATURE-----'; } > sig.pem

# 3. the signing base: drop the TOP-LEVEL `signature:` line from the frontmatter
#    block only, then canonicalize. A `signature:` line in the BODY is signed.
awk 'NR==1&&$0=="---"{fm=1;print;next} fm&&$0=="---"{fm=0;print;next}
     fm&&/^signature:/{next} {print}' post.md | sed 's/[[:blank:]]*$//' > raw.txt
printf '%s\n' "$(cat raw.txt)" > base.txt

ssh-keygen -Y verify -f allowed_signers -I polis -n file -s sig.pem < base.txt
# Good "file" signature for polis with ED25519 key SHA256:HpxqLj3Mq0Fh/hstf7L0+375HsrEQuo0Xx3UpzAb6uQ
```

⚠️ Step 1 takes the site's **current** key. A post signed before the site rotated its key verifies against the key it
was signed with, which is in `public_key_history` in the same document: `polis validate <post address>` finds it for
you.

**Isolate a failure before blaming the signature.** `current-version` is the SHA-256
of the canonicalized *body*, and checking it needs no cryptography at all:

```bash
sed '1,/^---$/d' post.md | sed 's/[[:blank:]]*$//' | sed '/./,$!d' > body.raw
printf '%s\n' "$(cat body.raw)" | shasum -a 256
grep '^current-version:' post.md
```

If those disagree, your canonicalization is wrong and step 3 would have failed for
that reason rather than because the signature is bad.

### File Content Integrity

Each published file (`.md`) — **both posts and comments** — carries two integrity fields in its frontmatter:

- **`current-version`** is `sha256:` + the SHA-256 of the canonicalized **body alone** — not the frontmatter.
  (Checked on a fresh post: hashing the body after the closing `---` reproduces it exactly; the recipe is under
  [Signature Verification](#signature-verification).)
- **`signature`** is an Ed25519 SSH signature over the canonicalized frontmatter **and** body, minus the
  fields written after signing: `signature` itself for a post, and `signature` and `author` for a comment.
  So `title`, `published`, `current-version`, `license`, `in-reply-to` and the body are all covered.

⛔ The exact bytes — canonicalization, which lines are stripped and how — are specified in the
[signing-base spec](../../signet/spec/signing-base.md) §4, and nowhere else. Build a verifier from that
page, not from this summary.

### What Happens If You Edit Without Republishing

If you manually edit a published post or comment and deploy without running `polis republish`:

| Change Made | Hash Valid? | Signature Valid? | Consequence |
|-------------|-------------|------------------|-------------|
| Edit body text | ❌ No | ❌ No | Verification fails |
| Edit `title`, `published` or any other signed frontmatter | ✅ Yes (the hash covers the body only) | ❌ No | Verification fails |
| Edit `current-version` | ❌ No | ❌ No | Verification fails |
| Trailing whitespace on a line, or trailing blank lines | ✅ Yes | ✅ Yes | Canonicalization removes them before hashing and signing |

(Checked on a fresh post: editing only `title:` leaves the content hash intact and makes `polis validate`
report `content.posts … signature does not verify`.)

**Practical consequences of editing without republishing:**

1. **`polis preview <url>`** prints `[x] Signature INVALID - content may have been tampered with`, and for a
   body edit also `[x] Content hash MISMATCH`
2. **Other polis users** see the content as unverified
3. **New blessing requests** may fail verification
4. **Version history** becomes inconsistent (the current hash no longer matches the content)

**Safe fields to change:** None. Any edit to a published `.md` file requires `polis republish` to:
- Recompute the content hash
- Re-sign with your private key
- Update the version history

**Files you CAN safely edit:**
- Rendered `.html` files (not signed, regenerated by `polis render`)
- Theme/template files
- Configuration files

### What Happens If You Change POLIS_BASE_URL

⚠️ **Changing the variable does not move a site.** To continue a site at a new address, use
[`polis branch`](#polis-branch), which makes a new key there and has the old one sign the handover. What follows is what
you get if you only change the variable.

A post's canonical URL is **not stored in the file** — it is `POLIS_BASE_URL` + the file's path, and
`index.jsonl` and `blessed.json` record paths, not URLs. So after a change:

| What | Status | Why |
|------|--------|-----|
| Signatures and content hashes on your posts | ✅ Still valid | a signature doesn't depend on where the file is served. ⚠️ A post that states terms carries `terms:` and `contact:` links to your old address, inside the signature, and they stay |
| Rendered HTML, `sitemap.xml`, `.well-known/did.json` | ⚠️ Stale | they name the old host — run `polis render` and `polis did --write` |
| Your key history, if you have ever rotated | ❌ Does not verify under the new domain | each handover signature is made over the domain (`site.VerifyChain`) |
| Discovery Service records | ❌ Stale | registered under the old domain |
| Other people's links, and their comments' `in-reply-to` | ❌ Broken | they point at the old URLs, inside *their* signatures |

**Bottom line:** your content stays cryptographically valid, but the network still knows you by the old
domain. `polis branch` carries your content and the proof that the new site continues the old one. Register the new
site and run [`polis branch announce`](#polis-branch-announce), and the Discovery Service records the move, so your
followers can find you at the new address. Their follow lists name the old one until they follow the new one, and old
links still point at the old one.

## Upgrading

**Go CLI / self-hosters:** use **Tailor**, its own download on the [releases page](https://github.com/polis-sites/polis/releases) (`tailor-<system>`), to bring an existing site up to the current spec — `tailor --apply` runs in one pass for any historical layout, defaults to a dry-run diagnosis, and writes a timestamped backup before changing anything. See [actors.md](../../general/concepts/actors.md#tailor), and [*Upgrade a self-hosted site*](upgrade-a-site.md) for every step it takes and how to take each one yourself (`tailor --only` / `--skip` apply a chosen subset). (Tailor migrates *site data and layout*; it does not replace the binary you run — the Go CLI ships as a single binary you replace directly. Its last check, `cli-update`, only reports whether a newer release exists; `--skip cli-update` leaves out that network call.)

**Bash CLI:** `polis-upgrade`, its own tool ([parity](../implementation-parity.md#installing-the-bash-cli)).

## Shell Completion

polis includes tab completion scripts for bash and zsh. After setup, you can type `polis i<tab>` to complete to `init`.

### Bash

Add to your `~/.bashrc`:

```bash
source /path/to/polis/completions/polis.bash
```

Or for auto-loading, copy to the bash-completion directory:

```bash
cp completions/polis.bash ~/.local/share/bash-completion/completions/polis
```

### Zsh

Source it in `~/.zshrc`, after `compinit`:

```zsh
autoload -Uz compinit && compinit
source /path/to/polis/completions/polis.zsh
```

Or copy it to a zsh completions directory. The name `_polis` matters: zsh loads a completion by its file name.

```bash
mkdir -p ~/.zsh/completions
cp completions/polis.zsh ~/.zsh/completions/_polis
```

Then add to `~/.zshrc`:

```zsh
fpath=(~/.zsh/completions $fpath)
autoload -Uz compinit && compinit
```

### What's Completed

- Every top-level command, the subcommands of those that have them, and the settings of `polis site set`
- Per-command flags, the global `--json` and `--data-dir`, and the values of a flag that takes one of a few words
- File names, where a command takes a file

The scripts offer the **Go CLI's** commands and flags, and none it refuses. A flag only the bash CLI has (`post --title`,
`init --posts-dir` and friends, `discover --since`, `notifications list --type`) is not offered; type it in full.

## Troubleshooting

### "No such file: .polis/keys/id_ed25519"
Run `polis init` to create keys and directory structure.

### "Index file is corrupted or missing"
Run `polis rebuild --all` to regenerate `index.jsonl` from the published files on disk.

### Version history missing
A `.versions/<filename>` history is created by the first `polis post` and extended by each `polis republish`.
If one is missing, the file was not published through polis, or its history was deleted.

## Next Steps

- Deploy your content to GitHub Pages, Netlify, or any static host, leaving `.polis/` and `.env*` out
  ([how](#deploying-never-upload-polis-or-env)), then check it with `polis validate https://example.com`
- Read [security-model.md](../../general/security/security-model.md) for the full cryptographic model and threat analysis
- Make your own theme: [themes](../../general/concepts/themes.md)
- Try the [webapp](../../webapp/user/user-manual.md) for a visual interface

## Support

For issues, questions, or feature requests, please file an issue in the GitHub repository.

## License

AGPL-3.0 — see [LICENSE](../../../LICENSE) at the repository root.
