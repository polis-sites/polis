# Make polis your own

*For* [Writers](../../README.md#writing-on-polis) · [Hosts](../../README.md#hosting-your-own-site) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [guide](../../webapp/user/user-manual.md) · [guide](../../webapp/user/connect-your-ai.md) · [concept](../concepts/architecture.md)

Start with the basics and go as far as you like. Each step below changes more than the one before it and asks more of
you. You can stop at any of them: your posts and your followers are the same throughout.

| Step | You can change | You need |
|---|---|---|
| [1 · Settings](#1--change-the-settings) | your name, avatar, theme, terms, and who can comment | nothing |
| [2 · Your AI](#2--connect-your-ai) | the colours and fonts, and how you read, write and reply | an AI app that can connect to your site |
| [3 · Your own look](#3--design-your-own-look) | every colour, font and corner, or a whole theme | the same AI app, or a text editor on a site you host |
| [4 · Your own rules](#4--set-your-own-rules-and-add-buttons) | exactly who may comment and message, and buttons in posts | some markdown; a token or a text editor for the rules |
| [5 · Scripts and apps](#5--write-scripts-and-apps) | anything a program can do with your site | a terminal and some code |
| [6 · Your own website](#6--build-your-own-website-and-keep-polispub) | everything a reader sees, at your own domain | a website you can build and host |
| [7 · Your own host](#7--host-it-yourself) | where your site lives and who holds its key | a terminal and a web host |

Steps 1 and 2 are written for a site on polis.pub. On a site you host, step 1 is the same while its app is running, and
for step 2 you connect with a token: [connect a self-hosted site](../../webapp/user/connect-your-ai.md#connect-a-self-hosted-site).

## 1 · Change the settings

Open your site's app and choose **enhance**. Your settings are there in groups, and **search settings** finds one by
name.

- **You:** **Name on your posts**, and **Avatar**, where **Randomise** draws a new one.
- **Your site:** **About you**, the few lines a visitor sees when they open your site's mark. **Theme**, where
  **Change** picks a theme, **Randomise** gives it a new look and **Revert** goes back. **Terms of use**, for what
  others may do with your writing, AI training included.
- **People:** **Show straight away**, for whose comments appear on your posts without waiting for you.

**What it can't do:** pick an exact colour or font. That is step 2.

**The full guide:** [the polis app](../../webapp/user/user-manual.md#enhance).

## 2 · Connect your AI

Use an AI app you already have, such as Claude, ChatGPT or Cursor, and ask for what you want in your own words.

1. In **enhance**, open **Agents** and copy **Your agent address**.
2. In your AI app, add it as a custom connector (some apps call it an MCP server).
3. A polis.pub window opens. Sign in, tick what the app may do, and press **Connect**.

Then try:

> Make my site feel like autumn.

If you don't like it, say *"Put it back."* Or ask what's new from the people you follow, have it draft a reply, or go
through the comments waiting for you.

**What it can't do:** anything you didn't tick, and some things whatever you tick, such as taking a post down, reading
your messages or replacing your key. Everything it writes is marked as its work, and you can disconnect it at any time.

**The full guide:** [connect your AI](../../webapp/user/connect-your-ai.md), with
[things to ask it](../../webapp/user/connect-your-ai.md#things-to-ask-it). Why some features are only here:
[MCP preferred](../mcp-preferred.md).

## 3 · Design your own look

A theme is a list of named settings: the site colour, the fonts, the shape of the corners, the pattern behind your
posts. You can set any of them over the theme you picked. polis refuses a combination that would be hard to read.

- **On polis.pub,** ask your connected AI for exactly what you want: *"Make my site colour #f0a050 and the corners
  square."*
- **On a site you host,** you can also write them in `site/v5.json` and run `polis render`:

  ```json
  {"tokens": {"site": "#f0a050", "corner-radius": "square"}}
  ```

**What it can't do:** change the layout of the page. A whole theme of your own works only on a site you host (step 7).
polis.pub puts back a theme it ships.

**The full guide:** [themes](themes.md), and [every setting](../concepts/themes.md#the-token-contract).

## 4 · Set your own rules, and add buttons

**Rules** say who may comment on your posts and who may message you, down to one site. This one refuses everything
from `spammer.example`:

```jsonl
{"active":true,"policy":"deny all from all at spammer.example"}
```

On polis.pub, your AI can add a refusal like this if you ticked that. Any other rule goes through your site's API, with a
full-access token (step 5). On a site you host, you edit the file.

**Buttons** turn a link in a post into something to press, like a tip jar or a sign-up:

```html
<a class="action" href="https://example.com/tip">Tip me</a>
```

Switch the editor to markdown with its **md** button before typing that.

**What it can't do:** run your own scripts on your pages. polis.pub serves no script written by a site's owner.

**The full guides:** [policies](../../cli/user/policies.md) and [buttons in posts](buttons-in-posts.md).

## 5 · Write scripts and apps

Everything the app does goes through your site's API, and your own code can use the same one. Reading what you've
published needs no password:

```bash
curl https://discover.polis.pub/v1/content/post
```

To write, make a token in **enhance** › **Agents** › **Tokens** and tick only what your script needs.

There is also a command line, `polis`, for a site that lives on your own computer: write, sign, render and check it,
with no server running.

```bash
polis post hello.md
polis site set theme vice
```

**What it can't do:** run the command line on a polis.pub site. Use the API or your AI for that.

**The full guides:** [the site's API](../../api/README.md) and the
[command reference](../../cli/user/command-reference.md).

## 6 · Build your own website, and keep polis.pub

Your polis site can stay on polis.pub and do the work, while a website you build shows your posts in any design, at your
own domain. Your site signs a record saying that website is yours, and readers can check it.
[vdibart.com](https://vdibart.com) is one.

**What it can't do:** hold your key or receive your comments. polis.pub still does both.

**The full guide:** [your own website](your-own-website.md).

## 7 · Host it yourself

A polis site is a folder of files, so it can live anywhere that serves files: GitHub Pages, Vercel or a server of your
own. You hold your key, and nothing about your site depends on polis.pub running it.

- **Starting fresh:** [get started](get-started.md).
- **Already on polis.pub:** [move your site off polis.pub](move-off-polis-pub.md). Your posts come with you, and
  everything you signed still checks out.
- **Looking after it:** [host your own site](self-hosting.md), for backups, upgrades and what needs a running server.

**What it can't do:** on a host that only serves files, receive direct messages or decide comments while your computer
is off. And your address changes, unless you started with your own.
