# Shapes

*For* [Developers](../../README.md#building-on-polis) — *About* [Content](../README.md#content) — *Kind* [Concept](../../README.md#kinds-of-page) — *See also* [reference](content-system.md) · no spec yet · no recipe yet

> Part of the foundation set: [bundles](bundles.md), [content types](content-types.md), **shapes** (this doc), [themes](themes.md). See [architecture.md](architecture.md) for what polis is and where a site runs. For the deep reference, see [content-system.md](content-system.md).

A **shape** is a *rendering approach* — the set of HTML templates (and optionally client-side scripts) that turns a polis site's signed content into a user-facing surface. Shapes are declared by [bundles](bundles.md); themes (CSS only) sit on top of shapes; together they decide what a polis site *looks and behaves like*.

**v5 is the shape: every new site starts on it**, and on polis.pub every site is on it. It draws the site as cards
under its own menu (posts, comments, about, following). Each item's own page is the item open with its neighbours
folded around it, the home page is the newest posts, and any other view is addressed by its PQL sentence
(`/pql/<sentence>`) and drawn by `v5.js`. Its wire name is `pub.polis.shapes.v5`. Two older shapes still render for a
site that records one ([below](#the-blog-and-stream-shapes-v3-and-v4)).

---

## What a shape ships

Every shape lives under a bundle's `shapes/<version>/` directory, declared in `bundle.json`. The v5 shape is a frame
and one template per kind of card, plus the controller:

```
.polis/bundles/pub.polis.core/shapes/v5/
├── frame.html              # every page: the top bar with the site's menu, the column, the footer
├── post.html               # a post's card (open on its own page, folded elsewhere)
├── comment.html            # one of the site's own comments, as a card
├── about.html              # the profile card
├── following.html          # the following card, and person.html its rows
├── v5.css                  # the shape's stylesheet; a theme's tokens set its variables
└── v5.js                   # the controller: opens and folds cards, redraws a view from its sentence
```

⚠️ **A v5 theme is tokens only** (`v5.json`), and it never replaces a template: only the shape's own files are read
(`cli-go/pkg/theme/loader.go`). How a site looks is its theme's tokens plus its own CSS ([themes](themes.md)).

---

## The render pipeline

When a site is rendered (`polis render`, or by the webapp after a write), the v5 shape writes each post's and comment's
own page (`posts/<date>/<slug>.html`, `comments/<date>/<slug>.html`), the home page (`index.html`, the newest posts),
the profile (`about.html`, served at `/about`), `styles.css` (the shape's stylesheet, then the theme's tokens, then the
site's own CSS), `/v5.js`, `sitemap.xml` and the site's feed (`feed.xml`, [below](#the-feed-feedxml)).

Every page reads without script. `v5.js` opens and folds cards and, for a view's address (`/pql/<sentence>`, which the
server answers with `index.html` marked with its sentence), fetches the sentence's items from the site's own `/pql/` as
JSON and draws each by taking its card from its own page. See [PQL](../reference/pql.md) for how sentences compose.

---

## The feed (`/feed.xml`)

Every v5 site publishes a feed at **`/feed.xml`**, so anyone can follow it from an ordinary feed reader, with no polis software and no discovery service. It is an [Atom](https://www.rfc-editor.org/rfc/rfc4287) feed (what people usually call an RSS feed) of the site's **newest 50 posts, in full**. Every page of the site links it in its head (`<link rel="alternate" type="application/atom+xml" href="/feed.xml">`), so a reader given the site's address finds it.

⭐ **The feed is a projection of the signed markdown, exactly as the HTML pages are.** A post's signed markdown is the source. The feed, like each page, is derived from it on every render: regenerated, never authored, and **not signed itself**. Delete `feed.xml` and the next render writes the same file again. So the feed is not a second copy of the content and not a way of publishing it; it is one more view of what the site has signed. Whoever wants proof follows an entry to its source:

- Each entry links the post's page (`rel="alternate"`, `text/html`) and **its signed markdown** (`rel="related"`, `text/markdown`), whose signature anyone can check against the site's key ([verify content](../../signet/guides/verify-content.md)).
- The site's current terms are in the feed's `<rights>`, as a sentence, with a `rel="license"` link to the site's terms page. A post that carries its own terms, frozen when it was published, carries them on its entry. A site that states no terms has none in its feed. See [licence](../../signet/spec/license.md).
- Where the owner's own website displays the site (a [projection](../../signet/spec/attestation.md#42-projection-authorises-a-display-site-and-the-display-confirms) the site authorised and the website confirmed), each entry's page link is the post's address on that website, where its page lives. If the projection is withdrawn, the entries link the polis site's pages again. The signed markdown is always linked on the polis site.

Publishing, editing and unpublishing a post each show in the feed after the render that follows them. The feed is a static file written beside the pages, so it works on any static host (S3, GitHub Pages, a plain web server). The blog and stream shapes publish no feed.

⚠️ This is not the *following feed* in the owner app (what the people you follow have posted, `pub.polis.feed`), which is a private cache built from the discovery service.

---

## Active shape (per tenant)

Like the active theme, the active shape is **private per-site config**:

```json
// .polis/bundles/registry.json
{
  "active_theme": "pub.polis.themes.zane",
  "active_shape": "pub.polis.shapes.v5",
  "installed_bundles": [
    { "name": "pub.polis.core", "path": ".polis/bundles/pub.polis.core", "shape_versions": { "...": "..." }, "theme_versions": { "...": "..." } }
  ]
}
```

The same `content/pub.polis.core/post/...` files render through any shape, because the content is the source of truth
and the shape only decides how to present it. Changing shape is a field change and a re-render, and doesn't touch
signed content.

---

## The blog and stream shapes (v3 and v4)

Before v5, polis had two shapes. The **blog** shape (`pub.polis.shapes.v3`) made classic pages: one per post, a dated
archive, tag pages. The **stream** shape (`pub.polis.shapes.v4`) made one page, a scrolling stream re-filtered by a PQL
sentence in its address; polis.pub led with it until v5. v5 keeps what each got right: every item has its own page
again, and that page is the stream at that item.

⚠️ **Neither is supported, and both still render exactly as before** for a site that records one. A new site starts
on v5 and nothing offers v3 or v4. Their templates use the syntax in [templating](../../cli/user/templating.md), and a
theme for them may ship its own templates (`studio13-nk` ships `index.html`, `post.html` and `posts.html`); a site from
before v0.63 that records no shape renders as blog. On polis.pub, and any custodied deployment, the maintenance cycle
moves a site on either of them to v5. A site you run yourself keeps the shape you set: [Tailor](actors.md#tailor)
reports it, with how to switch ([upgrade a site](../../cli/user/upgrade-a-site.md)). The last full description of both
is at [v0.73.0](https://github.com/polis-sites/polis/blob/v0.73.0/docs/general/concepts/shapes.md).

A bundle declaring shapes of its own is not implemented: polis loads only the core bundle embedded in its binary.

---

## See also

- [bundles.md](bundles.md) — Shapes are declared by, and shipped with, a bundle.
- [themes.md](themes.md) — The tokens that set how a shape looks.
- [content-types.md](content-types.md) — What gets rendered (posts, comments) — independent of *how*.
- [pql.md](../reference/pql.md) — The query language behind v5's views.
- [content-system.md § SHAPE / BUNDLE / THEME](content-system.md#shape--bundle--theme) — Deep reference.
