// A site drawn for plain files has no server behind it: its controller asks
// its own site no query, on any page.
// Run with: node --test webapp/internal/webui/v5-shape-files.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const src = fs.readFileSync(path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/v5.js'), 'utf8');
const m = src.match(/async function ask[\s\S]*?\n {2}}\n/);
assert.ok(m, 'v5.js has ask');

const askOn = (files, sent) => new Function('files', 'location', 'fetch', m[0] + '; return ask;')(
  files, { origin: 'https://a.example' },
  async (u) => { sent.push(String(u)); return { ok: true, json: async () => ({ items: [] }) }; });

test('on plain files a query is refused before any request', async () => {
  const sent = [];
  await assert.rejects(askOn(true, sent)('/pql/all+posts+by+date', { limit: '1' }));
  assert.deepStrictEqual(sent, []);
});

test('on a server it is asked', async () => {
  const sent = [];
  await askOn(false, sent)('/pql/all+posts+by+date', { limit: '1' });
  assert.deepStrictEqual(sent, ['https://a.example/pql/all+posts+by+date?limit=1']);
});

test('ask is the only thing that fetches a query from the site itself', () => {
  const others = src.split('\n').filter((l) => /fetch\(/.test(l) && /\/pql\//.test(l) && !/fetch\('https:\/\/' \+ d/.test(l));
  assert.deepStrictEqual(others, []);
});
