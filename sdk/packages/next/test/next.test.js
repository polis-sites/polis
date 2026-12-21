// sh sdk/test.sh
import test from 'node:test';
import assert from 'node:assert';
import { signWebhook } from '@polis-pub/sdk';
import { polisWebhook, tagsFor, polisFetch, TAG_POSTS } from '../src/index.js';

const SITE = 'https://vdibart.polis.pub';
const event = (name) => JSON.stringify({ id: 'evt_' + name, event: name, site: SITE, object: { type: 'pub.polis.post', url: SITE + '/posts/20260908/x.html', source: SITE + '/content/pub.polis.core/post/20260908/x.md' }, at: 't' });
const req = (body, sig) => new Request('https://vdibart.com/polis-webhook', { method: 'POST', body, headers: sig ? { 'polis-signature': sig } : {} });

test('a signed publish answers at once, then revalidates the post and the list and runs the hook', async () => {
  const revalidated = [];
  const later = [];
  let hooked = null;
  const POST = polisWebhook({
    secret: 'whsec_s',
    onPublish: (e) => { hooked = e.id; },
    _next: { revalidateTag: (t, profile) => { assert.deepEqual(profile, { expire: 0 }); revalidated.push(t); }, after: (fn) => later.push(fn) },
  });
  const body = event('post.published');
  const res = await POST(req(body, await signWebhook('whsec_s', body)));
  assert.equal(res.status, 200);
  assert.equal(hooked, null, 'the work waits until after the response');
  await later[0]();
  assert.deepEqual(revalidated, [TAG_POSTS, 'polis:post:' + SITE + '/posts/20260908/x.html']);
  assert.equal(hooked, 'evt_post.published');
});

test('a bad or missing signature is refused and nothing runs', async () => {
  const POST = polisWebhook({ secret: 'whsec_s', onPublish: () => assert.fail('ran'), _next: { revalidateTag: () => assert.fail('revalidated') } });
  const body = event('post.published');
  assert.equal((await POST(req(body, await signWebhook('whsec_other', body)))).status, 401);
  assert.equal((await POST(req(body, null))).status, 401);
});

test('a ping revalidates nothing; without after, the work is done before answering', async () => {
  const revalidated = [];
  let pinged = false;
  const POST = polisWebhook({ secret: 'whsec_s', onPing: () => { pinged = true; }, _next: { revalidateTag: (t) => revalidated.push(t) } });
  const body = event('ping');
  const res = await POST(req(body, await signWebhook('whsec_s', body)));
  assert.equal(res.status, 200);
  assert.equal(pinged, true);
  assert.deepEqual(revalidated, []);
});

test('reads are tagged so a webhook refreshes exactly what changed', async () => {
  const seen = [];
  const prev = globalThis.fetch;
  globalThis.fetch = async (u, init) => { assert.equal(init.cache, 'force-cache'); seen.push(init.next.tags); return new Response('x'); };
  try {
    await polisFetch(SITE + '/content/pub.polis.core/index.jsonl');
    await polisFetch(SITE + '/content/pub.polis.core/post/20260908/x.md');
  } finally { globalThis.fetch = prev; }
  assert.deepEqual(seen, [['polis', TAG_POSTS], ['polis', ...tagsFor(JSON.parse(event('post.published'))).slice(1)]]);
});

test('the landing route sends a redirected post to the website\'s own page for it, and never off the website', async () => {
  const { createPolis } = await import('@polis-pub/sdk');
  const { polisPostRedirect } = await import('../src/index.js');
  const polis = createPolis({ site: SITE, display: 'https://vdibart.com' });
  const GET = polisPostRedirect({ polis });
  const at = (q) => GET(new Request('https://vdibart.com/polis/post' + q)).headers.get('location');
  assert.equal(at('?source=' + encodeURIComponent(SITE + '/content/pub.polis.core/post/20260908/x.md')), '/posts/20260908/x.html');
  assert.equal(at('?source=' + encodeURIComponent('https://evil.example/content/pub.polis.core/post/x.md')), '/');
  assert.equal(at(''), '/');
});

test('a custom mapping cannot make the landing route leave the website', async () => {
  const { createPolis } = await import('@polis-pub/sdk');
  const { polisPostRedirect } = await import('../src/index.js');
  const polis = createPolis({ site: SITE, display: 'https://vdibart.com', hooks: { resolveLink: () => 'https://x//evil.example/path' } });
  const res = polisPostRedirect({ polis })(new Request('https://vdibart.com/polis/post?source=' + encodeURIComponent(SITE + '/content/pub.polis.core/post/1/x.md')));
  assert.ok(!res.headers.get('location').startsWith('//'), res.headers.get('location'));
});

test('the refresh route expires every polis read, only with the secret, and is closed without one', async () => {
  const { polisRefresh } = await import('../src/index.js');
  const expired = [];
  const _next = { revalidateTag: (t, p) => expired.push([t, p]) };
  const call = (h, auth) => h(new Request('https://vdibart.com/polis/refresh', { method: 'POST', headers: auth ? { authorization: auth } : {} }));
  const POST = polisRefresh({ secret: 's3cret', _next });
  assert.equal((await call(POST, 'Bearer wrong')).status, 401);
  assert.equal((await call(POST, null)).status, 401);
  assert.equal(expired.length, 0);
  assert.equal((await call(POST, 'Bearer s3cret')).status, 200);
  assert.deepEqual(expired, [['polis', { expire: 0 }]]);
  assert.equal((await call(polisRefresh({ secret: undefined, _next }), 'Bearer ')).status, 404);
});

// A post at its author's own path is read and refreshed under the same tag as
// its page (the webhook's object.url); a move refreshes the old page too.
test('a custom-path post is refreshed by its webhook, and a move refreshes its old page', async () => {
  const seen = [];
  const prev = globalThis.fetch;
  globalThis.fetch = async (u, init) => { seen.push(init.next.tags); return new Response('x'); };
  try {
    await polisFetch(SITE + '/content/pub.polis.core/post/music/boogie.md');
  } finally { globalThis.fetch = prev; }
  const moved = { event: 'post.updated', object: { url: SITE + '/music/boogie', previous_url: SITE + '/writing/boogie-woogier' } };
  const tags = tagsFor(moved);
  assert.ok(tags.includes(seen[0][1]), JSON.stringify({ tags, read: seen[0] }));
  assert.ok(tags.includes('polis:post:' + SITE + '/writing/boogie-woogier'));
});

test('another site\'s reads expire; the displayed site\'s wait for its webhook', async () => {
  const { createPolis } = await import('@polis-pub/sdk');
  const { createPolisFetch } = await import('../src/index.js');
  const BOB = 'https://bob.example';
  const read = async (fetchImpl) => {
    const seen = {};
    const prev = globalThis.fetch;
    globalThis.fetch = async (u, init) => {
      assert.equal(init.cache, 'force-cache');
      assert.ok(!('polis' in init), 'the mark is for polisFetch, not for the platform');
      seen[new URL(u).host] = init.next.revalidate;
      return new Response(String(u).includes('/pql/') ? '{}' : '');
    };
    try {
      const polis = createPolis({ site: SITE, fetch: fetchImpl });
      await polis.at(BOB).getPosts();
      await polis.getLatest();
      await polis.getPosts();
      assert.equal(seen['vdibart.polis.pub'], undefined, 'the displayed site never expires on a timer');
      await polis.at(BOB).at(SITE).getPosts();
      assert.equal(seen['vdibart.polis.pub'], undefined, 'nor when reached back from another site');
    } finally { globalThis.fetch = prev; }
    return seen;
  };
  const byDefault = await read(polisFetch);
  assert.equal(byDefault['bob.example'], 3600);
  assert.equal(byDefault['ds.polis.pub'], 3600);
  assert.equal((await read(createPolisFetch({ others: 600 })))['bob.example'], 600);
  for (const others of [0, -1, false, 1.5]) assert.throws(() => createPolisFetch({ others }), /seconds/);
});

test('what no webhook announces expires: comments, follows, profile; posts and the index wait', async () => {
  const { createPolis } = await import('@polis-pub/sdk');
  const seen = {};
  const prev = globalThis.fetch;
  globalThis.fetch = async (u, init) => {
    assert.ok(!('polis' in init), 'the mark is for polisFetch, not for the platform');
    seen[new URL(u).pathname] = init.next.revalidate;
    const p = new URL(u).pathname;
    if (p.startsWith('/pql/')) return new Response('{}');
    if (p.endsWith('index.jsonl')) return new Response(JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/20261201/x.md', title: 'x', published: '2026-12-01T00:00:00Z' }) + '\n');
    if (p.endsWith('.md')) return new Response('---\ntitle: x\npublished: 2026-12-01T00:00:00Z\n---\nbody\n');
    return new Response('{}');
  };
  try {
    const polis = createPolis({ site: SITE, fetch: polisFetch });
    const [post] = await polis.getPosts();
    await polis.getPost(post);
    await polis.getComments(post);
    await polis.getFollowing();
    await polis.getProfile();
  } finally { globalThis.fetch = prev; }
  const at = (frag) => Object.keys(seen).find((k) => k.includes(frag));
  for (const p of ['/pql/', 'following.json', '/.well-known/polis']) assert.equal(seen[at(p)], 3600, p);
  for (const p of ['index.jsonl', '20261201/x.md']) assert.equal(seen[at(p)], undefined, p + ' waits for the webhook');
});
