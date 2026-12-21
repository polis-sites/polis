# Themes

*For* [Developers](../../README.md#building-on-polis) · [Writers](../../README.md#writing-on-polis) · [Contributors](../../README.md#contributing-to-polis) — *About* [Content](../README.md#content) — *Kind* [Concept](../../README.md#kinds-of-page) — *Component* [Webapp](../../webapp/README.md) — *See also* [reference](../../api/developer/reference.md) · no spec yet · [guide](../guides/themes.md)

> Part of the foundation set: [bundles](bundles.md), [content types](content-types.md), [shapes](shapes.md), **themes** (this doc). See [architecture.md](architecture.md) for what polis is and where a site runs.

A **theme** decides how a site looks. On the v5 shape, which every site starts on, a theme is a set of **tokens**:
named settings, each with values the contract allows, such as a colour, a font from a short list, or one of a few
choices. The shape draws the page; a theme only picks values. It supplies no CSS and no layout, and nothing a theme sets
can make a reader's browser fetch anything: a font is a name and polis builds its address, and every texture is drawn
by polis from the settings.

What a reader sees is three layers, in order:

1. **the shape's defaults** (the polis look: every token at its default);
2. **the theme's tokens**, from its `v5.json`;
3. **the site's own tokens** (`site/v5.json`), which the owner sets over the theme's and which survive a theme switch.

Then the site's own CSS (`site/custom.css`), if it has any. polis writes all of it into the site's `styles.css` at each
render. How to change any of it: [the themes guide](../guides/themes.md).

---

## What ships today

The `pub.polis.core` bundle ships these themes (declared in `DefaultCoreBundle`, `cli-go/pkg/bundle/bundle.go`, each
defined by its `themes/<name>/v5.json`):

| Theme | Scheme | Look | Selectable? |
|---|---|---|---|
| `daryl` | light | the polis default, as a light theme | ✓ |
| `especial-light` | light | gold on warm fog, navy | ✓ |
| `especial` | dark | gold on charcoal, cream text | ✓ |
| `studio13` | dark | black, white type, one hot orange | ✓ |
| `studio13-nk` | dark | the same look as `studio13` on a v5 site | ✓ |
| `turbo` | dark | midnight blue, electric cyan, a mauve accent | ✓ |
| `vice` | dark | warm Miami blue, coral pink, palm teal | ✓ |
| `zane` | dark | an editor's palette: charcoal, soft teal, salmon titles | ✓ |
| `sols`, `stardust` | | polis's own pages | **No — reserved** |
| `elwood-signal`, `elwood-noise` | | a pair | **No — reserved** |

A theme switch refuses a reserved theme (`reservedThemes`, `cli-go/pkg/theme/loader.go`, checked in
`cli-go/pkg/ops/theme_switch.go`) and any theme polis did not ship. `sols` and `stardust` are kept for
polis's own pages (`stardust` is why.polis.pub's). An operator can still put a site on one by editing its registry.

---

## The token contract

Every value a theme or an owner may set, declared once in `V5Tokens` (`cli-go/pkg/theme/v5tokens.go`). The validator,
the stylesheet writer and the API all read that declaration, and this list is made from it (a test fails if they
differ). An agent reads the same contract, with the site's own values, from `theme_tokens`
([below](#reading-and-setting-tokens)).

A token whose values include another token's name falls back to that token: `bar`'s default `bg` is the page colour,
`accent-2`'s default `site` is the site colour, and so on.

<!-- tokens:begin (made from cli-go/pkg/theme/v5tokens.go; do not edit by hand) -->

The contract is version **2**, with 45 tokens.

### Colour

| Token | Values | Default | What it changes |
|---|---|---|---|
| `scheme` | `light` · `dark` | `light` | light or dark: a dark theme's cards carry depth, and the browser's own controls follow |
| `site` | a colour (`#rgb` or `#rrggbb`) | `#397f84` | the box and card strokes, the active filter, the chrome's accents; lines, links and filled buttons derive from it |
| `text` | a colour (`#rgb` or `#rrggbb`) | `#1c1c2a` | titles, handles, the words that lead |
| `text-soft` | a colour (`#rgb` or `#rrggbb`) | `#3a3a48` | body text |
| `text-muted` | a colour (`#rgb` or `#rrggbb`) | `#605c56` | dates, labels, secondary links |
| `ink` | a colour (`#rgb` or `#rrggbb`) | `#f8f5ee` | text on a filled button |
| `accent-2` | `site`, or a colour | `site` | a second accent: commenters' and replied-to links, counts, selection and focus rings (never the new dot) |
| `panel` | a colour (`#rgb` or `#rrggbb`) | `#d4d2ce` | other sites' initials, on the following list (quiet chips are derived from the card, not this) |
| `bar` | `bg`, or a colour | `bg` | the top bar and the footer |
| `wordmark` | a colour (`#rgb` or `#rrggbb`) | `#005a72` | polis's wordmark, in the footer (the top left is the author's) |

### Type

| Token | Values | Default | What it changes |
|---|---|---|---|
| `font-content` | a font from the list below | `Newsreader` | bodies and comments (and titles, unless font-heading says otherwise) |
| `font-heading` | `content`, or a font from the list below | `content` | titles |
| `font-ui` | a font from the list below | `Inter` | handles, dates, buttons, labels |
| `heading-color` | `text` · `site`, or a colour | `text` | the colour of titles |
| `heading-weight` | `regular` · `medium` · `semibold` · `bold` | `medium` | titles |
| `heading-style` | `upright` · `italic` | `upright` | titles |
| `heading-case` | `as-written` · `small-caps` | `as-written` | titles |
| `date-style` | `plain` · `signal` | `plain` | the date that leads a card: plain, or signal (monospace in accent-2, after a ▸) |

### Page background and texture

| Token | Values | Default | What it changes |
|---|---|---|---|
| `bg` | a colour (`#rgb` or `#rrggbb`) | `#e0deda` | the page behind the cards |
| `bg-gradient` | `none`, or a colour | `none` | the page fades from bg to this colour, in bg-gradient-angle's direction |
| `bg-gradient-angle` | `down` · `down-right` · `right` · `up-right` · `up` · `up-left` · `left` · `down-left` | `down` | which way the page's gradient runs from bg: down (top to bottom), or toward a side or corner |
| `texture` | `none` · `grain` · `dots` · `glitter` · `lines` · `grid` · `waves` | `none` | the pattern on the page behind the cards, drawn by polis |
| `texture-colors` | one to three colours (or `site`), separated by commas | `site` | the pattern's colours |
| `texture-scale` | `small` · `medium` · `large` | `medium` | the pattern's size |
| `texture-density` | `sparse` · `medium` · `dense` | `medium` | how much of the pattern there is |
| `texture-strength` | `faint` · `soft` · `clear` | `faint` | how strongly the pattern shows (capped, so it never competes with the cards) |
| `top-bar` | `solid` · `translucent` | `solid` | the bar behind the menu |

### Cards

| Token | Values | Default | What it changes |
|---|---|---|---|
| `surface` | a colour (`#rgb` or `#rrggbb`) | `#eceae6` | cards and the section box |
| `card-hover` | a colour (`#rgb` or `#rrggbb`) | `#efede9` | the rollover's lift |
| `card-texture` | `none` · `grain` | `none` | a grain inside the cards |
| `card-edge` | `none` · `hairline` · `site` | `site` | the card's outline |
| `rollover` | `off` · `lift` · `glow` | `lift` | a card under the pointer: nothing; the lift and the edge turning; or both and a soft halo |
| `rollover-color` | `stroke`, or a colour | `stroke` | the edge (and halo) under the pointer |

### Links and quotes

| Token | Values | Default | What it changes |
|---|---|---|---|
| `link-style` | `solid` · `dotted` · `wavy` · `hover` | `solid` | links in what people wrote |
| `action` | `site`, or a colour | `site` | the fill of an action link (class="action") in what people wrote: site is the filled-button colour, the site colour darkened until ink reads on it |
| `action-ink` | `ink`, or a colour | `ink` | the text on an action link in what people wrote |
| `quote-style` | `rule` · `mark` · `block` | `rule` | quotations in what people wrote |

### The site's mark

| Token | Values | Default | What it changes |
|---|---|---|---|
| `mark` | `own`, or a colour | `own` | the site's mark on its own pages: its own colours, or this one (only where the owner chose no avatar colours; chosen colours always win) |
| `mark-style` | `solid` · `gradient` · `split` · `ring` | `solid` | how a themed mark is filled: one colour, a gradient to mark-2, split by a bolt, or a ring of mark-2 |
| `mark-2` | a colour (`#rgb` or `#rrggbb`) | `#ffffff` | the mark's second colour (gradient, split, ring) |
| `mark-ink` | a colour (`#rgb` or `#rrggbb`) | `#ffffff` | the mark's initial and pattern, on a themed mark |

### Shape and motion

| Token | Values | Default | What it changes |
|---|---|---|---|
| `corner-radius` | `square` · `small` · `medium` · `large` | `medium` | how round every corner is: cards (square 0, small 7px, medium 14px, large 21px), and the box, buttons and chips in proportion; the mark stays a circle |
| `spacing` | `compact` · `default` · `roomy` | `default` | the room inside and between cards (a card's padding, the gap between cards, the footer's rule); never the space between the first row and the words under the mark |
| `stroke-weight` | `thin` · `medium` · `thick` | `thin` | the outline of cards, the section box and the pinned row: 1px, 2px or 3px (rules inside a card stay hairlines) |
| `motion` | `calm` · `default` · `lively` | `default` | how long movements take (reduced motion always wins) |

### Fonts

A font token names one of these families, never an address; polis builds the address. A name not in the list draws in the default font.

- IBM Plex Sans
- Inter
- JetBrains Mono
- Lora
- Newsreader
- Playfair Display
- Source Serif 4
- Space Grotesk

<!-- tokens:end -->

### The contrast check

A set of values is refused when a pair a reader must read falls short (`CheckV5Contrast`):

- **4.5:1:** `text` on `surface`, on `panel` and on `bar`; `text-soft` on `surface`; `text-muted` on `surface` and on
  `bar`; text on a filled button (`ink` on the site colour, darkened as buttons draw it); and `action-ink` on `action`,
  when a theme sets either.
- **3:1:** `site`, `accent-2`, `heading-color` and `rollover-color` on `surface`; `wordmark` on `bar`; and `mark` on
  `surface`, when `mark` is a colour.

Text never sits on the page itself, so `bg` needs no ratio. The API refuses a failing change and names each pair and the
ratio it reached. A failing `site/v5.json` written by hand is withheld whole at render: the site draws in its theme alone,
`styles.css` carries a comment saying why, and `polis render` prints the reason, each failing pair with its ratio.

---

## Reading and setting tokens

Over MCP, or the site's API (`/v1`), with a connection or key that may **change your site's theme and styles** (the
`appearance` permission); listing and describing themes needs none.

| Task | MCP tool | API |
|---|---|---|
| read every token, what it does, the fonts, the contract version, and the site's values | `theme_tokens` | `GET /v1/site/tokens` |
| set some of the site's own values | `site_set_tokens` | `POST /v1/site/tokens` |
| put some or all back to the theme's | `site_reset_tokens` | `POST /v1/site/tokens/reset` |
| list the themes, describe one | `theme_list`, `theme_get` | `GET /v1/content/theme`, `GET /v1/content/theme/{id}` |
| switch theme | `site_set_theme` | `POST /v1/site/theme` |

There is no CLI command for tokens: from the command line, edit `site/v5.json` and run `polis render`
([the guide](../guides/themes.md#2--restyle-your-own-site)). The worked calls, with an undo, are in the guide.

Each answer to a change carries `previous`, the site's own values from before, so a caller can put them back exactly.
`applies` is false on a site not yet on the v5 shape: its values are kept, and take effect when it moves.

---

## Light vs dark

`scheme` makes a theme light or dark: a dark theme's cards carry depth, and the browser's own controls follow. Most
shipped themes are dark; `daryl` and `especial-light` are light.

**The owner app** (the v5 app, at `/_/`) has its own look, from its own tokens in `frame.css`. It does not take the
site's theme, and it has no light or dark setting. Changing the site's theme never changes the owner app.

⚠️ **Same words, different things.** The owner app's CSS variables, listed in the
[style guide](../../webapp/designer/style-guide.md#1-tokens), are not this contract: there `--bg-light` is the page and
`--bg` the footer, while in the contract (and on a public site) `bg` is the page and `bar` the top bar and footer.

---

## Cross-theme compatibility

When someone signed in to polis.pub visits another site, their way home is drawn at the lower left of the page
(by polis.pub's `https://polis.pub/nav.js`, walked in the [widget and nav tour](../../handbook/foreign-site-widget.md)), in a closed shadow root and in the visitor's own colours, from their own
`.well-known/polis` avatar. It leaves the host's top bar alone, so no theme has anything to supply for it. (A theme for
the unsupported stream shape also sets filter colours for a visitor's bar: see [shapes](shapes.md#the-blog-and-stream-shapes-v3-and-v4).)

---

## Active theme (per tenant)

The active theme is the site's private configuration, never part of its public identity:

```json
// .polis/bundles/registry.json
{
  "active_theme": "pub.polis.themes.vice",
  "active_shape": "pub.polis.shapes.v5"
}
```

Switching theme (enhance › Site theme, `polis site set theme <name>`, or `site_set_theme`) refuses a reserved theme and
any name the site doesn't have, updates `active_theme`, and re-renders the site. The site's own tokens are kept. On a
site you host yourself, a [theme of your own](../guides/themes.md#3--write-a-theme-of-your-own) is one it has; on
polis.pub, only the themes polis ships are.

---

## Writing a theme

Restyling your own site, and making a theme of your own (and where one can be used today), are tasks:
[the themes guide](../guides/themes.md).

---

## See also

- [shapes.md](shapes.md) — What a theme's tokens are drawn by.
- [bundles.md](bundles.md) — What themes ship *inside*.
- [style guide](../../webapp/designer/style-guide.md) — The rules every v5 page follows.
- [content-system.md § SHAPE / BUNDLE / THEME](content-system.md#shape--bundle--theme) — Deep reference.
