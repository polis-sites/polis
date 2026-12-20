// SPDX-License-Identifier: Apache-2.0
// A polis site's webhook: a signed POST telling your website that something
// changed (a post published, republished or unpublished). It carries no
// content; read the post from the site (getPost).
//
// THE SIGNATURE. Header `Polis-Signature: t=<unix seconds>,v1=<hex>`, where v1
// is HMAC-SHA256, under the secret you were shown once when the webhook was
// made, of `<t>.<the exact body bytes>`. verifyWebhook checks it in constant
// time and refuses a t more than five minutes from now (a replay). Delivery is
// at least once: skip an event id you have already handled.

const enc = new TextEncoder();

/** How old a signature may be. */
export const SIGNATURE_TOLERANCE_SECONDS = 300;

async function hmacHex(secret, message) {
  const key = await crypto.subtle.importKey('raw', enc.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  const sig = await crypto.subtle.sign('HMAC', key, enc.encode(message));
  return [...new Uint8Array(sig)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

function constantTimeEqual(a, b) {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

/**
 * Check a webhook delivery's signature. Pass the raw body text, exactly as
 * received (parse it only after this passes).
 * @param {string} rawBody the request body, unparsed
 * @param {string | null} signatureHeader the Polis-Signature header
 * @param {string} secret the webhook's secret (whsec_…)
 * @param {{ now?: number, tolerance?: number }} [opts] now in ms; tolerance in seconds
 * @returns {Promise<boolean>}
 * @example
 * if (!(await verifyWebhook(body, req.headers.get('polis-signature'), process.env.POLIS_WEBHOOK_SECRET))) return new Response('', { status: 401 });
 */
export async function verifyWebhook(rawBody, signatureHeader, secret, opts = {}) {
  if (!signatureHeader || !secret) return false;
  let t = '', v1 = '';
  for (const part of String(signatureHeader).split(',')) {
    const [k, v] = part.trim().split('=');
    if (k === 't') t = v; else if (k === 'v1') v1 = v;
  }
  const sec = Number(t);
  if (!t || !v1 || !Number.isFinite(sec)) return false;
  const now = (opts.now ?? Date.now()) / 1000;
  if (Math.abs(now - sec) > (opts.tolerance ?? SIGNATURE_TOLERANCE_SECONDS)) return false;
  const want = await hmacHex(secret, t + '.' + rawBody);
  return constantTimeEqual(want, v1);
}

/**
 * Sign a body as a polis site does (for tests of your own receiver).
 * @param {string} secret
 * @param {string} rawBody
 * @param {number} [nowMs]
 * @returns {Promise<string>} the Polis-Signature header value
 * @example
 * const sig = await signWebhook('whsec_test', body); // then POST body to your route with Polis-Signature: sig
 */
export async function signWebhook(secret, rawBody, nowMs = Date.now()) {
  const t = String(Math.floor(nowMs / 1000));
  return 't=' + t + ',v1=' + (await hmacHex(secret, t + '.' + rawBody));
}

/**
 * The event names a webhook carries, and the hook each one calls.
 * @example EVENT_HOOKS['post.published'] // 'onPublish'
 * @type {Record<string, 'onPublish' | 'onUpdate' | 'onUnpublish' | 'onPing'>}
 */
export const EVENT_HOOKS = {
  'post.published': 'onPublish',
  'post.updated': 'onUpdate',
  'post.unpublished': 'onUnpublish',
  ping: 'onPing',
};

/**
 * Verify a delivery and call the hook for its event. Frameworks wrap this
 * (@polis-pub/next's polisWebhook does).
 * @param {{ rawBody: string, signature: string | null, secret: string,
 *   hooks: { onPublish?: Function, onUpdate?: Function, onUnpublish?: Function, onPing?: Function },
 *   seen?: (id: string) => boolean | Promise<boolean>, now?: number }} args
 * @returns {Promise<{ status: number, event?: import('./formats').WebhookEvent, run?: () => Promise<void> }>}
 *   status 401 for a bad signature, 400 for a body that is not an event, 200 otherwise; `run` calls the hook
 *   (call it after answering, so a slow handler never trips the site's timeout).
 * @example
 * const r = await handleWebhook({ rawBody, signature: req.headers.get('polis-signature'), secret, hooks: { onPublish: rebuild } });
 * if (r.status !== 200) return new Response(null, { status: r.status });
 * queueMicrotask(() => r.run && r.run()); return new Response('ok');
 */
export async function handleWebhook({ rawBody, signature, secret, hooks, seen, now }) {
  if (!(await verifyWebhook(rawBody, signature, secret, { now }))) return { status: 401 };
  let event;
  try { event = JSON.parse(rawBody); } catch { return { status: 400 }; }
  if (!event || typeof event.event !== 'string') return { status: 400 };
  if (seen && event.id && (await seen(event.id))) return { status: 200, event };
  const hook = hooks && hooks[EVENT_HOOKS[event.event]];
  return { status: 200, event, run: async () => { if (hook) await hook(event); } };
}
