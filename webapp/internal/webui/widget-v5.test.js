// The widget (polis.pub's widget.js) and nav (nav.js) on a v5 site. Run with:
//   node --test webapp/internal/webui/widget-v5.test.js
//
// Loads the real files with a stub page. The widget's v5 drawing is checked
// through its models (what each state says and does, spec 3.8); nav.js is
// run on a v5 page to check it draws a signed-in visitor's way home and nothing else.

'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const hosted = path.join(__dirname, '../hosted');
const noop = function () {};

function stubPage(extra) {
    globalThis.window = { location: { href: 'https://bob.polis.pub/posts/20260101/a.html', hash: '' }, addEventListener: noop };
    globalThis.localStorage = { getItem: () => null, setItem: noop, removeItem: noop };
    globalThis.sessionStorage = { getItem: () => null, setItem: noop, removeItem: noop };
    globalThis.document = Object.assign({
        readyState: 'loading', // startup waits for DOMContentLoaded, which never comes
        cookie: '',
        addEventListener: noop,
        getElementById: () => null,
        querySelectorAll: () => [],
        createElement: () => ({ style: {}, setAttribute: noop, appendChild: noop }),
    }, extra || {});
}

// A page the reply box is really drawn on: enough of an element to draw into,
// type in and press, with sessionStorage and localStorage that keep.
function drawnPage(href, stores) {
    const el = (tag) => ({
        tag, children: [], listeners: {}, attrs: {}, className: '', textContent: '', value: '', style: {}, dataset: {}, scrolled: 0,
        setAttribute(k, v) { this.attrs[k] = v; }, getAttribute(k) { return this.attrs[k] || null; },
        appendChild(c) { this.children.push(c); return c; }, insertBefore(c) { this.children.push(c); return c; },
        addEventListener(e, f) { this.listeners[e] = f; }, querySelector: () => el('a'), focus: noop,
        scrollIntoView() { this.scrolled++; }, attachShadow() { return (this.shadow = el('shadow')); },
        find(t) { for (const c of this.children) { const r = c.tag === t || c.className.split(' ').includes(t) ? c : c.find(t); if (r) return r; } return null; },
    });
    const store = (o) => ({ getItem: (k) => (k in o ? o[k] : null), setItem: (k, v) => { o[k] = String(v); }, removeItem: (k) => { delete o[k]; } });
    const url = new URL(href);
    stubPage({ createElement: el, dispatchEvent: noop });
    window.location = { href, hash: url.hash, pathname: url.pathname, search: url.search };
    globalThis.localStorage = store(stores.local);
    globalThis.sessionStorage = store(stores.session);
    globalThis.history = { replaceState: (a, b, to) => { stores.address = to; } };
    globalThis.CustomEvent = class {};
    evalWidget();
    const place = el('div');
    place.attrs = { 'data-author': config.author, 'data-post-url': config.postUrl };
    window.PolisWidget.mount(place);
    return { box: place.shadow.find('reply'), ta: place.shadow.find('textarea'), go: place.shadow.find('go'), msg: place.shadow.find('msg') };
}

function evalWidget() {
    (0, eval)(fs.readFileSync(path.join(hosted, 'widget/core.js'), 'utf8') + '\n' +
        fs.readFileSync(path.join(hosted, 'widget/widget.js'), 'utf8'));
}

function loadWidget() {
    stubPage();
    // What polis.pub serves: the headless core, then the drawing.
    evalWidget();
    return window.PolisWidget;
}

const config = { postUrl: 'https://bob.polis.pub/posts/20260101/a.html', author: 'bob.polis.pub' };

test('a stranger replies, or says they have a site (spec 3.8)', () => {
    const m = loadWidget().v5ReplyModel({ state: 'unknown' }, config);
    assert.strictEqual(m.label, 'Reply');
    assert.strictEqual(m.signIn, 'I have a site: sign in');
    assert.strictEqual(m.action, 'Publish');
});

test('a signed-in visitor replies as their own site, published there', () => {
    const w = loadWidget();
    for (const state of ['connected', 'known']) {
        const m = w.v5ReplyModel({ state, instanceUrl: 'https://maren.polis.pub', token: 't' }, config);
        assert.strictEqual(m.label, 'Reply as maren.polis.pub', state);
        assert.strictEqual(m.note, 'Published on your site, signed by you.', state);
        assert.strictEqual(m.action, 'Publish reply', state);
    }
    // Not yet connected on this site: publishing goes through the confirmed connect, and back here.
    const k = w.v5ReplyModel({ state: 'known', instanceUrl: 'https://maren.polis.pub' }, config);
    assert.ok(k.href.startsWith('https://maren.polis.pub/api/widget/connect?return='), k.href);
    const connect = new URL(k.href);
    assert.ok(connect.searchParams.get('return').endsWith('#comments'));
    assert.equal(connect.searchParams.get('author'), 'bob.polis.pub'); // so a display website can be checked;
});

test('the owner is sent to write, at this post', () => {
    const m = loadWidget().v5ReplyModel({ state: 'owner', instanceUrl: 'https://bob.polis.pub' }, config);
    assert.strictEqual(m.action, 'Open in write');
    assert.strictEqual(m.href, '/_/write#/posts/20260101/a.html');
});

test('the top right: Follow, Following (Unfollow on rollover), or Enhance your site', () => {
    const w = loadWidget();
    assert.strictEqual(w.v5FollowModel({ state: 'unknown' }, false).label, '+ Follow');
    assert.strictEqual(w.v5FollowModel({ state: 'connected' }, false).label, '+ Follow');
    const f = w.v5FollowModel({ state: 'connected' }, true);
    assert.strictEqual(f.label, '✓ Following');
    assert.strictEqual(f.hover, '− Unfollow');
    const o = w.v5FollowModel({ state: 'owner' }, false);
    assert.strictEqual(o.label, 'Enhance your site');
    assert.strictEqual(o.href, '/_/enhance');
});

test('a typed site becomes its address, and nothing else does', () => {
    const n = loadWidget().normaliseSite;
    assert.strictEqual(n('maren'), 'https://maren.polis.pub');
    assert.strictEqual(n(' https://Maren.polis.pub/posts/x '), 'https://maren.polis.pub');
    assert.strictEqual(n('example.org'), 'https://example.org');
    assert.strictEqual(n('javascript:alert(1)'), '');
    assert.strictEqual(n('a b'), '');
    assert.strictEqual(n(''), '');
});

// runNavV5 runs nav.js on a v5 page of bob.polis.pub with the given identity
// block (null: a stranger) and returns what it drew.
function runNavV5(identityBlock) {
    const added = [];
    const rootClasses = new Set();
    let shadowMode = null;
    const shadowChildren = [];
    const bodyChildren = [];
    const el = (tag) => ({
        tag, style: {}, attrs: {}, children: [], className: '', textContent: '', innerHTML: '',
        setAttribute(k, v) { this.attrs[k] = v; },
        appendChild(c) { this.children.push(c); return c; },
    });
    const bodyClasses = new Set();
    const dispatched = [];
    const body = { classList: { contains: (c) => c === 'v5', add: (c) => bodyClasses.add(c) }, appendChild: (c) => { bodyChildren.push(c); c.parentNode = body; return c; } };
    const header = {};
    const root = {
        parentNode: header,
        style: {},
        getAttribute: (k) => (k === 'data-host' ? 'bob.polis.pub' : ''),
        classList: { add: (c) => rootClasses.add(c) },
        attachShadow: (o) => { shadowMode = o.mode; return { appendChild: (c) => shadowChildren.push(c) }; },
    };
    const identity = identityBlock && { textContent: JSON.stringify(identityBlock), remove: noop };
    stubPage({
        body,
        head: { appendChild: (c) => added.push(c) },
        getElementById: (id) => (id === 'polis-nav-root' ? root : id === 'polis-nav-identity' ? identity : null),
        querySelector: () => null,
        createElement: el,
        createTextNode: (t) => ({ text: t }),
    });
    window.dispatchEvent = (e) => dispatched.push(e.type);
    (0, eval)(fs.readFileSync(path.join(hosted, 'nav/nav.js'), 'utf8'));
    return { added, rootClasses, shadowMode, shadowChildren, bodyChildren, root, body, bodyClasses, dispatched };
}

test('on a v5 page, a signed-in visitor\'s way home floats at the lower left, in a closed shadow root', () => {
    const r = runNavV5({ home: 'https://maren.polis.pub', handle: 'maren', state: { home_url: 'https://maren.polis.pub', avatar: { bg: '#8a5a28', fg: '#fff' } } });
    assert.strictEqual(r.shadowMode, 'closed');
    const links = r.shadowChildren.filter((c) => c.tag === 'a');
    assert.strictEqual(links.length, 1, 'one control, nothing else');
    const a = links[0];
    assert.strictEqual(a.href, 'https://maren.polis.pub/_/', 'it leads to their home');
    assert.strictEqual(a.attrs['aria-label'], 'Back to your polis, maren.polis.pub');
    const [mark, words] = a.children;
    assert.strictEqual(mark.className, 'av');
    assert.strictEqual(mark.children[0].text, 'M', 'their mark, by its initial');
    assert.strictEqual(mark.children[1].className, 'hs', 'with the house on it');
    assert.ok(!/maren/.test(mark.children[1].innerHTML), 'the house is a constant');
    assert.strictEqual(words.textContent, 'back to maren.polis.pub', 'rollover and focus reveal where it goes');
    const css = r.shadowChildren.find((c) => c.tag === 'style').textContent;
    assert.ok(/position:fixed;left:20px;bottom:calc\(var\(--foot,52px\) \+ 16px\)/.test(css), 'lower left, above the footer');
    assert.ok(/a:hover \.gl,a:focus-visible \.gl\{max-width:220px;\}/.test(css), 'rollover and keyboard focus widen it');
    assert.strictEqual(r.root.parentNode, r.body, 'out of the top bar, to the end of the page');
    assert.strictEqual(r.root.style.display, 'block', 'shown, though a host with only a shadow root matches :empty');
    assert.ok(r.rootClasses.has('pn-v5'), 'the page learns only the class');
    assert.strictEqual(r.added.length, 0, 'nothing added to the page itself');
});

test('on a v5 page, a stranger and the owner at home see no way home', () => {
    const stranger = runNavV5(null);
    assert.strictEqual(stranger.shadowMode, null);
    const owner = runNavV5({ home: 'https://bob.polis.pub', handle: 'bob', state: { home_url: 'https://bob.polis.pub' } });
    assert.strictEqual(owner.shadowMode, null, 'the owner\'s menu has its own home');
    assert.strictEqual(owner.bodyChildren.length, 0);
});

test('on a v5 page, only the site\'s own author gets pn-owner, so the page shows home and edit (spec 3.8)', () => {
    const owner = runNavV5({ home: 'https://bob.polis.pub', handle: 'bob', state: { home_url: 'https://bob.polis.pub' } });
    assert.ok(owner.bodyClasses.has('pn-owner'), 'the owner, at home, is marked');
    assert.ok(owner.dispatched.includes('resize'), 'the menu is asked to refit around home');
    const visitor = runNavV5({ home: 'https://maren.polis.pub', handle: 'maren', state: { home_url: 'https://maren.polis.pub' } });
    assert.ok(!visitor.bodyClasses.has('pn-owner'), '⛔ a visitor is never marked');
    const stranger = runNavV5(null);
    assert.ok(!stranger.bodyClasses.has('pn-owner'), '⛔ a stranger is never marked');
});

// The server's half is TestEveryReturnTheWidgetBuildsConnects, over the same list.
test('the widget builds the return addresses the reader\'s site accepts, and takes the token back out', () => {
    const { returns } = JSON.parse(fs.readFileSync(path.join(hosted, 'testdata/widget_connect_returns.json'), 'utf8'));
    for (const c of returns) {
        const w = loadWidget();
        window.location.href = c.page;
        const href = c.from === 'reply'
            ? w.v5ReplyModel({ state: 'known', instanceUrl: 'https://maren.polis.pub' }, config).href
            : window.PolisSocialCore.connectURL('https://maren.polis.pub', window.location.href, 'bob.polis.pub');
        assert.equal(new URL(href).searchParams.get('return'), c.return, c.page);
        const back = new URL(c.back);
        let left = null;
        Object.assign(window.location, { hash: back.hash, pathname: back.pathname, search: back.search });
        globalThis.history = { replaceState: (a, b, to) => { left = to; } };
        assert.equal(window.PolisSocialCore.checkForTokenInFragment(), 'TOKEN', c.back);
        assert.equal(back.origin + left, c.return);
    }
});

test('a reply in progress is kept until it is published', async () => {
    const page = 'https://vdibart.com/posts/a';
    const stores = { session: {}, local: { polis_widget: JSON.stringify({ instance_url: 'https://maren.polis.pub' }) } };
    let p = drawnPage(page, stores);
    p.ta.value = 'Well said.';
    p.ta.listeners.input();
    for (let i = 0; i < 2; i++) assert.equal(drawnPage(page, stores).ta.value, 'Well said.', 'reload ' + (i + 1));
    // To the reader's site, and back connected.
    p = drawnPage(page, stores);
    p.go.listeners.click();
    assert.ok(window.location.href.startsWith('https://maren.polis.pub/api/widget/connect?'), window.location.href);
    p = drawnPage(page + '#comments&polis_widget_token=tok', stores);
    assert.equal(p.ta.value, 'Well said.');
    assert.match(p.msg.textContent, /not published yet/);
    await new Promise((r) => setTimeout(r, 5));
    assert.equal(p.box.scrolled, 1);
    // A failure keeps it; publishing lets it go.
    globalThis.fetch = async () => ({ ok: false, status: 500, json: async () => ({ error: { message: 'down' } }) });
    p.go.listeners.click();
    await new Promise((r) => setTimeout(r, 5));
    assert.equal(drawnPage(page, stores).ta.value, 'Well said.');
    p = drawnPage(page, stores);
    globalThis.fetch = async () => ({ ok: true, status: 200, json: async () => ({}) });
    p.go.listeners.click();
    await new Promise((r) => setTimeout(r, 5));
    assert.equal(drawnPage(page, stores).ta.value, '');
});

test('a reader whose stored site is wrong names another from the reply box, the words kept', () => {
    const page = 'https://bob.polis.pub/posts/20260101/a.html';
    for (const token of ['', 'marens-token']) {
        const stores = { local: { polis_widget: JSON.stringify({ instance_url: 'https://maren.polis.pub', widget_token: token }) }, session: {} };
        let p = drawnPage(page, stores);
        const field = () => p.box.find('field');
        assert.ok(field().className.includes('hide'), 'quiet until asked for');
        p.ta.value = 'Well said.';
        p.ta.listeners.input();
        p.box.find('link').listeners.click();
        assert.equal(field().className, 'field');

        const site = field().find('input'), go = field().find('go');
        site.value = 'not a site';
        go.listeners.click();
        assert.match(p.msg.textContent, /site address/);
        assert.match(stores.local.polis_widget, /maren/, 'a typing slip changes nothing');

        site.value = 'nils.polis.pub';
        go.listeners.click();
        assert.ok(window.location.href.startsWith('https://nils.polis.pub/api/widget/connect?'), window.location.href);
        assert.deepEqual(JSON.parse(stores.local.polis_widget), { instance_url: 'https://nils.polis.pub', widget_token: '' });
        p = drawnPage(page, stores);
        assert.equal(p.ta.value, 'Well said.');
        assert.equal(p.box.find('lbl').textContent, 'Reply as nils.polis.pub');
    }
});

test('the v5 drawing has no fixed colour, and the SDK\'s docs list every token it reads', () => {
    const src = fs.readFileSync(path.join(hosted, 'widget/widget.js'), 'utf8');
    const css = src.slice(src.indexOf('function renderV5Styles()'), src.indexOf('// Exposed for the v5 shape'));
    // A fixed fallback beside a token the page did set is how light text met a light box.
    assert.deepEqual(css.match(/#[0-9a-f]{3,8}\b|rgba?\(/gi), null);
    const docs = path.join(__dirname, '../../../sdk/packages/sdk/AGENTS.md');
    if (!fs.existsSync(docs)) return;
    const listed = fs.readFileSync(docs, 'utf8');
    // --ink is read only on polis's own pages (.own); --motion is the shape's.
    const read = [...new Set(css.match(/--[a-z0-9-]+/g))].filter((t) => t !== '--ink' && t !== '--motion');
    for (const t of read) assert.ok(listed.includes('`' + t + '`'), t + ' is not in the SDK\'s AGENTS.md');
});
