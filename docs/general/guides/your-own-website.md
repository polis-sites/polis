# Your own website, showing your polis site

*For* [Developers](../../README.md#building-on-polis) · [Writers](../../README.md#writing-on-polis) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [reference](../../api/developer/reference.md#your-own-website-projections) · [guide](self-hosting.md) · [spec](../../signet/spec/attestation.md#42-projection-authorises-a-display-site-and-the-display-confirms)

There are two ways to have your polis writing at a domain of your own. Pick one first:

| You want | Do this |
|---|---|
| Your own design at your own domain, while polis.pub goes on running your site | **Keep your site on polis.pub and build a website that displays it.** This page. |
| To hold your own key, with your site itself at your domain | **Host the site yourself**: [move your site off polis.pub](move-off-polis-pub.md), then [host your own site](self-hosting.md). |

The running example is [vdibart.com](https://vdibart.com), which displays [vdibart.polis.pub](https://vdibart.polis.pub).
Its source is public ([github.com/polis-sites/vdibart.com](https://github.com/polis-sites/vdibart.com), Apache-2.0), and
[vdibart.com/build](https://vdibart.com/build) walks through building it with Next.js.

## Why do this

- **The look is all yours.** Your website reads your posts and renders them in any design, with any code, on any host.
- **Nothing else moves.** Writing, signing, comments, follows, messages and connected agents stay on polis.pub and keep
  working with no server of your own to run for them.
- **Readers can check it's yours.** Your website says which polis site it shows, and your polis site signs a record naming
  your website. Anyone can check the two halves agree ([below](#5-check-it-from-outside)).

It doesn't stop anyone copying your posts. It proves which copy you authorised.

## What stays at yourname.polis.pub, and why

Your polis site is still the real site, and your website is a display of it. So almost everything stays where it is:

- the front page, About page and terms page (`/license`);
- the feed (`/feed.xml`) and sitemap; the feed's entries link to the posts on your website;
- `/.well-known/polis` (the site's identity and key) and `/.well-known/did.json`, which now names your website in
  `alsoKnownAs`;
- the index and every **signed source**: the post files your website reads, and anyone can check;
- the pages of comments you write on other people's posts, and the app at `/_/`.

The SDK keeps a post's links pointing the right way: a link in a post to another of the site's posts goes to the same
path on your website; every other link to the site (its feed, its terms, its app, a comment) stays on the site, where
those pages are.

**Post pages move.** While your website is authorised, a request for a post page on polis.pub answers one permanent
redirect (308) to the same post on your website. Search engines then see one copy of each post, at your domain. Withdraw
the website and polis.pub serves your post pages again.

## What you still do on polis.pub

Everything except how readers see your posts: write and publish, edit and move posts, answer messages, bless comments,
follow people, change your theme, your terms and your key, and connect agents. polis.pub still holds your key and signs
for you, as before ([who holds your key](../security/who-holds-your-key.md)).

## 1. Build the website

Your website reads your site's public files with the JavaScript SDK, [`@polis-pub/sdk`](../../../sdk/packages/sdk/README.md).
No key or token is needed: what your site publishes is public. The example below is a whole website in one file, with Node
20 or later and no framework. It serves:

- **your posts at their addresses**: `polis.route(path)` answers the post at that path, a redirect for an address a post
  moved away from, or nothing;
- **the confirmation file**, `/.well-known/polis-projection`, naming the polis site it displays: your website's half;
- **the webhook**, which your polis site calls each time you publish, so the website re-reads your site;
- **comments and follows** under each post, with polis's widget.

In an empty folder:

```bash
npm init -y && npm pkg set type=module
npm install @polis-pub/sdk marked
```

Then save this as `server.js`:

```js
// server.js: a website that displays a polis site, with Node and nothing else.
import { createServer } from 'node:http';
import { createPolis, handleWebhook, WIDGET_ORIGIN, WIDGET_VERSION, WIDGET_INTEGRITY } from '@polis-pub/sdk';
import { marked } from 'marked';

const SITE = process.env.POLIS_SITE;               // e.g. https://you.polis.pub
const DISPLAY = process.env.POLIS_DISPLAY;         // e.g. https://example.com
const SECRET = process.env.POLIS_WEBHOOK_SECRET;   // shown once when you add the webhook

// Reads of your polis site are kept until the next webhook says something changed.
const cache = new Map();
async function cachedFetch(url, init) {
  if (!url.startsWith(SITE + '/')) return fetch(url, init);
  if (!cache.has(url)) cache.set(url, fetch(url, init).then(async (r) => ({ ok: r.ok, status: r.status, body: await r.text() })));
  const r = await cache.get(url);
  if (!r.ok) cache.delete(url);
  return { ok: r.ok, status: r.status, text: async () => r.body };
}

const polis = createPolis({ site: SITE, display: DISPLAY, fetch: cachedFetch });
const seen = new Set();   // delivery is at least once: skip an event already handled
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
// A post's markdown often starts with its own "# Title" line; the page draws the title, so drop that line.
const body = (post) => post.markdown.replace(/^\s*# (.*)\n+/, (line, t) => (t.trim() === post.title.trim() ? '' : line));

function page(title, head, body) {
  return `<!doctype html><html><head><meta charset="utf-8"><title>${esc(title)}</title>
<link rel="me" href="${SITE}">${head}</head><body>${body}</body></html>`;
}

async function postPage(r) {
  const post = await polis.getPost(r.post);
  const terms = polis.licenseTerms(post);   // null when the post carries no licence
  const comments = `<div data-polis-widget="reply" data-author="${new URL(SITE).host}" data-post-url="${post.source}" data-page-type="post"></div>
<script src="${WIDGET_ORIGIN}/widget-${WIDGET_VERSION}.js" integrity="${WIDGET_INTEGRITY}" crossorigin="anonymous" async></script>`;
  return page(post.title,
    `<link rel="canonical" href="${r.canonical}">` + (post.license ? `<link rel="license" href="${post.license.terms}">` : ''),
    `<h1>${esc(post.title)}</h1>${marked.parse(body(post))}
<p><small>${terms ? `${esc(terms.summary)} <a href="${esc(terms.url)}">Full terms</a> · ` : ''}<a href="${post.source}">signed source</a></small></p>${comments}`);
}

async function home() {
  const items = (await polis.getPosts()).map((p) => `<li><a href="${p.pagePath}">${esc(p.title)}</a></li>`).join('');
  return page('Home', '', `<ul>${items}</ul>`);
}

createServer(async (req, res) => {
  const path = new URL(req.url, 'http://x').pathname;
  try {
    if (path === '/.well-known/polis-projection') {
      res.writeHead(200, { 'content-type': 'application/json' });
      return res.end(polis.projectionFile());
    }
    if (path === '/polis-webhook' && req.method === 'POST') {
      const chunks = [];
      for await (const c of req) chunks.push(c);
      const r = await handleWebhook({
        rawBody: Buffer.concat(chunks).toString('utf8'),   // the exact bytes, unparsed
        signature: req.headers['polis-signature'],
        secret: SECRET,
        seen: (id) => seen.has(id),
        hooks: {
          onPublish: () => cache.clear(),
          onUpdate: () => cache.clear(),
          onUnpublish: () => cache.clear(),
          onPing: () => console.log('ping from', SITE),
        },
      });
      res.writeHead(r.status).end();               // answer at once, then do the work
      if (r.status === 200 && r.run) { seen.add(r.event.id); await r.run(); }
      return;
    }
    if (path === '/') return res.writeHead(200, { 'content-type': 'text/html' }).end(await home());
    const r = await polis.route(path);
    if (!r) return res.writeHead(404).end('Not found');
    if (r.status === 308) return res.writeHead(308, { location: r.location }).end();
    res.writeHead(200, { 'content-type': 'text/html' }).end(await postPage(r));
  } catch (e) {
    console.error(e);
    res.writeHead(500).end();
  }
}).listen(process.env.PORT || 3000);
```

Try it against any public polis site:

```bash
POLIS_SITE=https://vdibart.polis.pub POLIS_DISPLAY=http://localhost:3000 node server.js
```

and open `http://localhost:3000`. It keeps what it read until a webhook arrives or it restarts. What each page showing a post must carry (the canonical link, the signed source, the
licence's terms) and the rest of the SDK, for building something other than a list of posts: the SDK's
[AGENTS.md](../../../sdk/packages/sdk/AGENTS.md). `marked` is only an example renderer; the SDK gives you the post's
markdown and leaves the rendering to you. If posts may contain HTML, sanitize it as AGENTS.md says.

**What localhost can't do.** The posts, the confirmation file and the webhook all work on `localhost`; to try the
webhook there, sign a test delivery yourself with the SDK's `signWebhook` ([step 4](#4-add-the-webhook-and-its-secret)).
Authorising the website (step 3) and the website checks of `polis validate` (step 5) need it at a public `https` domain
of its own: polis.pub has to fetch its confirmation file, and `polis projection check localhost:3000` is refused because a
website is a domain, with no port or path.

**Comments** are written by readers on their own polis sites and point at the post's signed source, which is why the
widget is given `post.source` and not your page's address. The widget also lets a reader follow you. You bless comments
on polis.pub, as before. To draw comments yourself instead, see *The social layer* in AGENTS.md.

## 2. Deploy it

Put it on any host that runs Node, at your domain, with `POLIS_SITE` and `POLIS_DISPLAY` set
(`POLIS_DISPLAY=https://example.com`). Then check the confirmation file answers and names your site:

```bash
curl -s https://example.com/.well-known/polis-projection
```

Your website is not a polis site of its own: don't `polis register` it.

## 3. Authorise the website

On polis.pub, in the app: **Enhance → Your own website → Add a website**, and give your domain. polis.pub reads your
website's confirmation file first and refuses until it names your site. Then your site signs a record naming your
website: your site's half, and the one that counts, because only you can make it. An agent connected to your site can
check the website for you, but can't add it. On a site you run yourself, the same is `polis projection add example.com`
([command reference](../../cli/user/command-reference.md#polis-projection)).

## 4. Add the webhook and its secret

The webhook is how your website learns that you published, edited or removed a post. In the app: **Enhance → Webhooks →
Add a webhook**, *When: you post*, address `https://example.com/polis-webhook`. Or ask your agent to *"notify my website
when I post"*: an agent's webhook to a website you've authorised goes live at once.

The app shows the webhook's **secret once**. Set it as `POLIS_WEBHOOK_SECRET` on your host and redeploy. Keep it out of
your repository and out of browser code. If you lose it, remove the webhook and add it again.

Each delivery is a `POST` carrying a `Polis-Signature` header, an HMAC of its body under that secret. `handleWebhook`
checks it before anything else: over the exact bytes received, in constant time, and refusing one more than five minutes
old. A delivery carries no post content; your website reads the post from your site. Every field and event:
[webhooks](../../api/developer/reference.md#webhooks).

Then press **Test** on the webhook's row. *"Sent a signed ping: it answered"* means the address and the secret are right.
If it didn't answer, the webhook's deliveries show what your website said: `401` means the secret doesn't match.

**Not in JavaScript?** The check is short in any language. In Python, with nothing to install:

```python
import hashlib, hmac, time

def verify(raw_body: bytes, header: str, secret: str, tolerance: int = 300) -> bool:
    parts = dict(p.strip().split("=", 1) for p in header.split(",") if "=" in p)
    t, v1 = parts.get("t", ""), parts.get("v1", "")
    if not t.isdigit() or not v1 or abs(time.time() - int(t)) > tolerance:
        return False
    want = hmac.new(secret.encode(), t.encode() + b"." + raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(want, v1)
```

The secret is used whole, `whsec_` and all.

**Testing your handler.** `signWebhook(secret, rawBody)` makes the `Polis-Signature` header a real delivery carries, so you
can post a test event to your own route, on localhost too:

```js
import { signWebhook } from '@polis-pub/sdk';
const body = JSON.stringify({ id: 'test-1', event: 'ping' });
await fetch('http://localhost:3000/polis-webhook', {
  method: 'POST', body, headers: { 'polis-signature': await signWebhook(process.env.POLIS_WEBHOOK_SECRET, body) },
});
```

**A website built ahead of time** (a static site) can point the webhook at its host's build hook instead, so each post
starts a rebuild. A build hook can't check the signature, so anyone who learns its address can start a rebuild.

## 5. Check it from outside

At [validate.polis.pub](https://validate.polis.pub), enter your website's domain. Or, with polis installed:

```bash
polis validate https://example.com
```

Either one reads your confirmation file, checks the record your polis site signed for your website against your site's
key, checks your three newest posts are served at their addresses on your website, and then checks your polis site as a
whole. For vdibart.com all three website checks pass: *"the confirmation file names https://vdibart.polis.pub"*,
*"https://vdibart.polis.pub authorised https://vdibart.com: its signed record verifies against its key"*, and *"3
newest posts are served at their addresses"*. A confirmation file with no signed record fails: anyone can publish a
file naming any site.

## With Next.js

[`@polis-pub/next`](../../../sdk/packages/next/README.md) does the website's side of steps 1 and 4 for a Next.js app: routes for the webhook,
the confirmation file and on-demand refresh, a cached fetch, and the comments widget as a component.

```bash
npm install @polis-pub/sdk @polis-pub/next
```

Its README is the setup, and vdibart.com is built with it.
