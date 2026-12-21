# Choose a theme, restyle your site, or write a theme

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [concept](../concepts/themes.md) · [reference](../../api/developer/reference.md) · [guide](../../webapp/user/user-manual.md#site-theme)

A theme decides how your published site looks, and on a v5 site (every new site) it is a set of **tokens**: named
settings such as the site colour, the fonts and the corners. This page walks through three tasks: switching theme,
changing your own site's tokens, and writing a theme of your own. Every token, what it changes and what it allows is in
[the token contract](../concepts/themes.md#the-token-contract).

## 1 · Switch to a theme that ships

- **In the app:** *enhance* › *Site theme* ([user manual](../../webapp/user/user-manual.md#site-theme)).
- **At the command line:** `polis site set theme vice`, in your site's folder. It re-renders.
- **Over MCP or the API:** `theme_list` (`GET /v1/content/theme`) lists the themes; `site_set_theme`
  (`POST /v1/site/theme` with `{"theme": "vice"}`) switches.

The shipped themes, and the reserved ones you can't pick, are in
[*What ships today*](../concepts/themes.md#what-ships-today). Your own tokens (below) are kept across a switch, and your
site's theme never changes the owner app's look ([*Light vs dark*](../concepts/themes.md#light-vs-dark)).

## 2 · Restyle your own site

Your own values sit over your theme's, in `site/v5.json`. Set them in any of three ways.

**In the app:** *enhance* › *Site theme* has *Randomise* (a new look within the theme) and *Revert*.

**Over MCP**, with a connection that may change your site's theme and styles (the `appearance` permission). Ask your
agent, or call the tools yourself:

1. `theme_tokens` reads the contract: every token with its kind, allowed values, default and what it changes, the
   fonts, the contract version, and your site's values. One token, as it answers:

   ```json
   {"name": "texture", "kind": "choice", "allowed": ["none", "grain", "dots", "glitter", "lines", "grid", "waves"],
    "default": "none", "changes": "the pattern on the page behind the cards, drawn by polis"}
   ```

2. `site_set_tokens` with `{"tokens": {"site": "#f0a050"}}` sets a value. It answers with your values now
   (`site_values`) and from before (`previous`):

   ```json
   {"applies": true, "contract_version": "2", "previous": {}, "site_values": {"site": "#f0a050"}, "theme": "vice"}
   ```

3. **To undo**, send `previous` back with `replace: true`. Here `previous` was empty, so
   `{"tokens": {}, "replace": true}` puts the site back to its theme alone. `site_reset_tokens` with
   `{"tokens": ["site"]}`, or `{"all": true}`, does the same by name.

**Over the API**, the same three: `GET /v1/site/tokens`, `POST /v1/site/tokens` and `POST /v1/site/tokens/reset`, with
the same bodies, and a token with the `appearance` permission
([making one](../../webapp/user/user-manual.md#rosie-and-other-agents)).

A value the contract does not allow, or one that fails the [contrast check](../concepts/themes.md#the-contrast-check), is
refused and nothing changes. On a dark theme, for instance, a dark site colour:

```json
{"error": {"code": "invalid_request", "message": "refused: fails the contrast check: site on surface reaches 2.27:1, needs 3.0:1; …"}}
```

**By hand**, from the command line (there is no token command): write `site/v5.json` in your site's folder, then
`polis render`.

```json
{"tokens": {"site": "#f0a050", "corner-radius": "square"}}
```

⚠️ By hand, nothing checks the values as you write them. If they fail the contrast check, the render ignores the whole
file and draws your theme alone. `polis render` says so, naming each pair that fails and the ratio it reached, and a
comment in your site's `styles.css` says the same. Run `polis render` after a change, or set the values over MCP or the
API instead, which refuse a failing change with the reason.

## 3 · Write a theme of your own

A theme is one file, `v5.json`: a note (kept as a comment in each site's `styles.css`) and the tokens it sets. Any token
it leaves out stays at the polis default.

1. **Make the folder and the file**, under the name of your theme (lowercase letters, digits and hyphens):

   ```text
   .polis/bundles/pub.polis.core/themes/my-theme/v5.json
   ```

   ```json
   {
     "note": "my-theme: a warm light theme",
     "tokens": {
       "scheme": "light",
       "site": "#9a4a1c",
       "bg": "#efe6da",
       "surface": "#fbf6ef",
       "font-content": "Lora",
       "corner-radius": "small",
       "texture": "grain"
     }
   }
   ```

   ⛔ It must be in that folder: a v5 theme in `site/themes/` is not read.

2. **Make it active**, as you would a theme polis ships. It renders the site:

   ```bash
   polis site set theme my-theme
   ```

   It is offered only if its `v5.json` passes the token contract and its contrast check; if it isn't, `polis site set
   theme` lists the themes you can choose.

3. **Look at it.** Your site's `styles.css` now carries your values after the shape's stylesheet.

### ⚠️ Where a theme of your own can be used

**On a site you host yourself**: on this computer, on a static host, or on your own server. There the app's theme picker,
`theme_list` (marked `own`) and `polis site set theme` offer it, `polis validate` passes, and
[Tailor](../concepts/actors.md#tailor) leaves it in place.

**Not on polis.pub.** Its maintenance moves a theme folder polis didn't ship into quarantine and resets `active_theme` to
a shipped theme. To restyle a polis.pub site, set your own tokens over a shipped theme (step 2).

⚠️ **Don't edit a shipped theme in place.** `polis render` reinstalls every shipped file whose bytes differ from the
copy built into polis, so your edit stops being used at the next render (it keeps your copy in `.polis/render-backup/`
and says so). Copy it under a new name instead, or set your own tokens over it (step 2).

On a site still on the unsupported blog or stream shape, a theme is a stylesheet instead: its last full guide is at
[v0.73.0](https://github.com/polis-sites/polis/blob/v0.73.0/docs/general/guides/themes.md).
