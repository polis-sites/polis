# @polis-pub/next

polis for Next.js (App Router, 14 and up). Three route handlers and a fetch, and `polis.route` (from
`@polis-pub/sdk`) for the pages:

```sh
npm install @polis-pub/sdk @polis-pub/next
```

| Export | What it is |
|---|---|
| `polisFetch` | The fetch to give `createPolis`: every read is cached and tagged, so the routes below can refresh it |
| `createPolisFetch({ others })` | The same, when an hour is the wrong wait for *other* sites' posts (seconds) |
| `polisWebhook` | The polis site's signed publish webhook: verifies, answers at once, refreshes the post's pages |
| `polisRefresh` | Re-read everything from the polis site on demand, with no post (closed without a secret) |
| `polisPostRedirect` | A landing route for links that carry only a post's source (`?source=…`), from before polis.pub linked to posts directly |
| `PolisComments` (`@polis-pub/next/comments`) | polis's comments and follow widget for one post |

See `@polis-pub/sdk`'s AGENTS.md for how polis works and what every page showing a post must carry, and
[your own website](https://github.com/polis-sites/polis/blob/main/docs/general/guides/your-own-website.md) for the owner's side: what stays on polis.pub, and checking it from outside.

## Set it up

Starting a new app? Make it with Cache Components off:

```sh
npx create-next-app@latest my-site --app --no-cache-components
```

⚠️ **Turn Cache Components off in an app you already have, too**: take `cacheComponents` and `partialPrefetching` out
of `next.config`. New Next.js apps have it on by default. With it on, the `/.well-known/polis-projection` route below
doesn't build, and a page that isn't a post answers `200` where it should answer `404`.

### 1. Settings

| Variable | Value | When |
|---|---|---|
| `POLIS_SITE` | the polis site, e.g. `https://vdibart.polis.pub` | from the start |
| `POLIS_DISPLAY` | your website's origin, e.g. `https://vdibart.com` | from the start |
| `POLIS_REFRESH_SECRET` | a long random string **you make**: `openssl rand -hex 32` | when you want on-demand refresh |
| `POLIS_WEBHOOK_SECRET` | the secret the polis site shows **once** when you add the webhook | step 5 |

Locally they go in `.env.local`; on Vercel, in *Settings → Environment Variables* (mark the two secrets
*Sensitive*). A change to them takes effect on the next deployment.

### 2. One reader, with `polisFetch`

```js
// lib/polis.js
import { createPolis } from '@polis-pub/sdk';
import { polisFetch } from '@polis-pub/next';

export const polis = createPolis({ site: process.env.POLIS_SITE, display: process.env.POLIS_DISPLAY, fetch: polisFetch });
```

Every page reads through this `polis`. A bare `fetch` of the site would be cached with no tag, and nothing below
could refresh it.

**What your webhook doesn't announce waits up to an hour.** The webhook tells your website when *your* polis site
publishes a post; nothing tells it when another site does, when someone comments, or when the site follows someone
or changes its profile. So `polis.at(otherSite)`, `polis.getLatest()`, `getComments`, `getFollowing` and `getProfile`
are read again once they are an hour old, on the next visit to the page after that (that visitor still gets the old page). To change the
hour, pass `fetch: createPolisFetch({ others: 600 })`, in seconds.

### 3. The routes

```js
// app/polis-webhook/route.js
import { polisWebhook } from '@polis-pub/next';
export const POST = polisWebhook({ secret: process.env.POLIS_WEBHOOK_SECRET });

// app/polis/refresh/route.js
import { polisRefresh } from '@polis-pub/next';
export const POST = polisRefresh({ secret: process.env.POLIS_REFRESH_SECRET });

// app/[...path]/page.js: every post at its address (see "Posts at their addresses")
import { notFound, permanentRedirect } from 'next/navigation';
import { polis } from '@/lib/polis';
export default async function Page({ params }) {
  const r = await polis.route('/' + (await params).path.join('/'));
  if (!r) notFound();
  if (r.status === 308) permanentRedirect(r.location);
  const post = await polis.getPost(r.post);
  // ...render it, with <link rel="canonical" href={r.canonical}>
}

// app/polis/post/route.js
import { polisPostRedirect } from '@polis-pub/next';
import { polis } from '@/lib/polis';
export const GET = polisPostRedirect({ polis });

// app/.well-known/polis-projection/route.js
import { polis } from '@/lib/polis';
export const dynamic = 'force-static';
export const GET = () => new Response(polis.projectionFile({ posts: '/polis/post' }), { headers: { 'content-type': 'application/json' } });
```

The webhook, refresh and landing routes' paths are yours to choose. Only `/.well-known/polis-projection` is
fixed, and the `posts` you name there must be the landing route's path.

#### Posts at their addresses

polis.pub links to each post **at its address on your website**, with no redirect: the post's own path when its
author chose one (`post.pagePath`, e.g. `/writing/my-post`), else `/posts/<date>/<slug>.html`. A request for a
projected post on polis.pub answers one permanent redirect to that same address. So serve every post there, with
a catch-all page that asks `polis.route(path)`:

- `{ status: 200, post, canonical }`: the post; render it, with `canonical` as its canonical address;
- `{ status: 308, location }`: send the reader on with `permanentRedirect` (an address the post moved away from,
  or its polis address when you map it elsewhere);
- `null`: not a post (`notFound()`).

To put posts at paths of your own, give `createPolis` a `resolvePath(pagePath, post)` hook: `route` then serves
your paths, and answers a post's polis address with one permanent redirect to yours, or with the post itself and
your path as canonical when you pass `fallback: 'serve'`. A specific page of your own (`app/posts/[date]/[slug]`)
still wins over the catch-all for the paths it matches.

### 4. Deploy, then authorise the website

On the polis site, once the website's `/.well-known/polis-projection` answers: in the owner app, **Enhance →
Your own website → Add a website**, or `polis projection add <your domain>`. This is the owner's own act; an agent can check
the website first (`polis projection check <your domain>`), but can't sign it.

Your website is not a polis site of its own. If its domain (or its `www.` twin) is also registered with the
discovery service as one, from an earlier experiment say, the check and the add both warn you, naming it: the
network would list you twice, once by your website and once as that separate, probably empty, site. The add still
goes ahead. To remove the extra registration, run `polis unregister` on the polis instance that holds its key
(with `POLIS_BASE_URL` set to that address); nothing else can remove it for you.

### 5. Add the webhook

On the polis site, add a webhook pointing at `https://<your website>/polis-webhook`: **Enhance → Webhooks →
Add a webhook**, *When: you post* (the sentence `all posts from me`), or ask your agent to *"notify my website
when I post"*. Copy the secret it shows (once) into
`POLIS_WEBHOOK_SECRET`, and redeploy.

### 6. Check each piece

```sh
SITE=https://vdibart.com

# The confirmation file answers, naming the polis site:
curl -s $SITE/.well-known/polis-projection

# The webhook refuses anything unsigned (401):
curl -s -o /dev/null -w '%{http_code}\n' -X POST $SITE/polis-webhook

# The refresh route: 401 with a wrong secret, 200 {"refreshed":true} with yours,
# 404 if POLIS_REFRESH_SECRET isn't set on this deployment:
curl -s -X POST -H "Authorization: Bearer $POLIS_REFRESH_SECRET" $SITE/polis/refresh
```

Then **send a test ping** from the webhook's row in **Enhance → Webhooks**: *"Sent a signed ping: it answered"*
means the address and secret are right.
Finally, check it from outside: **validate.polis.pub** with your domain, or `polis validate <your domain>`. Both
find your `/.well-known/polis-projection`, check the two halves (your file names the site, and the site's signed
record names your website), check that the site's newest posts are served at their addresses on your website, and
then validate the polis site itself.

## Keeping it fresh

| You want… | Do this |
|---|---|
| a new post to appear | nothing: the webhook refreshes that post's page and the post list |
| another site's new post, a new comment, a new follow or a profile change to appear | nothing: it is read again after an hour, or after the `others` you gave `createPolisFetch` |
| a design change to appear | deploy: every deployment renders every page from the current code |
| everything re-read now (a fresh start, a webhook that was down) | `curl -X POST -H "Authorization: Bearer $POLIS_REFRESH_SECRET" https://<your website>/polis/refresh` |

The refresh expires every cached polis read; the next request for each page renders it from fresh files. Keep the
secret out of browser code and out of the repository: anyone holding it can make your site re-read everything
(harmless, but it's your quota).

Licensed under [Apache-2.0](LICENSE).
