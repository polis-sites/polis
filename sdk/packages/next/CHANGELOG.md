# Changelog

## [0.3.1]

- `polisFetch` reads a site's comments, follow list and profile again after an hour (`createPolisFetch({ others })`
  sets another number): no webhook announces them. Its posts still wait for the webhook.
- The README says to keep Next.js's Cache Components off, and why: new apps have it on by default, and the setup as
  written didn't build there.

## [0.3.0]

- The first version on npm, for `@polis-pub/sdk` 0.3.0.
- Licensed under Apache-2.0, so a website of any licence can use it.
- Posts read from another site with `polis.at(site)` no longer stay as they were first read: no webhook announces
  them, so `polisFetch` now lets them (and `getLatest`) expire after an hour. `createPolisFetch({ others })` sets
  another number of seconds. Your own site's reads still wait for its webhook.

## [0.2.0]

- A post at its author's own path (`/writing/my-post`) is cached under the same tag as its page, so its webhook
  refreshes it (it was tagged as `/posts/writing/my-post.html` and never refreshed). A moved post's webhook
  (`object.previous_url`) refreshes its old page too.
- `polisPostRedirect` answers 308 (permanent), and is now for links that carry only a post's source:
  polis.pub links to a post's address on your website directly. The README shows the catch-all page
  (`polis.route`) that serves each post there.

## [0.1.0]

- First release.
- `polisFetch` asks for the cache (`cache: 'force-cache'`): since Next 15 an
  unasked fetch is not cached, and its tags revalidated nothing.
- The webhook expires a post's pages at once (`revalidateTag(tag, { expire: 0 })`),
  the form Next 16 requires.
- `polisRefresh({ secret })`: a route that re-reads everything from the polis
  site on demand (no post needed); every `polisFetch` read now also carries the
  `polis` tag (`TAG_ALL`) it expires.
