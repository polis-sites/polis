# Accessibility

*For* [Writers](../README.md#writing-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Reference](../README.md#kinds-of-page)

polis aims for [WCAG 2.2](https://www.w3.org/TR/WCAG22/) level AA on the pages it draws: a site's public pages,
the owner app, and polis.pub's own pages (the front page, why.polis.pub and validate.polis.pub). It does not claim
conformance. This page says what is checked, and by what, and what is known not to meet the target.

## What polis checks

Each of these is a test in the build, so a change that breaks one fails before it ships.

| What | Where | How |
|---|---|---|
| Text colours in a v5 theme reach **4.5:1** on the surfaces text sits on (the card, the panel, the bar), and text on a filled button reaches 4.5:1. The site colour, the second accent and headings need 3:1. | every v5 site's theme | A theme, or a site's own colour values, that fail are refused, naming the pair and its ratio. The site colour is moved toward the text colour until it reaches 4.5:1 where it is drawn as small text. |
| Gold drawn as a mark in a v5 theme (a focus ring, a count, the site's mark, a title) reaches **3:1** on every background it meets, the page behind the cards included. | every v5 theme polis ships | measured from each theme's tokens |
| The front page's gold text reaches 4.5:1 on every background it sits on, the "Write Something" button included. Its gold marks that carry meaning (the arrow, the underline of a link, a button's or field's border, a quote's bar) reach **3:1**; hairlines, hover effects and disabled buttons are not held to it. | polis.pub | measured from the page's own palette |
| Every menu button keeps a name (`aria-label`) when a narrow screen hides its label. | polis.pub, the owner app, every v5 site | |
| A page has one `h1`, and its headings never skip a level going down: each card's title is an `h2`. On an item's own page the item's `h1` is the first heading: the newer items drawn above it carry their titles as words, not headings. | every v5 site | checked on a rendered site |
| A site can state its language, and every page says it in `<html lang>`. A site that states none says English. | every v5 site | `polis site set language <tag>` |
| The focus ring of a v5 theme, whatever its colour, reaches **3:1** on every background it is drawn on: the page, a card and the bar. | every v5 theme polis ships | measured from each theme's tokens; a site's own colours are corrected on the page the same way |
| A visible ring shows where keyboard focus is, and a reader who asks for less motion gets no animation or transition. | polis.pub, why.polis.pub, validate.polis.pub | |

Beyond the tests: the owner app and v5 sites' public pages carry `prefers-reduced-motion` rules for their own animations, icons
are hidden from screen readers (`aria-hidden`) with the control's name given in words.

## Known gaps

- **No automated audit and no testing with assistive technology.** Nothing runs an accessibility checker such as
  axe over the pages, and no one has tested them with a screen reader. The checks above are the ones a test states.
- **A post cannot state a language of its own.** A site's language applies to all its pages; a post written in
  another language is announced in the site's.
- **The blog (v3) and stream (v4) shapes are unchanged.** They are no longer offered and still render as before:
  they say `lang="en"` whatever the site states, and their headings are as they were.
- **Pages rendered before these checks** keep `h3` card titles until the site is rendered again.
- **The owner's edit and home links are in every reader's copy of a page**, hidden with CSS (`display: none`, which
  also hides them from screen readers) and shown only to the site's owner.
- **A theme's colours are checked, but a site's custom CSS is not**: it can set any colour.

To report a barrier, open an issue on the [polis repository](https://github.com/polis-sites/polis/issues).
