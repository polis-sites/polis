# A polis site, file by file

*For* [Hosts](../../README.md#hosting-your-own-site) · [Developers](../../README.md#building-on-polis) — *Kind* [Tour](../../README.md#kinds-of-page) — *See also* [concept](../concepts/architecture.md) · [guide](get-started.md) · [spec](../../spec/README.md)

What is a polis site? Here is one you can open: [polis-sites.github.io](https://polis-sites.github.io), served free by GitHub
Pages, and [its repository](https://github.com/polis-sites/polis-sites.github.io), which holds every file the site has. It was
made with the [GitHub Pages quick start](get-started.md#3--on-github-pages): `polis init`, one post, `git push`. This page
walks through its 44 files, then says what a site hosted this way can't do.

Every file is one of three kinds:

- **You write it.** The words, in markdown. polis signs them when you post.
- **Signed.** It carries a signature made with your private key, so anyone can check it is yours and unchanged. Change
  one by hand and it stops verifying; change it through polis and polis signs it again.
- **Made from the others.** The web pages and indexes. Delete one and `polis render` (or `polis rebuild --all` for the
  index) makes it again, the same.

## Your identity

| File | What it is | Kind |
|---|---|---|
| [`.well-known/polis`](https://polis-sites.github.io/.well-known/polis) | the site's identity: its name, its public key, every key it has held (`public_key_history`), and where everything else is | written by polis; each change of key in its history is signed |
| [`.well-known/did.json`](https://polis-sites.github.io/.well-known/did.json) | the same key as a standard `did:web` document, for tools that speak that standard | made from `.well-known/polis` (`polis did --write`) |

The private key is **not** in the repository. It is in `.polis/keys/id_ed25519` on the computer that made the site, and
`.gitignore` keeps it out. Its address on the site answers 404:
[polis-sites.github.io/.polis/keys/id_ed25519](https://polis-sites.github.io/.polis/keys/id_ed25519).

## Your writing

| File | What it is | Kind |
|---|---|---|
| `content/pub.polis.core/post/20261224/hello-world.md` | the post: markdown with a block of fields at the top (title, dates, the terms it was published under, its version hash) and the signature | you write it; signed |
| `content/pub.polis.core/post/20261224/.versions/hello-world.md` | every earlier version of the post, so an edit never loses what was said before | written by polis on each change |
| `site/snippets/about.md` | the words on the About page | you write it |

The address of a post is the date it was published and a name made from its title. The format of the block at the top
is in [the frontmatter spec](../../spec/frontmatter.md).

## Your terms, rules and relationships

| File | What it is | Kind |
|---|---|---|
| `content/pub.polis.core/license/license.json` | the terms others may use your work under, chosen at `polis init` ([set your terms](../../signet/guides/set-your-terms.md)) | signed |
| `policies/rules.jsonl` | the public rules for who may comment and send you messages ([policies](../../cli/user/policies.md)) | written by `polis init`; you can edit it |
| `content/pub.polis.core/follow/following.json` | the sites you follow (none yet) | signed once it lists a site |
| `content/pub.polis.core/comment/blessed.json` | the comments you have approved to show under your posts (none yet) | signed once it lists a comment |

## The lists polis keeps

| File | What it is | Kind |
|---|---|---|
| `content/pub.polis.core/index.jsonl` | one line per post, comment and tag: the list a reader or a program starts from ([its spec](../../spec/index-jsonl.md)) | made from the posts (`polis rebuild --all`) |
| `content/pub.polis.core/bundle.json` | which kinds of content the site holds and where each lives ([bundles](../concepts/bundles.md)) | written by `polis init`; keep it |

## The pages readers see

| File | What it is | Kind |
|---|---|---|
| `index.html`, `posts/20261224/hello-world.html`, `about.html` | the front page, the post's page and the About page | made by `polis render` |
| `comments/index.html`, `following/index.html` | the comments you've written on other sites, and the sites you follow (none yet) | made by `polis render`, for a file host only |
| `404.html` | what GitHub Pages answers an address it has no file for with: it says the site is plain files, and links its pages | made by `polis render`, for a file host only; one you write yourself is kept |
| `license/index.html`, `license/reserved-1.html` | your terms in words, and a permanent page for the set of terms you chose | made by `polis render` |
| `feed.xml`, `sitemap.xml` | a feed for feed readers, and a map for search engines | made by `polis render` |
| `robots.txt`, `rsl.xml` | your terms as crawlers read them | made by `polis render` from the signed terms |
| `og.png` | the picture shown when someone shares a link to the site | made by `polis render` |
| `styles.css`, `base.css`, `v5.js` | the theme and the page's own small script | copied in by `polis render` |
| `fonts/` (12 files) | the theme's fonts and their licences, so a page asks no one else for them | copied in by `polis render` |
| `favicon.svg` | the icon in a browser tab | written by `polis init`; replace it if you like |

## For the host

| File | What it is |
|---|---|
| `.nojekyll` | an empty file that tells GitHub Pages to serve the site as it is. Without it GitHub leaves out `.well-known/`, and the site has no identity |
| `.gitignore` | keeps `.polis/` (your private key and settings) and `.env` (your address and local settings) out of the repository |
| `README.md` | what a visitor to the repository reads. Written by hand; polis neither makes nor needs it |

| [`api/capabilities`](https://polis-sites.github.io/api/capabilities) | what polis took to be true of the host: plain files, answering no queries, with no API. `basis` says whether that was a `guess` or your `choice`. Made by `polis render`. Nothing in polis acts on it: it is there to compare with what the host does, as `polis validate <address>` does |

## Drawn for plain files, or for a server

On a polis server, the menu's *comments* and *following* are questions the server answers, at addresses such as
`/pql/all+comments+by+date`. A file host can't answer a question. So polis draws a site one of two ways:

| | Plain files | A polis server |
|---|---|---|
| comments and following | pages: `/comments`, `/following` | queries at `/pql/…`, which a reader can edit |
| the front page | every post | the newest posts; more load as you scroll |
| search | none | in the menu |
| an address with nothing at it | `404.html` | the server's own answer |

polis can't know where you'll put the files, so it guesses: a site rendered on your own computer is drawn for plain
files, and a server draws the site it serves for itself. `polis init` and `polis render` say when they are guessing.
To settle it:

```bash
polis site set hosting static    # plain files: GitHub Pages, Vercel serving files, your own web server
polis site set hosting server    # a polis server serves these files
polis site set hosting auto      # back to guessing
```

`polis validate <address>` warns when the published pages and the host don't match, and gives the command.

## What a site hosted this way can't do

Nothing on GitHub Pages runs: it only serves files. Each limit below was checked on the demo on 2026-12-20, from outside
or in the code; the search limit on 2026-12-23.

- **Nothing happens while you're away.** The site changes only when you run polis on your computer and push. No upkeep
  runs, and the hosted service's checks of a site don't run for it ([actors](../concepts/actors.md)).
- **There is no app on the site.** `/_/` (the app), `/v1/` (the API and MCP) and `/pql/` (queries) answer 404, and
  there is no search. You write
  with the command line, or with `polis serve` on your own computer, and push.
- **It can't receive direct messages.** A message is delivered by posting it to the recipient's own server, and a static
  host can't answer that. You can still send one from the command line.
- **It isn't registered** with the Discovery Service (it isn't in the polis directory), and while it isn't, **nobody's
  comments reach it**: the Discovery Service refuses a comment on a site it doesn't know. Comments are on their writers'
  own sites either way.
- **Its posts don't reach most followers' feeds while it isn't registered.** Anyone can follow it, since the follow is in
  their own signed file, but a feed built from the Discovery Service only shows registered sites. A reader set up
  without one (`DISCOVERY_SERVICE_URL=none`) reads it directly.
- **It must be at the root of its address**: `YOUR-NAME.github.io` or a domain of your own, never a path under it.
- **Its pages can ask others for two things**: polis.pub for its comment-and-follow widget, once it is on (a site
  `polis init` makes starts with it off, and `polis register` offers to turn it on), and, on the following page, each
  followed site for its latest post. `polis site set widget on|off` and `polis site set following-latest off` choose
  ([the command reference](../../cli/user/command-reference.md#polis-site)).

**What lifts each one:**

| Limit | Lifted by |
|---|---|
| comments don't reach it; not in the directory; not in followers' feeds | `polis register`, then push. Comments made earlier aren't sent again by themselves. Approve the ones that arrive with `polis blessing requests` and `polis blessing grant`, then render and push |
| no app, no messages, nothing runs while you're away | a running server: polis.pub, or a [remote instance](get-started.md#5--a-remote-instance-of-your-own-experimental) (experimental) |
| at the root of its address | nothing: it is how a site's identity works ([object identity](../../spec/object-identity.md)) |
