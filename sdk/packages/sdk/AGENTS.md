# @polis-pub/sdk — for the agent building the website

You are building a website that shows a **polis site**'s posts. Read this first; it is short and it is
everything you need.

## What polis is, in five lines

- A **polis site** (e.g. `https://vdibart.polis.pub`) is a person's own site. What they write is **signed
  with their key**, so it is provably theirs wherever a copy ends up.
- The site publishes everything as **plain files**: signed markdown posts, an index of them, a follow list, a
  profile. Anything can read them; no API key, no permission.
- **Comments** are posts too: a reader's comment is published on the reader's own polis site and points at
  the post. The post's author **blesses** comments they accept; everyone but the author sees all of them.
- **Following** is public: a site's signed follow list says whom it follows.
- The **discovery service** (`ds.polis.pub`) sees what every site publishes and answers questions about
  the whole network.

## What you are building: a remote projection

The owner keeps writing on their polis site. Their own website (yours) **projects** that site: it reads the
files and renders them its own way. polis.pub stays the owner's admin, network and agent connection.

This website is how the owner gets the fourth part of what owning their writing on polis means: (1) it's
signed with their key, (2) they can take it with them, (3) anything they build can read it, and (4) **they can
show it anywhere and prove the real copy is theirs**: their own website displays it, authorised by them and
witnessed independently. ⛔ Never tell the owner or their readers that this stops anyone copying the posts: it
proves which copy the author authorised, nothing more.

```
polis site (source)  ── files ──▶  your website (render)  ◀── signed webhook on publish
```

## The whole API

```js
import { createPolis, verifyWebhook, projectionFile } from '@polis-pub/sdk';

const polis = createPolis({ site: 'https://vdibart.polis.pub', display: 'https://vdibart.com' });

await polis.getPosts();          // newest first: { title, published, path, source, url, version, license, pagePath, previous }
await polis.getIndex();          // the content tree: { all, byType, posts, comments, tags, attestations }
for await (const n of polis.walk({ types: ['post'] })) await n.load();   // walk it; nothing read until loaded
polis.at('https://bob.polis.pub'); // the same reader on another site (e.g. each one getFollowing() names).
                                   // No webhook announces ITS posts: with polisFetch they may be an hour old
await polis.getPost(postOrUrl);  // + frontmatter, markdown (images and links resolved), raw (the signed file)
await polis.getComments(post);   // every comment on it (with polisFetch: up to an hour old, like the next three)
await polis.getProfile();        // name, title, avatar, key
await polis.getFollowing();      // whom the site follows
await polis.getLatest();         // the latest from all of polis
polis.licenseTerms(post);        // its terms, which a page showing it must carry: { summary, url, profile }, or null
polis.licenseNotice(post);       // the same as one line of plain text
polis.renderType(type, fn); polis.render(post);   // your renderer for a content type
polis.projectionFile();          // the file your website serves to confirm it displays the site (this site)
await polis.route('/writing/my-post'); // a catch-all route's answer: the post, a 308, or null (see below)
```

**The shape is yours.** The SDK gives you the tree (everything the site publishes, by type), not a layout: a
blog is `getPosts()` and `getPost()`; a portfolio, a reading log or a network page is `getIndex()`, `walk()` and
`at()`. Everything comes from the site's own public files, so a static build and a server render read the same
things.

**You render the markdown yourself** (remark, MDX, marked: whatever the project uses). The SDK has no renderer
on purpose: it gives you the author's words and their frontmatter, and your design is yours.

**Style the one content class, `action`.** An author may mark a link as something to do,
`<a class="action" href="…">Tip me</a>`, and their polis site draws it as a button. On your website it is a plain
link until your CSS styles `a.action` (your renderer must pass raw HTML through for the class to arrive). Draw it
as a button in your design; the author's own colours are their site's `action` and `action-ink` tokens, if you want
to match them. Sanitize as polis does: never let `style` from a post through.

## Hooks

- **Data hooks**, in `createPolis({ hooks })`: `transformPost(post)` (change it before you get it),
  `resolveImage(src, post)` (default: site-relative images become absolute on the source site, so they load
  on your domain), `resolveLink(href, post)` (default: a link in a post to another of the site's posts goes to
  the same path on your website; every other link to the site (its feed, its terms, its app, a comment) stays on
  the site, where those pages are), `resolvePath(pagePath, post)` (default: each post at its address,
  `post.pagePath`; return
  your own path to put it elsewhere, and `route` answers its address with a 308 to yours, or with
  `fallback: 'serve'` serves it there too).
- **Content events**, from the webhook: `onPublish`, `onUpdate`, `onUnpublish`, `onPing` (see
  `handleWebhook`, or `@polis-pub/next`'s `polisWebhook`).
- **Social events**, on `document` in the browser: `polis:comment-posted`, `polis:followed`
  (`detail.following`), `polis:signed-in`.

## The social layer (comments, follows)

Three levels, pick one:

1. **Drop-in**: render `<div data-polis-widget="reply" data-author="<site domain>" data-post-url="<post url>">`
   and load polis's widget (`@polis-pub/next`'s `<PolisComments>` does both). Style it with the CSS custom
   properties below and `::part()` (`reply`, `go`, `fol`, `field`, …).
2. **Drop-in plus events**: the same, and listen for the `polis:*` events.
3. **Headless**: `import { social } from '@polis-pub/sdk'` (browser only): `social.detectState(author)`,
   `social.connectURL(readerSite, location.href, author)`, `social.publishComment(...)`,
   `social.followAuthor(...)`, `social.unfollowAuthor(...)`, and `social.signupURL(author, location.href)` for a
   reader with no polis site yet (polis.pub makes it once they confirm their email, then brings them back, following).

A reader comments **as their own polis site**: they connect once per website, their site asks them, and the
token it gives is good only on your website's origin.

The widget's style tokens. Set them on the widget's element; one you leave out is made from your page's own text
colour, so the box is readable on a dark page or a light one either way.

| Token | What it colours |
|---|---|
| `--text` | what the reader types, and the text colour everything else falls back to |
| `--text-soft` | a sentence polis says in the box |
| `--text-muted` | labels, notes, placeholders, the quiet links |
| `--chip` | the reply box's background: set it with `--text`, so the two contrast |
| `--surface` | a one-line field's background, inside the box |
| `--site-text` | the buttons' words |
| `--site-mid` | the buttons' border |
| `--site-soft`, `--site-line`, `--site` | Follow's background, its border once following, and that border on hover |
| `--accent-2` | the focus outline |
| `--font-ui`, `--font-content`, `--font-mono` | the buttons and notes, the reply itself, the labels |

## Webhooks: rebuild when the owner publishes

The owner (or their agent) subscribes your route to `all posts from me` on their site
(`POST /v1/site/webhooks`, or "notify my website when I post" to their agent). Each delivery is a signed
POST: verify it with `verifyWebhook(rawBody, req.headers.get('polis-signature'), secret)` before anything
else, answer 200 quickly, then do the work. It carries no content: call `getPost` for that. To test your route,
`signWebhook(secret, rawBody)` makes the header a real delivery carries: POST `{"id":"test-1","event":"ping"}`
with `Polis-Signature` set to it.

With Next.js, keep Cache Components off (no `cacheComponents` in `next.config`; new apps have it on): see
`@polis-pub/next`'s README for why.

To re-read everything without a post (a fresh start, a missed webhook), add `@polis-pub/next`'s
`polisRefresh({ secret })` at a route and POST to it with `Authorization: Bearer <secret>`. A design change needs
neither: a new deployment renders every page from the current code.

## Being the authorised display

Serve `polis.projectionFile()` at `/.well-known/polis-projection`: it names the site `createPolis` was given
(`polis.projectionFile({ posts: '/polis/post' })` adds a landing route, as `@polis-pub/next`'s README does). The top-level
`projectionFile(...sites)` is for a website that displays several sites, and names only the sites you pass it: called
with options alone it names none, and polis.pub refuses the website. Put the `rel="me"` link to the site in your
pages' head: `<link {...relMe(site)} />` in JSX, or `<link rel="me" href="https://you.polis.pub">` written by hand
in HTML (the same link): the site's own pages link your website with `rel="me"`, and
this is the link back, so the two are shown to be one person's both ways. (While the site authorises your website,
its `did.json` names it in `alsoKnownAs`.) While the owner's site is
projected to your website, polis.pub serves none of the site's post pages: a request for one answers **one
permanent redirect straight to the post's address on your website**, and polis.pub's own links go there
directly. A post's address is `post.pagePath`: its author's own path when they chose one (`/writing/my-post`),
else `/posts/<date>/<slug>.html`. So serve every post at its address: a catch-all route asks
`polis.route(requestPath)`, which answers the post (with its canonical address), a 308 (an address the post moved
away from, one hop to where it is now), or null. To put posts at paths of your own, set the `resolvePath`
hook: `route` and `displayURL` follow it, and a post's polis address answers a 308 to yours (or, with
`fallback: 'serve'`, the post itself, canonical to yours). The landing route (`polisPostRedirect`, with
`?source=…`) stays for links that carry only a post's source. Displaying several sites, give each its own
route (`{ site, posts }`); the more specific wins. When the owner authorises your website on their
site, the two halves together make it provably their display (validate.polis.pub with the website's domain, or
`polis validate <domain>`, checks both halves and that the newest posts are served at their addresses). ⚠️ This proves
which copy the author authorised. It does **not** stop anyone copying what they publish; never say it does.

## Moving posts (a restructure)

The owner can move a post to a new address at any time: `polis republish <post> --path /music/boogie`, the
owner app's **Address** field, or `page_path` on `post.update` (an agent can do it through MCP). A move is a new
signed version at the new address; the post's history records each version's address, and the site's index lists
its earlier source paths (`post.previous`). Nothing on your side has to change:

- `polis.route` serves the post at its new address and answers every earlier one (and, through `resolvePath`,
  your earlier path for it) with **one** permanent redirect straight to where it is now, never a chain;
- the webhook's `post.updated` names where it was (`object.previous_url`), and `polisWebhook` refreshes both the
  old page and the new one;
- polis.pub answers the post's old polis addresses with one permanent redirect too.

To restructure many posts (say, into `/music/…` and `/writing/…`), move each one; old links keep working. A
`resolvePath` change on your side is a restructure of your own: `route` follows your new paths, but your old
ones are yours to redirect.

## Every page showing a post must carry

- `<link rel="canonical">` to the post's page on your website;
- a link to the signed source (`post.source`);
- the licence: `<link rel="license" href="<post.license.terms>">` and its terms in words a reader
  can find: `licenseTerms(post)`'s `summary`, linked to its `url` (escape both), or `licenseNotice(post)` as plain text.
  A post with no licence gets neither;
- absolute image URLs (the default `resolveImage`), and links between posts resolved to your website;
- comments on the post's **signed source** (`post.source`, the address `PolisComments` takes as `post`), never
  your page's: a comment only ever points at a signed source.

## What not to do

- Do not run your own markdown signature check in the browser; link to `post.source` and validate.polis.pub.
- Do not put a polis token in browser code. Published content needs none.
- Do not serve anything polis gives you as script.
