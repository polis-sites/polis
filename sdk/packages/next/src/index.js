// SPDX-License-Identifier: Apache-2.0
// @polis-pub/next — polis for Next.js.
//
// polisWebhook: a route handler for polis's signed publish webhook. It checks
// the signature, answers at once, and then revalidates the pages that show the
// post (by cache tag) and calls your hooks, after the response (next/server's
// after), so a slow renderer never trips the site's timeout.
//
// polisFetch: the fetch to give createPolis in server components, so every read
// of the site is cache-tagged and a webhook refreshes exactly what it changed.
// Reads no webhook announces (other sites, and the displayed site's comments,
// follow list and profile) expire after an hour.
//
// PolisComments (import from '@polis-pub/next/comments'): polis's comments and
// follow widget for a post, a client component, kept apart so a webhook route
// never loads React.

import { handleWebhook } from '@polis-pub/sdk';

/** The cache tags a polis read or event touches. */
export const TAG_POSTS = 'polis:posts';
/** On EVERY polis read: what polisRefresh expires. */
export const TAG_ALL = 'polis';
/** @param {string} pageUrl a post's page address on the polis site */
export const tagForPost = (pageUrl) => 'polis:post:' + pageUrl;

/**
 * The tags an event changes: the list, and the post itself.
 * @param {import('@polis-pub/sdk').WebhookEvent} event
 * @returns {string[]}
 */
export function tagsFor(event) {
  const tags = [TAG_POSTS];
  if (event && event.object && event.object.url) tags.push(tagForPost(event.object.url));
  // A post its author moved: its old page changes too (it now leads to the new one).
  if (event && event.object && event.object.previous_url) tags.push(tagForPost(event.object.previous_url));
  return tags;
}

/**
 * A post's page address on its site, from its source path under post/
 * (without .md): its author's own path (two parts or more, not starting with
 * an 8-digit date), else /posts/<date>/<slug>.html. The SDK's rule.
 */
function pageOf(origin, rest) {
  const parts = rest.split('/');
  return parts.length >= 2 && !/^[0-9]{8}$/.test(parts[0]) ? origin + '/' + rest : origin + '/posts/' + rest + '.html';
}

function tagsForURL(u) {
  const url = String(u);
  if (url.endsWith('/content/pub.polis.core/index.jsonl')) return [TAG_ALL, TAG_POSTS];
  const m = url.match(/^(https?:\/\/[^/]+)\/content\/pub\.polis\.core\/post\/(.+)\.md$/);
  if (m) return [TAG_ALL, tagForPost(pageOf(m[1], m[2]))];
  return [TAG_ALL];
}

/** How long a read of another site may be kept, in seconds, unless you say otherwise: an hour. */
export const OTHERS_REVALIDATE = 3600;

/**
 * A fetch for createPolis that tags each read for revalidation. What the
 * displayed site publishes is kept until its webhook (or polisRefresh) expires
 * it. A read of ANOTHER site (polis.at(site), the discovery service) has no
 * webhook to refresh it, so it expires after `others` seconds.
 * @param {{ others?: number }} [options] others: seconds, default 3600
 * @returns {typeof fetch}
 * @example const polis = createPolis({ site, fetch: createPolisFetch({ others: 600 }) });
 */
// ⚠️ cache: 'force-cache' is the point, not a detail: since Next 15 a fetch is
// not cached unless it asks, and a tag on an uncached read revalidates nothing.
// The webhook is what keeps these fresh.
export function createPolisFetch(options = {}) {
  const others = options.others === undefined ? OTHERS_REVALIDATE : options.others;
  // Next keeps a read forever at false and not at all at 0: neither is an expiry.
  if (!Number.isInteger(others) || others < 1) throw new Error('others is a whole number of seconds, 1 or more');
  return (input, init = {}) => {
    const { polis, ...rest } = /** @type {any} */ (init);
    const next = { ...(polis && polis.other ? { revalidate: others } : {}), ...(rest.next || {}) };
    next.tags = tagsForURL(typeof input === 'string' ? input : input.url);
    return fetch(input, { cache: 'force-cache', ...rest, next });
  };
}

/**
 * createPolisFetch with its defaults: other sites' posts at most an hour old.
 * @example const polis = createPolis({ site, fetch: polisFetch });
 * @type {typeof fetch}
 */
export const polisFetch = createPolisFetch();

// Expire at once: the owner just published, so the next reader gets the new
// page. (Next 16 requires the profile; 14 and 15 ignore it.)
const EXPIRE_NOW = { expire: 0 };

async function nextHelpers(injected) {
  if (injected) return injected;
  const out = {};
  try { out.revalidateTag = (await import('next/cache')).revalidateTag; } catch { /* not in Next */ }
  try { out.after = (await import('next/server')).after; } catch { /* Next before 15 */ }
  return out;
}

/**
 * The route handler for polis's webhook. Put it at a route of your own
 * choosing (e.g. app/polis-webhook/route.js) and give that address to the
 * site's webhook (all posts from me).
 * @param {{
 *   secret: string,
 *   onPublish?: (event: any) => any, onUpdate?: (event: any) => any,
 *   onUnpublish?: (event: any) => any, onPing?: (event: any) => any,
 *   revalidate?: boolean,
 *   seen?: (id: string) => boolean | Promise<boolean>,
 * }} options revalidate (default true) revalidates the event's tags before your hook runs.
 * @returns {(request: Request) => Promise<Response>}
 * @example
 * // app/polis-webhook/route.js
 * import { polisWebhook } from '@polis-pub/next';
 * export const POST = polisWebhook({
 *   secret: process.env.POLIS_WEBHOOK_SECRET,
 *   onPublish: async (event) => { await renderSheetMusic(event.object.source); },
 * });
 */
export function polisWebhook(options) {
  const { secret, revalidate = true, seen } = options;
  return async function POST(request) {
    const rawBody = await request.text();
    const r = await handleWebhook({
      rawBody, signature: request.headers.get('polis-signature'), secret, seen,
      hooks: { onPublish: options.onPublish, onUpdate: options.onUpdate, onUnpublish: options.onUnpublish, onPing: options.onPing },
    });
    if (r.status !== 200) return new Response(null, { status: r.status });
    const next = await nextHelpers(options._next);
    const work = async () => {
      if (revalidate && r.event && r.event.event !== 'ping' && next.revalidateTag) {
        for (const t of tagsFor(r.event)) next.revalidateTag(t, EXPIRE_NOW);
      }
      if (r.run) await r.run();
    };
    if (next.after) next.after(work); else await work();
    return Response.json({ received: true });
  };
}

/**
 * A landing route for links that carry only a post's signed source
 * (`?source=…`): links polis.pub made before it linked to a post's address
 * directly, and tools that know only the source. It sends the reader on to
 * your own address for the post (polis.displayURL) with one permanent
 * redirect, and to your home page for anything it does not recognise. Only
 * ever a path on your own website. Posts themselves are served at their
 * addresses by a catch-all route (polis.route).
 * @param {{ polis: ReturnType<import('@polis-pub/sdk').createPolis> | ReturnType<import('@polis-pub/sdk').createPolis>[] }} options
 *   one createPolis(...) per site your website displays
 * @returns {(request: Request) => Response}
 * @example
 * // app/polis/post/route.js
 * import { polisPostRedirect } from '@polis-pub/next';
 * export const GET = polisPostRedirect({ polis });
 */
export function polisPostRedirect({ polis }) {
  const sites = Array.isArray(polis) ? polis : [polis];
  return function GET(request) {
    const url = new URL(request.url);
    const source = url.searchParams.get('source') || '';
    let to = '/';
    for (const p of sites) {
      const d = p.displayURL(source);
      if (d) { to = d; break; }
    }
    // Only ever this website: a full address on another host becomes its path.
    let dest;
    try {
      const u = new URL(to, url.origin);
      dest = u.origin === url.origin ? u.pathname + u.search + u.hash : u.pathname;
    } catch { dest = '/'; }
    // Never a protocol-relative "//host": collapse leading slashes to one.
    dest = '/' + String(dest || '').replace(/^\/+/, '');
    return new Response(null, { status: 308, headers: { location: dest, 'cache-control': 'public, max-age=300' } });
  };
}

/**
 * A route that re-reads everything from the polis site on demand, without a
 * post: it expires every cached polis read (TAG_ALL), so the next request
 * renders from fresh files. For a deploy you want to start clean, a missed
 * webhook, or curiosity. Protect it with a secret of your own, sent as
 * `Authorization: Bearer <secret>`; it answers 401 to anything else and 404
 * when no secret is set, so it is never open.
 * (A design change needs none of this: a new deployment renders every page.)
 * @param {{ secret: string | undefined }} options
 * @returns {(request: Request) => Promise<Response>}
 * @example
 * // app/polis/refresh/route.js, then:
 * //   curl -X POST -H "Authorization: Bearer $POLIS_REFRESH_SECRET" https://vdibart.com/polis/refresh
 * export const POST = polisRefresh({ secret: process.env.POLIS_REFRESH_SECRET });
 */
export function polisRefresh(options) {
  return async function POST(request) {
    const secret = options.secret || '';
    if (!secret) return new Response(null, { status: 404 });
    const got = (request.headers.get('authorization') || '').replace(/^Bearer\s+/i, '');
    if (!(await sameSecret(got, secret))) return new Response(null, { status: 401 });
    const next = await nextHelpers(options._next);
    if (next.revalidateTag) next.revalidateTag(TAG_ALL, EXPIRE_NOW);
    return Response.json({ refreshed: true });
  };
}

// Compared by digest, so the time taken says nothing about the secret.
async function sameSecret(a, b) {
  const enc = new TextEncoder();
  const [x, y] = await Promise.all([a, b].map((s) => crypto.subtle.digest('SHA-256', enc.encode(s))));
  const u = new Uint8Array(x), v = new Uint8Array(y);
  let d = 0;
  for (let i = 0; i < u.length; i++) d |= u[i] ^ v[i];
  return d === 0;
}
