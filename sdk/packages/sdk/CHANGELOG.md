# Changelog

## [0.3.5]

- `licenseNotice(post)` says the post's terms in plain words, the same ones polis's own pages use: "No AI training on
  this work, except the models a search engine needs to index it and link readers back. …" It named the licence by its
  identifier. It is still one line of plain text.
- `licenseTerms(post)`: the same words, the full terms' address and the licence's identifier, separately, so a page can
  link the terms.

## [0.3.4]

- The widget it loads is 1.8.3: a reader whose stored site is wrong can name another one from the reply box, and what
  they wrote stays in it.

## [0.3.3]

- The widget it loads is 1.8.2. It is readable on any page: a colour your website doesn't set is made from your page's
  own text colour, not a fixed light one that light text disappeared into. A reply being written stays in the box
  through connecting, a reload or going back, until it is published.
- AGENTS.md lists every style token the widget reads.
- `social.connectURL` drops a fragment from the return address (all but `#comments`), which the reader's site refuses.

## [0.3.2]

- The default `resolveLink` sends only a post's links to the site's other posts to your website. It sent every
  link to the site there, so a post's links to the site's feed, terms, app or a comment answered 404 on your website;
  they now stay on the site, where those pages are. A post's own path (e.g. `/writing/my-post`) is recognised from the
  site's index, which is read only when a link might be one.

## [0.3.1]

- `getComments(post)` asks for a post's comments by its signed source, which is what a comment points at. It
  asked by the post's page address and found none.
- `getLatest()` asks the discovery service, `https://ds.polis.pub`, when you name none. It asked
  `discover.polis.pub`, a polis site, and failed every time.
- With `@polis-pub/next`'s `polisFetch`, `getComments`, `getFollowing` and `getProfile` are read again after an hour,
  like another site's posts: no webhook announces a new comment, a follow or a profile change. They had been kept
  until `polisRefresh`.
- AGENTS.md says to keep Next.js's Cache Components off.

## [0.3.0]

- The first version on npm.
- Licensed under Apache-2.0, so a website of any licence can use it.
- `relMe(site)`: the `rel="me"` link a website's pages carry to the polis site they display, the other half
  of the link the site's own pages now make to the website.
- `social.signupURL(author, returnUrl)`: where a reader with no polis site makes one (polis.pub's front page,
  which makes nothing until they confirm their email, then follows the author and brings them back).
  `social.signupAndPublish` and `social.signupAndFollow` are removed: polis.pub no longer makes a site from
  the widget, and their addresses answer `410` with the front page's address.
- The widget it loads is 1.8.0.
- A read of another site (`at(site)`) or of the discovery service carries `polis: { other: true }` in the options
  given to your `fetch`, so a fetch that caches can let it expire: your site's webhook never announces it.

## [0.2.0]

- A post's address: `pagePath` on every post (its author's own path, e.g. `/writing/my-post`, or
  `/posts/<date>/<slug>.html`), and `previous` (the source paths it had before its author moved it).
  `getPost` reads a post by its address too.
- `route(requestPath)`: what a catch-all route on your website answers, so every post is at its address,
  where polis.pub links to it with no redirect: the post (with its canonical address), one permanent redirect
  from an address the post moved away from, or null.
- `resolvePath(pagePath, post)` hook: put posts at paths of your own. `route` and `displayURL` follow it; a
  post's address answers a permanent redirect to yours, or the post itself (`fallback: 'serve'`). A path is
  always on your website.

## [0.1.0]

- First release.
- The content tree: `getIndex()` (everything a site publishes, grouped by type),
  `walk({ types })` (newest first, each node read only when loaded), `load()`,
  `getComment()`, `getTags()`, and `at(site)` to read another site (the sites it
  follows) with the same options.
- A comment's page address is `/comments/…` (it was built like a post's).
- A title the index carries with its YAML quotes loses them.
