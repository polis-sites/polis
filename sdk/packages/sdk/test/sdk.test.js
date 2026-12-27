// node --test sdk/packages/sdk/test/
import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import { createPolis, verifyWebhook, signWebhook, handleWebhook, projectionFile, relMe, parseFrontmatter, social } from '../src/index.js';

const SITE = 'https://vdibart.polis.pub';
const post1 = [
  '---',
  'title: Drop 2 chords',
  'published: 2026-09-08T12:00:00Z',
  'current-version: sha256:aa',
  'license:',
  '  profile: pub.polis.license.reserved/1',
  '  train-ai: n',
  '  terms: https://vdibart.polis.pub/license',
  'signature: SSHSIG',
  '---',
  'Some voicings. ![chart](/images/abc.webp) and [the first](/posts/20260901/first.html).',
  '',
].join('\n');

const files = {
  [SITE + '/content/pub.polis.core/index.jsonl']:
    JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/20260901/first.md', title: 'First', published: '2026-09-01T00:00:00Z', current_version: 'sha256:01' }) + '\n' +
    JSON.stringify({ type: 'comment', path: 'content/pub.polis.core/comment/20260902/c.md', title: 'Re' }) + '\n' +
    JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/20260908/drop-2-chords.md', title: 'Drop 2 chords', published: '2026-09-08T12:00:00Z', current_version: 'sha256:aa' }) + '\n',
  [SITE + '/content/pub.polis.core/post/20260908/drop-2-chords.md']: post1,
  [SITE + '/content/pub.polis.core/follow/following.json']: JSON.stringify({ version: '1', following: [{ url: 'https://bob.polis.pub' }] }),
  [SITE + '/.well-known/polis']: JSON.stringify({ author: 'Vincent', public_key: 'ssh-ed25519 AAAA' }),
};
const fakeFetch = async (u) => {
  const body = files[u];
  return { ok: body !== undefined, status: body !== undefined ? 200 : 404, text: async () => body ?? '' };
};

test('posts come newest first, comments left out, with page and source addresses', async () => {
  const polis = createPolis({ site: SITE, fetch: fakeFetch });
  const posts = await polis.getPosts();
  assert.deepEqual(posts.map((p) => p.title), ['Drop 2 chords', 'First']);
  assert.equal(posts[0].url, SITE + '/posts/20260908/drop-2-chords.html');
  assert.equal(posts[0].source, SITE + '/content/pub.polis.core/post/20260908/drop-2-chords.md');
});

test('a post comes with its frontmatter, its terms, and images and links resolved', async () => {
  const polis = createPolis({ site: SITE, display: 'https://vdibart.com', fetch: fakeFetch });
  for (const ref of [(await polis.getPosts())[0], SITE + '/posts/20260908/drop-2-chords.html']) {
    const p = await polis.getPost(ref);
    assert.equal(p.title, 'Drop 2 chords');
    assert.equal(p.license['train-ai'], 'n');
    assert.match(p.markdown, /!\[chart\]\(https:\/\/vdibart\.polis\.pub\/images\/abc\.webp\)/);
    assert.match(p.markdown, /\[the first\]\(https:\/\/vdibart\.com\/posts\/20260901\/first\.html\)/);
    assert.equal(polis.licenseNotice(p), 'No AI training on this work. Full terms: https://vdibart.polis.pub/license');
    assert.ok(p.raw.includes('signature: SSHSIG'), 'the signed file is kept as it is');
  }
});

test('a post\'s terms are in polis\'s own words, for every combination', () => {
  const polis = createPolis({ site: SITE });
  const cases = JSON.parse(readFileSync(new URL('./terms-vector.json', import.meta.url), 'utf8'));
  assert.equal(cases.length, 54);
  for (const { license, summary } of cases) {
    assert.equal(polis.licenseTerms({ license }).summary, summary, JSON.stringify(license));
  }
});

test('terms come with a link that is one; no licence, no notice', () => {
  const polis = createPolis({ site: SITE });
  const license = { profile: 'pub.polis.license.reserved/1', 'train-ai': 'n', terms: SITE + '/license' };
  assert.deepEqual(polis.licenseTerms({ license }), { summary: 'No AI training on this work.', url: SITE + '/license', profile: 'pub.polis.license.reserved/1' });
  assert.equal(polis.licenseTerms({ license: { ...license, terms: 'javascript:alert(1)' } }).url, '');
  assert.equal(polis.licenseTerms({ license: null }), null);
  assert.equal(polis.licenseNotice({ license: null }), '');
  const { licenseNotice } = polis;   // taken off the object, it still works
  assert.equal(licenseNotice({ license: { terms: SITE + '/license' } }), 'Full terms: ' + SITE + '/license');
});

test('the default resolveLink sends only post links to the website; the feed, terms, app and comments stay on the site', async () => {
  const S = 'https://links.polis.pub';
  const body = [
    '[a](https://links.polis.pub/posts/20260901/first.html) [b](/posts/20260901/first.html#top)',
    '[own](https://links.polis.pub/writing/my-post) [own2](/writing/my-post.html)',
    '[feed](https://links.polis.pub/feed.xml) [terms](/license) [profile](/license/reserved/1) [app](https://links.polis.pub/_/)',
    '[comment](/comments/20260902/c.html) [not a post](/notes/elsewhere) [out](https://example.com/x) [home](/)',
  ].join('\n');
  const site = {
    [S + '/content/pub.polis.core/index.jsonl']:
      JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/writing/my-post.md', title: 'Mine' }) + '\n',
    [S + '/content/pub.polis.core/post/20260910/links.md']: '---\ntitle: Links\n---\n' + body + '\n',
  };
  const read = [];
  const f = async (u) => { read.push(u); const b = site[u]; return { ok: b !== undefined, status: b !== undefined ? 200 : 404, text: async () => b ?? '' }; };
  const polis = createPolis({ site: S, display: 'https://example.org', fetch: f });
  const md = (await polis.getPost('content/pub.polis.core/post/20260910/links.md')).markdown;
  const href = (label) => md.match(new RegExp('\\[' + label + '\\]\\(([^)]+)\\)'))[1];
  assert.equal(href('a'), 'https://example.org/posts/20260901/first.html');
  assert.equal(href('b'), 'https://example.org/posts/20260901/first.html#top');
  assert.equal(href('own'), 'https://example.org/writing/my-post');
  assert.equal(href('own2'), 'https://example.org/writing/my-post.html');
  assert.equal(href('feed'), S + '/feed.xml');
  assert.equal(href('terms'), S + '/license');
  assert.equal(href('profile'), S + '/license/reserved/1');
  assert.equal(href('app'), S + '/_/');
  assert.equal(href('comment'), S + '/comments/20260902/c.html');
  assert.equal(href('not a post'), S + '/notes/elsewhere');
  assert.equal(href('out'), 'https://example.com/x');
  assert.equal(href('home'), S + '/');

  // A post whose links need no lookup reads no index; an unreadable index leaves a link on the site.
  read.length = 0;
  site[S + '/content/pub.polis.core/post/20260911/plain.md'] = '---\ntitle: P\n---\n[f](/feed.xml) [p](/posts/20260901/first.html)\n';
  await polis.getPost('content/pub.polis.core/post/20260911/plain.md');
  assert.ok(!read.some((u) => u.endsWith('index.jsonl')), 'no index read: ' + read.join(' '));
  delete site[S + '/content/pub.polis.core/index.jsonl'];
  assert.match((await polis.getPost('content/pub.polis.core/post/20260910/links.md')).markdown, /\[own\]\(https:\/\/links\.polis\.pub\/writing\/my-post\)/);

  // With no website named, every site-relative link is made absolute on the site.
  const bare = createPolis({ site: S, fetch: f });
  assert.match((await bare.getPost('content/pub.polis.core/post/20260911/plain.md')).markdown, /\[p\]\(https:\/\/links\.polis\.pub\/posts\/20260901\/first\.html\)/);
});

test('hooks replace the defaults, and a renderer is per content type', async () => {
  const polis = createPolis({
    site: SITE, fetch: fakeFetch,
    hooks: { resolveImage: (src) => 'https://cdn.example' + src, transformPost: (p) => ({ ...p, title: p.title.toUpperCase() }) },
  });
  const p = await polis.getPost('content/pub.polis.core/post/20260908/drop-2-chords.md');
  assert.equal(p.title, 'DROP 2 CHORDS');
  assert.match(p.markdown, /https:\/\/cdn\.example\/images\/abc\.webp/);
  assert.equal(polis.render(p), undefined);
  polis.renderType('pub.polis.post', (x) => '<h1>' + x.title + '</h1>');
  assert.equal(polis.render(p), '<h1>DROP 2 CHORDS</h1>');
});

test('profile and follow list are the site\'s own files', async () => {
  const polis = createPolis({ site: SITE, fetch: fakeFetch });
  assert.equal((await polis.getProfile()).author, 'Vincent');
  assert.deepEqual(await polis.getFollowing(), [{ url: 'https://bob.polis.pub' }]);
});

test('a webhook verifies only with its secret, its body and a fresh timestamp, and calls its hook', async () => {
  const body = JSON.stringify({ id: 'evt_1', event: 'post.published', site: SITE, object: { type: 'pub.polis.post', url: SITE + '/posts/x.html' }, at: '2026-12-01T00:00:00Z' });
  const now = Date.UTC(2026, 11, 1);
  const sig = await signWebhook('whsec_s', body, now);
  assert.equal(await verifyWebhook(body, sig, 'whsec_s', { now }), true);
  assert.equal(await verifyWebhook(body, sig, 'whsec_other', { now }), false);
  assert.equal(await verifyWebhook(body + ' ', sig, 'whsec_s', { now }), false);
  assert.equal(await verifyWebhook(body, sig, 'whsec_s', { now: now + 10 * 60 * 1000 }), false);
  assert.equal(await verifyWebhook(body, null, 'whsec_s', { now }), false);

  let got = null;
  const r = await handleWebhook({ rawBody: body, signature: sig, secret: 'whsec_s', now, hooks: { onPublish: (e) => { got = e; } } });
  assert.equal(r.status, 200);
  await r.run();
  assert.equal(got.id, 'evt_1');
  const seen = await handleWebhook({ rawBody: body, signature: sig, secret: 'whsec_s', now, hooks: { onPublish: () => assert.fail('a seen event ran again') }, seen: () => true });
  assert.equal(seen.run, undefined);
  assert.equal((await handleWebhook({ rawBody: body, signature: 'bad', secret: 'whsec_s', now, hooks: {} })).status, 401);
});

test('relMe links back to the site, by its origin', () => {
  assert.deepEqual(relMe('vdibart.polis.pub'), { rel: 'me', href: 'https://vdibart.polis.pub' });
  assert.deepEqual(relMe('https://vdibart.polis.pub/'), { rel: 'me', href: 'https://vdibart.polis.pub' });
});

test('the projection file names the sites as origins', () => {
  const f = JSON.parse(projectionFile('vdibart.polis.pub', 'https://bob.polis.pub/'));
  assert.deepEqual(f, { v: 'pub.polis.projection.v1', sources: ['https://vdibart.polis.pub', 'https://bob.polis.pub'] });
});

test('frontmatter keys match at column 0; a nested block is one level', () => {
  const { frontmatter, body } = parseFrontmatter('---\ntitle: "Hi: there"\nlicense:\n  signature: nested\nsignature: top\n---\nbody\n');
  assert.equal(frontmatter.title, 'Hi: there');
  assert.equal(frontmatter.license.signature, 'nested');
  assert.equal(frontmatter.signature, 'top');
  assert.equal(body, 'body\n');
});

test('the social core is the widget\'s own', () => {
  assert.equal(typeof social.publishComment, 'function');
  assert.equal(typeof social.connectURL, 'function');
});

test('a signature made by a polis site (the shared vector, from Go) verifies here', async () => {
  const { readFile } = await import('node:fs/promises');
  const v = JSON.parse(await readFile(new URL('./webhook-vector.json', import.meta.url), 'utf8'));
  assert.equal(await verifyWebhook(v.body, v.signature, v.secret, { now: v.now_ms }), true);
  assert.equal(await verifyWebhook(v.body, v.signature, v.secret + 'x', { now: v.now_ms }), false);
});

test('the projection file names a landing route for every site or for one', () => {
  const f = JSON.parse(projectionFile('vdibart.polis.pub', { site: 'https://bob.polis.pub', posts: '/bob/post' }, { posts: '/polis/post' }));
  assert.deepEqual(f, { v: 'pub.polis.projection.v1', posts: '/polis/post', sources: ['https://vdibart.polis.pub', { site: 'https://bob.polis.pub', posts: '/bob/post' }] });
  for (const bad of ['https://evil.example/x', '//evil.example', 'post', '/a?b']) {
    assert.throws(() => projectionFile('a.polis.pub', { posts: bad }), /landing route/);
  }
});

test('displayURL maps a post\'s source to the website\'s own address for it, and nothing else', () => {
  const polis = createPolis({ site: SITE, display: 'https://vdibart.com', fetch: fakeFetch });
  assert.equal(polis.displayURL(SITE + '/content/pub.polis.core/post/20260908/drop-2-chords.md'), 'https://vdibart.com/posts/20260908/drop-2-chords.html');
  const accented = 'https://vdibart.com/posts/20260908/café-notes.html';
  assert.equal(polis.displayURL(SITE + '/content/pub.polis.core/post/20260908/café-notes.md'), accented);
  assert.equal(polis.displayURL(SITE + '/content/pub.polis.core/post/20260908/caf%C3%A9-notes.md'), accented);
  assert.equal(polis.displayURL('https://bob.polis.pub/content/pub.polis.core/post/x.md'), null);
  assert.equal(polis.displayURL(SITE + '/content/pub.polis.core/comment/x.md'), null);
  const custom = createPolis({ site: SITE, display: 'https://vdibart.com', hooks: { resolveLink: (href) => 'https://vdibart.com/writing/' + href.split('/').pop().replace('.html', '') } });
  assert.equal(custom.displayURL(SITE + '/content/pub.polis.core/post/20260908/drop-2-chords.md'), 'https://vdibart.com/writing/drop-2-chords');
});

test('the content tree: every type, newest first, a walk that reads only what it loads', async () => {
  const comment = '---\ntitle: "Re: first"\ntype: comment\npublished: 2026-09-02T00:00:00Z\nin-reply-to:\n  url: https://bob.polis.pub/posts/20260901/x.md\n  root-post: https://bob.polis.pub/posts/20260901/x.md\n---\nAgreed.\n';
  const read = [];
  const f = async (u) => { read.push(u); return fakeFetch(u); };
  files[SITE + '/content/pub.polis.core/comment/20260902/c.md'] = comment;
  const polis = createPolis({ site: SITE, fetch: f });
  const tree = await polis.getIndex();
  assert.deepEqual(Object.keys(tree.byType).sort(), ['comment', 'post']);
  assert.equal(tree.comments[0].url, SITE + '/comments/20260902/c.html');
  read.length = 0;
  const seen = [];
  for await (const n of polis.walk({ types: ['comment'] })) {
    seen.push(n.type);
    const c = await n.load();
    assert.equal(c.inReplyTo, 'https://bob.polis.pub/posts/20260901/x.md');
    assert.equal(c.markdown.trim(), 'Agreed.');
  }
  assert.deepEqual(seen, ['comment']);
  assert.equal(read.filter((u) => u.endsWith('.md')).length, 1, 'only what was loaded is read');
});

test('a quoted index title loses its YAML quotes', async () => {
  const idx = SITE + '/content/pub.polis.core/index.jsonl';
  const saved = files[idx];
  files[idx] = JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/1/x.md', title: '"Notes: one"', published: 't' }) + '\n';
  try {
    assert.equal((await createPolis({ site: SITE, fetch: fakeFetch }).getPosts())[0].title, 'Notes: one');
  } finally { files[idx] = saved; }
});

test('at() reads another site with the same options', () => {
  const polis = createPolis({ site: SITE, display: 'https://vdibart.com', fetch: fakeFetch });
  assert.equal(polis.at('bob.polis.pub').site, 'https://bob.polis.pub');
});

// A post's address: its author's own path or its usual one, and a website's
// catch-all route that answers it with no redirect, follows a move in one hop,
// and maps to the website's own paths when asked to.
const MOVED_SITE = 'https://dana.polis.pub';
const movedFiles = {
  [MOVED_SITE + '/content/pub.polis.core/index.jsonl']:
    JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/music/boogie.md', title: 'Boogie', published: '2026-11-30T00:00:00Z',
      previous: ['content/pub.polis.core/post/writing/boogie-woogier.md', 'content/pub.polis.core/post/20261129/a-boogie-woogie-chorus.md'] }) + '\n' +
    JSON.stringify({ type: 'post', path: 'content/pub.polis.core/post/20261101/plain.md', title: 'Plain', published: '2026-11-01T00:00:00Z' }) + '\n',
  [MOVED_SITE + '/content/pub.polis.core/post/music/boogie.md']: '---\ntitle: Boogie\npath: /music/boogie\n---\nTwo.\n',
};
const movedFetch = async (u) => {
  const body = movedFiles[u];
  return { ok: body !== undefined, status: body !== undefined ? 200 : 404, text: async () => body ?? '' };
};

test('a post carries its address and its earlier paths', async () => {
  const polis = createPolis({ site: MOVED_SITE, fetch: movedFetch });
  const [boogie, plain] = await polis.getPosts();
  assert.equal(boogie.pagePath, '/music/boogie');
  assert.equal(boogie.url, MOVED_SITE + '/music/boogie');
  assert.deepEqual(boogie.previous, ['content/pub.polis.core/post/writing/boogie-woogier.md', 'content/pub.polis.core/post/20261129/a-boogie-woogie-chorus.md']);
  assert.equal(plain.pagePath, '/posts/20261101/plain.html');
  assert.deepEqual(plain.previous, []);
  // A post read by its address.
  const read = await polis.getPost('/music/boogie');
  assert.equal(read.path, 'content/pub.polis.core/post/music/boogie.md');
  assert.equal(read.pagePath, '/music/boogie');
});

test('route answers each post at its address, and a moved one\'s old addresses in one hop', async () => {
  const polis = createPolis({ site: MOVED_SITE, display: 'https://danawrites.com', fetch: movedFetch });
  const here = await polis.route('/music/boogie');
  assert.equal(here.status, 200);
  assert.equal(here.post.title, 'Boogie');
  assert.equal(here.canonical, 'https://danawrites.com/music/boogie');
  assert.equal((await polis.route('/music/boogie/')).status, 200);
  assert.equal((await polis.route('/posts/20261101/plain.html')).status, 200);
  assert.equal((await polis.route('/posts/20261101/plain')).status, 200);
  for (const old of ['/writing/boogie-woogier', '/posts/20261129/a-boogie-woogie-chorus.html']) {
    assert.deepEqual(await polis.route(old), { status: 308, location: 'https://danawrites.com/music/boogie' }, old);
  }
  assert.equal(await polis.route('/never-was/here'), null);
  assert.equal(polis.displayURL(MOVED_SITE + '/content/pub.polis.core/post/music/boogie.md'), 'https://danawrites.com/music/boogie');
});

test('resolvePath maps posts to the website\'s own paths; the post\'s address redirects there, or serves', async () => {
  const hooks = { resolvePath: (p) => (p.startsWith('/posts/') ? p.replace(/^\/posts\/\d{8}\//, '/notes/').replace(/\.html$/, '') : p) };
  const polis = createPolis({ site: MOVED_SITE, display: 'https://danawrites.com', fetch: movedFetch, hooks });
  assert.equal((await polis.route('/notes/plain')).status, 200);
  assert.deepEqual(await polis.route('/posts/20261101/plain.html'), { status: 308, location: 'https://danawrites.com/notes/plain' });
  assert.equal(polis.displayURL(MOVED_SITE + '/content/pub.polis.core/post/20261101/plain.md'), 'https://danawrites.com/notes/plain');
  // A moved post's old default address, mapped by the hook too, leads to the current one.
  assert.deepEqual(await polis.route('/notes/a-boogie-woogie-chorus'), { status: 308, location: 'https://danawrites.com/music/boogie' });

  const serving = createPolis({ site: MOVED_SITE, display: 'https://danawrites.com', fetch: movedFetch, hooks, fallback: 'serve' });
  const r = await serving.route('/posts/20261101/plain.html');
  assert.equal(r.status, 200);
  assert.equal(r.canonical, 'https://danawrites.com/notes/plain');

  // A hook can never send a reader off the website.
  const evil = createPolis({ site: MOVED_SITE, display: 'https://danawrites.com', fetch: movedFetch, hooks: { resolvePath: () => 'https://evil.example//x' } });
  const e = await evil.route('/music/boogie');
  assert.ok(!e || e.status !== 308 || e.location.startsWith('https://danawrites.com/'), JSON.stringify(e));
  assert.ok(evil.displayURL(MOVED_SITE + '/content/pub.polis.core/post/music/boogie.md').startsWith('https://danawrites.com/'));
});

test('getLatest asks the discovery service by default, and the one you name', async () => {
  const asked = [];
  const f = async (u) => { asked.push(String(u)); return new Response('{"items":[]}'); };
  await createPolis({ site: SITE, fetch: f }).getLatest();
  await createPolis({ site: SITE, fetch: f, discovery: 'https://ds.example/' }).getLatest({ sentence: 'all posts from all polis' });
  assert.deepEqual(asked, ['https://ds.polis.pub/pql/all+posts+from+all+polis', 'https://ds.example/pql/all+posts+from+all+polis']);
});

test('getComments asks by the post\'s signed source, which comments point at', async () => {
  const SOURCE = SITE + '/content/pub.polis.core/post/20260908/drop-2-chords.md';
  const PAGE = SITE + '/posts/20260908/drop-2-chords.html';
  const asked = [];
  const f = async (u) => {
    const sentence = decodeURIComponent(String(u).split('/pql/')[1] || '').replace(/\+/g, ' ');
    if (sentence) asked.push(sentence);
    const body = sentence === 'all comments on ' + SOURCE ? JSON.stringify({ items: [{ url: 'https://carlos.polis.pub/c.md' }] })
      : sentence ? JSON.stringify({ items: [] }) : files[u];
    return { ok: body !== undefined, status: body !== undefined ? 200 : 404, text: async () => body ?? '' };
  };
  const polis = createPolis({ site: SITE, fetch: f });
  const summary = (await polis.getPosts())[0];
  assert.equal((await polis.getComments(summary)).length, 1, 'a post from getPosts');
  assert.equal((await polis.getComments(await polis.getPost(summary))).length, 1, 'a post from getPost');
  assert.equal((await polis.getComments(SOURCE)).length, 1, 'its source, as a string');
  assert.ok(!asked.includes('all comments on ' + PAGE), 'never by the page address: ' + JSON.stringify(asked));
});
