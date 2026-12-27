// SPDX-License-Identifier: Apache-2.0
// @polis-pub/sdk — build a website on a polis site.
//
// A polis site publishes everything a website needs as plain files: its posts
// (signed markdown), an index of them, its follow list, its profile. This
// package reads those files and hands them to you in your own terms, so you
// render them however you like, on any host. It works against any polis site
// (polis.pub's or self-hosted) and keeps working if the site moves.
//
// Start with createPolis({ site }). Read AGENTS.md for how polis works.

import { parse } from './frontmatter.js';
import { verifyWebhook, signWebhook, handleWebhook, EVENT_HOOKS } from './webhook.js';
import './social-core.js';
import { WIDGET_VERSION, WIDGET_INTEGRITY, WIDGET_ORIGIN } from './widget.js';

export { parse as parseFrontmatter, verifyWebhook, signWebhook, handleWebhook, EVENT_HOOKS };
export { WIDGET_VERSION, WIDGET_INTEGRITY, WIDGET_ORIGIN };

/**
 * The reader's side of polis, headless: who the reader is on this page (their
 * own polis site and token), and what they may do from it: comment, follow,
 * unfollow, connect, join. The same code polis's comment widget runs, so the
 * two never disagree. Browser only.
 * @type {any}
 * @example
 * const me = social.detectState('vdibart.polis.pub');           // { state: 'connected', instanceUrl, token } …
 * if (me.state === 'connected') await social.publishComment(me.instanceUrl, me.token, post.url, 'Lovely voicings.');
 * else location.href = social.connectURL(mySite, location.href, 'vdibart.polis.pub');
 */
export const social = globalThis.PolisSocialCore;

/** Where the confirmation file lives on your website. */
export const PROJECTION_PATH = '/.well-known/polis-projection';

/**
 * The file your website serves at PROJECTION_PATH to confirm it displays these
 * polis sites. With it, and the site's own authorisation, your website is
 * provably the site's authorised display.
 *
 * `posts` is your LANDING ROUTE: while a site is projected, polis.pub serves
 * none of its post pages and redirects a request for one to
 * `<your website><posts>?source=<the post's signed source URL>`
 * (serve it with @polis-pub/next's polisPostRedirect). Give it for every site
 * (an options object last), or for one site ({ site, posts }); the more
 * specific wins. With none, polis.pub sends such requests to your home page.
 * @param {...(string | { site: string, posts?: string } | { posts: string })} entries
 * @returns {string} JSON
 * @example
 * // app/.well-known/polis-projection/route.js (Next.js)
 * export const GET = () => new Response(projectionFile('https://vdibart.polis.pub', { posts: '/polis/post' }),
 *   { headers: { 'content-type': 'application/json' } });
 */
export function projectionFile(...entries) {
  const file = { v: 'pub.polis.projection.v1' };
  const last = entries[entries.length - 1];
  if (last && typeof last === 'object' && !last.site) {
    if (last.posts) file.posts = route(last.posts);
    entries = entries.slice(0, -1);
  }
  file.sources = entries.map((e) => (typeof e === 'string' || !e.posts ? origin(typeof e === 'string' ? e : e.site) : { site: origin(e.site), posts: route(e.posts) }));
  return JSON.stringify(file, null, 2) + '\n';
}

/**
 * The rel="me" link your website's pages carry to the polis site they display:
 * the other half of the link the site's own pages make to your website, so an
 * IndieWeb reader (and anyone checking) sees the two are one person's. Spread
 * it into a <link> in your pages' head.
 * @param {string} site the polis site's address, e.g. 'vdibart.polis.pub'
 * @returns {{ rel: 'me', href: string }}
 * @example
 * // app/layout.js (Next.js)
 * <head><link {...relMe('https://vdibart.polis.pub')} /></head>
 */
export function relMe(site) {
  return { rel: 'me', href: origin(site) };
}

function route(r) {
  const s = String(r);
  if (!s.startsWith('/') || s.startsWith('//') || /[?#\\]/.test(s)) throw new Error('a landing route is a path on your website, like /polis/post');
  return s;
}

function origin(u) {
  const s = String(u).includes('://') ? String(u) : 'https://' + u;
  const p = new URL(s);
  return p.protocol + '//' + p.host;
}

const CORE = 'content/pub.polis.core/';

/** A post's or comment's page address from its source path (the core layout is fixed). */
function pagePath(sourcePath) {
  const p = sourcePath.replace(/^\/+/, '');
  if (p.startsWith(CORE + 'post/')) {
    const rest = p.slice((CORE + 'post/').length).replace(/\.md$/, '');
    const own = ownPath(rest);
    return own ? own.slice(1) : 'posts/' + rest + '.html';
  }
  if (p.startsWith(CORE + 'comment/')) return 'comments/' + p.slice((CORE + 'comment/').length).replace(/\.md$/, '.html');
  return p.replace(/\.md$/, '.html');
}

/**
 * A post's own address, chosen by its author, from its source path under
 * post/ (without .md): "/writing/my-post" for writing/my-post, "" for a post
 * in a date folder (its usual address, /posts/<date>/<slug>.html) or a legacy
 * undated one. The same rule as polis's own: two parts or more, and a first
 * part that is not 8 digits.
 * @param {string} rest
 */
function ownPath(rest) {
  const parts = rest.split('/');
  return parts.length >= 2 && !/^[0-9]{8}$/.test(parts[0]) ? '/' + rest : '';
}

/** A path as a website route compares it: no trailing slash or .html, lowercase. */
function routeKey(p) {
  let s = String(p || '').split(/[?#]/)[0];
  try { s = decodeURI(s); } catch { /* as given */ }
  s = '/' + s.replace(/^\/+/, '').replace(/\/+$/, '').replace(/\.html$/, '');
  return s.toLowerCase();
}

/**
 * A title as the index states it. Older sites copied a quoted frontmatter
 * title into the index with its YAML quotes; a reader takes them off.
 */
function indexTitle(t) {
  const s = String(t || '');
  if (s.length >= 2 && ((s[0] === '"' && s.endsWith('"')) || (s[0] === "'" && s.endsWith("'")))) {
    try { return s[0] === '"' ? JSON.parse(s) : s.slice(1, -1); } catch { return s.slice(1, -1); }
  }
  return s;
}

/**
 * The discovery service a reader asks when you name none. It is cli-go's
 * discovery.DefaultURL; a Go test holds the two equal.
 */
const DEFAULT_DISCOVERY = 'https://ds.polis.pub';

/** Marks the options of a reader made by at(): another site than the one displayed. */
const OTHER = Symbol('polis: another site');

const newestFirst = (a, b) => (a.published < b.published ? 1 : a.published > b.published ? -1 : 0);

/** A web address, or '' for anything else: it is about to be a link. */
const webURL = (u) => (/^https?:\/\//i.test(u || '') ? u : '');

/**
 * A licence's terms as sentences a person can read: the words polis's own
 * pages use (test/terms-vector.json holds every case, written from polis).
 * It says only what the licence states. Allowing search allows the models a
 * search engine runs on, so a "no" to training names that exception.
 * @param {Record<string, string>} l
 */
function termsSummary(l) {
  const train = l['train-ai'], search = l.search, input = l['ai-input'];
  const said = [];
  if (train === 'n' && search === 'y') said.push('No AI training on this work, except the models a search engine needs to index it and link readers back');
  else if (train === 'n') said.push('No AI training on this work');
  else if (train === 'y') said.push('AI training on this work is permitted');
  else if (search === 'y') said.push('Search engines may index this work and link readers back');
  if (search === 'n') said.push('Search indexing is not permitted');
  if (input === 'n') said.push('Nobody may summarise it into an answer that replaces the visit');
  else if (input === 'y') said.push('Summarising it into an answer is permitted');
  if (l.attribution === 'required') said.push('Credit is required wherever it is used');
  return said.length ? said.join('. ') + '.' : '';
}

/**
 * Connect to a polis site.
 * @param {{
 *   site: string,
 *   display?: string,
 *   fetch?: typeof fetch,
 *   discovery?: string,
 *   hooks?: {
 *     transformPost?: (post: Post) => Post | Promise<Post>,
 *     resolveImage?: (src: string, post: Post) => string,
 *     resolveLink?: (href: string, post: Post) => string,
 *     resolvePath?: (pagePath: string, post: PostSummary) => string,
 *   },
 *   fallback?: 'redirect' | 'serve',
 * }} options
 *   site: the polis site, e.g. "https://vdibart.polis.pub".
 *   display: your website's origin, e.g. "https://vdibart.com" (used by the default resolveLink).
 *   discovery: the discovery service for network reads (default: polis's own, ds.polis.pub).
 *   hooks.resolvePath: your website's own path for a post, from its address (post.pagePath: its author's
 *     path, e.g. /writing/my-post, or /posts/<date>/<slug>.html). Default: the same path. polis.pub links
 *     to a post's address on your website, so when you map it elsewhere, route() answers that address.
 *   fallback: what route() does for a request at a post's address when resolvePath maps it elsewhere:
 *     'redirect' (the default: one permanent redirect to your path) or 'serve' (serve the post there too,
 *     with your path as its canonical address).
 * @example
 * const polis = createPolis({ site: 'https://vdibart.polis.pub', display: 'https://vdibart.com' });
 * const posts = await polis.getPosts();
 * const post = await polis.getPost(posts[0]);
 */
export function createPolis(options) {
  const site = origin(options.site);
  const display = options.display ? origin(options.display) : '';
  const f = options.fetch || globalThis.fetch.bind(globalThis);
  const discovery = (options.discovery || DEFAULT_DISCOVERY).replace(/\/+$/, '');
  const hooks = options.hooks || {};
  const fallback = options.fallback === 'serve' ? 'serve' : 'redirect';
  /** @type {Map<string, (post: Post) => any>} */
  const renderers = new Map();

  // A read that your site's webhook never announces a change to says so to the
  // fetch, as init.polis.other, so a caching fetch lets it expire: anything but
  // the site your website displays (a site reached with at(), or the discovery
  // service), and, on that site, what isn't a post (`unannounced`: its comments,
  // its follow list, its profile). The platform's fetch ignores the member.
  async function text(u, accept, unannounced) {
    const other = Boolean(unannounced) || Boolean(options[OTHER]) || !u.startsWith(site + '/');
    /** @type {any} */
    const init = { ...(accept ? { headers: { accept } } : {}), ...(other ? { polis: { other: true } } : {}) };
    const r = await f(u, accept || other ? init : undefined);
    if (!r.ok) throw new Error(u + ' answered ' + r.status);
    return r.text();
  }
  async function json(u, unannounced) { return JSON.parse(await text(u, 'application/json', unannounced)); }

  /** Make a site-relative image absolute on the source site (the default). */
  const defaultImage = (src) => (src.startsWith('/') ? site + src : src);
  /**
   * The default resolveLink: a link to one of the site's posts goes to the same path on your website; every
   * other link to the site (its feed, its terms, its app, a comment) stays on the site, where those live.
   * Without a display website, a site-relative link is made absolute on the site.
   */
  const defaultLink = (href, post, posts) => {
    const path = href.startsWith(site + '/') ? href.slice(site.length) : href.startsWith('/') && !href.startsWith('//') ? href : null;
    if (path === null) return href;
    if (display && isPostAddress(path, posts)) return display + path;
    return site + path;
  };

  /** Whether a site path is one of its posts' addresses: /posts/… .html, or a post's own path in the index. */
  function isPostAddress(path, posts) {
    const bare = path.split(/[?#]/)[0];
    if (/^\/posts\/.+\.html$/.test(bare)) return true;
    return Boolean(posts && posts.has(routeKey(bare)));
  }

  /** A path that could be a post's own address (two parts or more, not under posts/), so worth the index. */
  function mightBeOwnPath(path) {
    const k = routeKey(path.split(/[?#]/)[0]).slice(1);
    return !k.startsWith('posts/') && ownPath(k.split('/').filter(Boolean).join('/')) !== '';
  }

  /**
   * The addresses of the site's posts with their own path, read from its index only when a link in the
   * markdown might be one; null when no link needs it or the index can't be read (the link stays on the site).
   */
  async function ownPostAddresses(markdown) {
    if (!display || hooks.resolveLink) return null;
    let needed = false;
    for (const m of markdown.matchAll(/(?:^|[^!])\[[^\]]*\]\(([^)\s]+)/g)) {
      const href = m[1];
      const path = href.startsWith(site + '/') ? href.slice(site.length) : href.startsWith('/') ? href : null;
      if (path !== null && mightBeOwnPath(path)) { needed = true; break; }
    }
    if (!needed) return null;
    try {
      const out = new Set();
      for (const e of await readIndex()) if (e.type === 'post' && e.pagePath) out.add(routeKey(e.pagePath));
      return out;
    } catch { return null; }
  }

  /** One index line as an Entry, or null for a line that is not one. */
  function entry(e) {
    if (!e || typeof e.type !== 'string' || !e.path) return null;
    const path = String(e.path).replace(/^\/+/, '');
    const hasPage = e.type === 'post' || e.type === 'comment';
    /** @type {Entry} */
    const out = {
      type: e.type, title: indexTitle(e.title), published: e.published || '', path,
      source: site + '/' + path, url: hasPage ? site + '/' + pagePath(path) : '',
      version: e.current_version || '', license: e.license || null,
    };
    if (e.type === 'post') {
      out.pagePath = '/' + pagePath(path);
      out.previous = Array.isArray(e.previous) ? e.previous.map((x) => String(x).replace(/^\/+/, '')) : [];
    }
    if (e.in_reply_to && e.in_reply_to.url) out.inReplyTo = String(e.in_reply_to.url);
    return out;
  }

  /** Every entry of the site's index, newest first. */
  async function readIndex() {
    const out = [];
    for (const l of (await text(site + '/' + CORE + 'index.jsonl')).split('\n')) {
      if (!l.trim()) continue;
      let e; try { e = JSON.parse(l); } catch { continue; }
      const x = entry(e);
      if (x) out.push(x);
    }
    return out.sort(newestFirst);
  }

  async function rewrite(markdown, post) {
    const img = hooks.resolveImage || defaultImage;
    const posts = await ownPostAddresses(markdown);
    const link = hooks.resolveLink || ((href, p) => defaultLink(href, p, posts));
    return markdown
      .replace(/(!\[[^\]]*\]\()([^)\s]+)/g, (_, pre, src) => pre + img(src, post))
      .replace(/(^|[^!])(\[[^\]]*\]\()([^)\s]+)/g, (_, b, pre, href) => b + pre + link(href, post));
  }

  /** @param {any} post */
  function websitePath(post) {
    const address = post.pagePath || '/' + pagePath(post.path);
    if (!hooks.resolvePath) return address;
    const p = String(hooks.resolvePath(address, post) || address);
    // Only ever a path on your website.
    return '/' + p.replace(/^[a-z]+:\/\/[^/]+/i, '').replace(/^\/+/, '');
  }

  const api = {
    site,

    /**
     * The site's posts, newest first, from its published index.
     * @returns {Promise<PostSummary[]>}
     * @example const latest = (await polis.getPosts()).slice(0, 10);
     */
    async getPosts() {
      return (await readIndex()).filter((e) => e.type === 'post').map(({ type, inReplyTo, ...p }) => p);
    },

    /**
     * THE CONTENT TREE: everything the site publishes, from its index, newest
     * first and grouped by type. `posts` and `comments` (the site's own
     * comments on others' posts, each with `inReplyTo`), `tags`, and
     * `attestations` (signed statements: same-as, projections, grants…). A
     * type this version does not know is in `all` and `byType`, never dropped.
     * @returns {Promise<ContentTree>}
     * @example
     * const tree = await polis.getIndex();
     * tree.byType.post.length; tree.comments[0].inReplyTo;
     */
    async getIndex() {
      const all = await readIndex();
      /** @type {Record<string, Entry[]>} */
      const byType = {};
      for (const e of all) (byType[e.type] ||= []).push(e);
      return {
        site, all, byType,
        posts: byType.post || [], comments: byType.comment || [],
        tags: byType.tag || [], attestations: byType.attestation || [],
      };
    },

    /**
     * Walk the content tree, newest first: each entry with a load() that
     * reads its full content (a post or comment parsed, a tag or attestation
     * as JSON). Stop whenever you like; nothing is read until you load it.
     * @param {{ types?: string[] }} [opts] e.g. { types: ['post', 'comment'] }
     * @returns {AsyncGenerator<Entry & { load(): Promise<any> }>}
     * @example
     * for await (const node of polis.walk({ types: ['post'] })) {
     *   const post = await node.load();
     *   if (post.frontmatter.series === 'drop-2') shelf.push(post);
     * }
     */
    async *walk(opts = {}) {
      const want = opts.types ? new Set(opts.types) : null;
      for (const e of await readIndex()) {
        if (want && !want.has(e.type)) continue;
        yield { ...e, load: () => api.load(e) };
      }
    },

    /**
     * Read one entry's full content: getPost for a post, getComment for a
     * comment, the parsed JSON for anything else.
     * @param {Entry} e
     */
    async load(e) {
      if (e.type === 'post') return api.getPost(e);
      if (e.type === 'comment') return api.getComment(e);
      return json(e.source);
    },

    /**
     * One of the site's own comments (on someone else's post, usually), read
     * from its signed source: frontmatter, markdown, and what it replies to.
     * @param {Entry | string} ref an entry from the index, or its source path or address
     * @returns {Promise<Post & { inReplyTo: string, rootPost: string }>}
     */
    async getComment(ref) {
      let path = typeof ref === 'string' ? ref : ref.path;
      if (path.startsWith(site)) path = path.slice(site.length);
      path = path.replace(/^\/+/, '');
      if (path.startsWith('comments/')) path = CORE + 'comment/' + path.slice('comments/'.length).replace(/\.html$/, '.md');
      const raw = await text(site + '/' + path);
      const { frontmatter, body } = parse(raw);
      const irt = typeof frontmatter['in-reply-to'] === 'object' ? frontmatter['in-reply-to'] : {};
      const c = {
        type: 'pub.polis.comment', title: String(frontmatter.title || ''), published: String(frontmatter.published || ''),
        path, source: site + '/' + path, url: site + '/' + pagePath(path),
        version: String(frontmatter['current-version'] || ''), license: null,
        frontmatter, markdown: '', raw,
        inReplyTo: String(irt.url || ''), rootPost: String(irt['root-post'] || irt.url || ''),
      };
      c.markdown = await rewrite(body, /** @type {any} */ (c));
      return c;
    },

    /**
     * The site's tags: each a name and the addresses it was put on.
     * @returns {Promise<{ tag: string, targets: { uri: string, added: string }[] }[]>}
     */
    async getTags() {
      const out = [];
      for (const e of (await readIndex()).filter((x) => x.type === 'tag')) {
        try { const t = await json(e.source); out.push({ tag: String(t.tag || e.title), targets: t.targets || [] }); } catch { /* unreadable: skipped */ }
      }
      return out;
    },

    /**
     * The same reader on ANOTHER polis site (the content trees, plural): the
     * sites this one follows, say. Your hooks and fetch come along. No webhook
     * tells your website when ANOTHER site publishes, so a cached page shows
     * its posts as they were up to an hour ago with @polis-pub/next's
     * polisFetch (createPolisFetch({ others }) changes that); with a cache of
     * your own, see init.polis.other.
     * @param {string} otherSite
     * @example
     * for (const f of await polis.getFollowing()) (await polis.at(f.url).getPosts()).slice(0, 3);
     */
    at(otherSite) {
      const displayed = options[OTHER] || site;
      return createPolis({ ...options, site: otherSite, [OTHER]: origin(otherSite) === displayed ? undefined : displayed });
    },

    /**
     * One post: its frontmatter and markdown, images and links resolved, read
     * from the signed source. Pass a summary from getPosts, or an address
     * (the source .md, its page, or its path).
     * @param {PostSummary | string} ref
     * @returns {Promise<Post>}
     */
    async getPost(ref) {
      let path = typeof ref === 'string' ? ref : ref.path;
      if (path.startsWith(site)) path = path.slice(site.length);
      path = path.replace(/^\/+/, '');
      if (path.startsWith('posts/')) path = CORE + 'post/' + path.slice('posts/'.length).replace(/\.html$/, '.md');
      else if (!path.startsWith('content/') && ownPath(path.replace(/\.(html|md)$/, ''))) path = CORE + 'post/' + path.replace(/\.(html|md)$/, '') + '.md';
      const raw = await text(site + '/' + path);
      const { frontmatter, body } = parse(raw);
      /** @type {Post} */
      let post = {
        type: 'pub.polis.post', title: String(frontmatter.title || ''), published: String(frontmatter.published || ''),
        path, source: site + '/' + path, url: site + '/' + pagePath(path),
        version: String(frontmatter['current-version'] || ''),
        license: typeof frontmatter.license === 'object' ? frontmatter.license : null,
        pagePath: '/' + pagePath(path), previous: [],
        frontmatter, markdown: '', raw,
      };
      post.markdown = await rewrite(body, post);
      if (hooks.transformPost) post = await hooks.transformPost(post);
      return post;
    },

    /**
     * The comments on a post, every one (polis's rule: only the post's own
     * author sees unblessed comments hidden). Each is a comment's summary as
     * the site's query answers it. Other people write these, so no webhook of
     * the site announces them: with polisFetch the list may be an hour old.
     * A comment points at a post's signed source, so a post is asked for by its
     * source; a string is asked for as given (give the source).
     * @param {PostSummary | Post | string} post
     * @returns {Promise<any[]>}
     */
    async getComments(post) {
      const url = typeof post === 'string' ? post : post.source;
      const data = await json(site + '/pql/' + encodeURIComponent('all comments on ' + url).replace(/%20/g, '+'), true);
      return data.items || data.results || [];
    },

    /** The site's profile (its .well-known/polis): name, title, key, avatar… */
    async getProfile() { return json(site + '/.well-known/polis', true); },

    /** Who the site follows (its signed follow list). @returns {Promise<{url: string}[]>} */
    async getFollowing() {
      const data = await json(site + '/' + CORE + 'follow/following.json', true);
      return data.following || [];
    },

    /**
     * The latest across polis, from the discovery service (a PQL sentence).
     * @param {{ sentence?: string }} [opts] default "all posts from all polis"
     */
    async getLatest(opts = {}) {
      const s = opts.sentence || 'all posts from all polis';
      return json(discovery + '/pql/' + s.trim().split(/\s+/).join('+'));
    },

    /**
     * The post's own terms, in plain words, with the parts a page needs to link
     * the full ones. Null when the post carries no licence.
     * @param {Post} post
     * @returns {{ summary: string, url: string, profile: string } | null}
     */
    licenseTerms(post) {
      const l = post.license;
      if (!l) return null;
      return { summary: termsSummary(l), url: webURL(l.terms), profile: l.profile || '' };
    },

    /**
     * The licence notice a page showing this post should carry, as one line of
     * plain text. To link the full terms, use licenseTerms.
     * @param {Post} post
     * @returns {string}
     */
    licenseNotice(post) {
      const t = api.licenseTerms(post);
      if (!t) return '';
      return [t.summary, t.url && 'Full terms: ' + t.url].filter(Boolean).join(' ');
    },

    /**
     * Register your renderer for a content type, and render with it. A post of
     * a type with no renderer gives undefined: show its preview instead.
     * @param {string} type e.g. "pub.polis.post"
     * @param {(post: Post) => any} fn
     */
    renderType(type, fn) { renderers.set(type, fn); },
    /** @param {Post} post */
    render(post) { const fn = renderers.get(post.type); return fn ? fn(post) : undefined; },

    /**
     * The confirmation file for this site (serve it at PROJECTION_PATH).
     * @param {{ posts?: string }} [opts] your landing route for redirected post pages
     */
    projectionFile(opts) { return opts && opts.posts ? projectionFile({ site, posts: opts.posts }) : projectionFile(site); },

    /**
     * Your website's address for one of this site's posts, from its signed
     * source URL (what polis.pub's redirect carries): by default the same path
     * on your website; your resolveLink hook decides otherwise.
     * @param {string} sourceURL e.g. https://vdibart.polis.pub/content/pub.polis.core/post/20260908/x.md
     * @returns {string | null} null when it is not one of this site's posts
     * @example polis.displayURL(new URL(req.url).searchParams.get('source'))
     */
    displayURL(sourceURL) {
      let u;
      try { u = new URL(sourceURL); } catch { return null; }
      if (u.protocol + '//' + u.host !== site || !u.pathname.startsWith('/' + CORE + 'post/') || !u.pathname.endsWith('.md')) return null;
      // Written out, as the index writes it: the URL parser percent-encodes "é".
      let path = u.pathname.slice(1);
      try { path = decodeURI(path); } catch { /* as given */ }
      const address = '/' + pagePath(path);
      const ref = /** @type {any} */ ({ source: sourceURL, url: site + address, path, pagePath: address });
      if (hooks.resolvePath) return (display || site) + websitePath(ref);
      if (hooks.resolveLink) return hooks.resolveLink(site + address, ref);
      return display ? display + address : site + address;
    },

    /**
     * Your website's path for a post: its address (post.pagePath), through
     * your resolvePath hook when you set one.
     * @param {PostSummary} post
     * @returns {string}
     */
    websitePath(post) { return websitePath(post); },

    /**
     * What a catch-all route on your website answers for a request path, so
     * every post is at its address with no redirect when polis.pub links to it:
     *   - { status: 200, post, canonical } at your path for a post;
     *   - at a post's address when resolvePath maps it elsewhere: { status: 308,
     *     location } (fallback 'redirect', the default), or 200 with your path
     *     as canonical (fallback 'serve');
     *   - at an address the post moved away from: { status: 308, location } to
     *     where it is now, one hop;
     *   - null for anything else (your 404).
     * location and canonical are full addresses on your website (display).
     * @param {string} requestPath e.g. "/writing/my-post" (a URL's pathname)
     * @returns {Promise<{ status: 200, post: PostSummary, canonical: string } | { status: 308, location: string } | null>}
     * @example
     * // app/[...path]/page.js
     * const r = await polis.route('/' + (await params).path.join('/'));
     * if (!r) notFound();
     * if (r.status === 308) permanentRedirect(r.location);
     * const post = await polis.getPost(r.post);
     */
    async route(requestPath) {
      const want = routeKey(requestPath);
      const posts = (await readIndex()).filter((e) => e.type === 'post');
      const base = display || site;
      for (const p of posts) {
        if (routeKey(websitePath(p)) === want) return { status: 200, post: p, canonical: base + websitePath(p) };
      }
      for (const p of posts) {
        if (routeKey(p.pagePath) !== want) continue;
        if (fallback === 'serve') return { status: 200, post: p, canonical: base + websitePath(p) };
        return { status: 308, location: base + websitePath(p) };
      }
      for (const p of posts) {
        for (const old of p.previous || []) {
          const oldAddress = '/' + pagePath(old);
          const oldRef = /** @type {any} */ ({ ...p, path: old, source: site + '/' + old, pagePath: oldAddress });
          if (routeKey(oldAddress) === want || routeKey(websitePath(oldRef)) === want) {
            return { status: 308, location: base + websitePath(p) };
          }
        }
      }
      return null;
    },
  };
  return api;
}

/**
 * @typedef {object} PostSummary
 * @property {string} title
 * @property {string} published RFC 3339
 * @property {string} path the source's path on the site
 * @property {string} source the signed markdown's address
 * @property {string} url the post's page on the polis site
 * @property {string} version sha256 of the signed bytes
 * @property {Record<string,string> | null} license the post's own terms
 * @property {string} pagePath the post's address on a site: its author's own path (e.g. /writing/my-post)
 *   or its usual one (/posts/<date>/<slug>.html). polis.pub links to it on your website.
 * @property {string[]} previous source paths the post had before its author moved it (oldest first)
 */

/**
 * @typedef {object} Entry one line of a site's index: anything it publishes
 * @property {string} type "post", "comment", "tag", "attestation", or a type this version does not know
 * @property {string} title
 * @property {string} published RFC 3339
 * @property {string} path the source's path on the site
 * @property {string} source the signed file's address
 * @property {string} url its page on the polis site (posts and comments; "" otherwise)
 * @property {string} version sha256 of the signed bytes
 * @property {Record<string,string> | null} license
 * @property {string} [inReplyTo] a comment's: the post it replies to
 */

/**
 * @typedef {{ site: string, all: Entry[], byType: Record<string, Entry[]>,
 *   posts: Entry[], comments: Entry[], tags: Entry[], attestations: Entry[] }} ContentTree
 */

/**
 * @typedef {PostSummary & {
 *   type: string,
 *   frontmatter: Record<string, any>,
 *   markdown: string,
 *   raw: string,
 * }} Post
 */
