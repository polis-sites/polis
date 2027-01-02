# Get started: pick where your site lives

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [reference](../../cli/user/command-reference.md) · [guide](../../webapp/user/user-manual.md) · [concept](../security/who-holds-your-key.md)

A polis site is a folder of files: your posts, signed with your key, and the web pages made from them. Where that folder
lives is your choice, and the rest of polis works the same. Pick one:

| You want to | Choose | You need | Who holds your key |
|---|---|---|---|
| Write now, with nothing to install | [polis.pub](#1--on-polispub) | an email address | polis.pub |
| Try polis and publish nothing | [This computer only](#2--on-this-computer-only) | a terminal | you, on this computer |
| A free site of your own, on a host you already use | [GitHub Pages](#3--on-github-pages) | a GitHub account and git | you, on this computer |
| The same, on Vercel | [Vercel, as a static site](#4--on-vercel-as-a-static-site) | a Vercel account and git | you, on this computer |
| Your own polis server that runs while you're away | [A remote instance](#5--a-remote-instance-of-your-own-experimental) ⚠️ experimental | a Vercel account | the server, with your recovery key on your computer |

You can move later: a polis.pub site can be exported, and a site can continue at a new address with
[`polis branch`](../../cli/user/command-reference.md#polis-branch). Each quick start ends with the same check,
`polis validate <your address>`, which should say `0 failed`.

## Install polis

Every choice but polis.pub needs the polis command-line tool. One line installs it, checking the release's signature
first ([what it checks](../security/SECURITY.md)):

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
polis version
```

It puts `polis` in `~/.local/bin`, the command line and the web app (`polis serve`) in one program; add that folder to
your `PATH` if it says to.

## 1 · On polis.pub

1. Go to [polis.pub](https://polis.pub). Under *Host it for me*, pick a handle and enter your email address.
2. Type in the six-digit code polis.pub emails you, or click the link in that email. Your site is `https://<handle>.polis.pub`, and you're in its app.
3. Check it from anywhere, if you have polis installed: `polis validate https://<handle>.polis.pub`.

**Your key** is made and held by polis.pub, which signs for you. You can download your whole site, key included, at any
time, and take it elsewhere: in the app, *enhance* › *Your data* › *Take it with you*. What that means: [who holds your key](../security/who-holds-your-key.md).

## 2 · On this computer only

Nobody else can read a site that lives only here: it is for trying polis, writing drafts, or reading an exported
site.

```bash
mkdir my-site && cd my-site
export POLIS_BASE_URL="http://localhost:8765"   # the address it answers at here
polis init                                 # asks your name and your terms; it saves the address in .env
polis serve --port 8765                    # leave it running; it opens your app
```

`polis serve` is part of the program the installer puts in place; a command-line-only build says it needs the bundled
binary.

In a second terminal, in `my-site`:

```bash
echo "# Hello World" > hello.md
polis post hello.md                     # signs it and moves it into the site: hello.md is gone from the folder
polis validate http://localhost:8765    # 0 failed, while serve is running in the first terminal
```

The app (the one-time link `serve` prints) does the same from a browser. Open `http://localhost:8765/` to see the site as
a reader would. **What it doesn't do:** nobody can follow you, comment or send you a message, because nothing outside this
computer can reach it. To publish it later, choose an address and follow 3 or 4 from *Set the address*; the address is
part of every page, so set it and run `polis render` before you upload.

**Your key** is `.polis/keys/id_ed25519`, made on this computer and never sent anywhere.

## 3 · On GitHub Pages

Your site at `https://YOUR-NAME.github.io`, served free by GitHub. Replace `YOUR-NAME` with your GitHub user name, or
with an organization's name for a site of the organization's. A live example, made exactly this way:
[polis-sites.github.io](https://polis-sites.github.io), and
[its repository](https://github.com/polis-sites/polis-sites.github.io). [A polis site, file by file](a-site-file-by-file.md) tours
every file in it, and says what a site hosted this way can't do.

⚠️ A polis site must be at the root of its address: `YOUR-NAME.github.io`, or a custom domain. A project page under a path
(`YOUR-NAME.github.io/blog`) doesn't work.

**Set the address and make the site:**

```bash
mkdir ~/my-site && cd ~/my-site
export POLIS_BASE_URL="https://YOUR-NAME.github.io"
polis init               # asks your name and your terms; it saves the address in .env

echo "# Hello World" > hello.md
polis post hello.md      # signs it, moves it into the site and makes its pages
```

**Put it on GitHub.** A commit carries the email address git is set to, and pushing it to a public repository publishes
it; the optional line keeps yours private with your GitHub noreply address (under *Settings › Emails* on github.com).

```bash
git init -b main
git config user.email "ID+YOUR-NAME@users.noreply.github.com"   # optional: your noreply address
git add . && git commit -m "First post"
git ls-files | grep -E '^\.polis/|^\.env'       # must print nothing: .polis/ holds your private key
gh repo create YOUR-NAME.github.io --public     # an organization's: gh repo create YOUR-NAME/YOUR-NAME.github.io --public
git remote add origin https://github.com/YOUR-NAME/YOUR-NAME.github.io.git
git push -u origin main
```

`polis init` wrote a `.gitignore` that keeps `.polis/` and `.env` out, and a `.nojekyll` without which GitHub Pages leaves
out `.well-known/`, where your site's identity is. polis drew the pages for a plain file host, which GitHub Pages is
([why it matters](a-site-file-by-file.md#drawn-for-plain-files-or-for-a-server)). GitHub turns Pages on for a repository of
this name at the first push: check that its *Settings › Pages* publishes from the `main` branch, then wait a minute or
two.

**Check it:**

```bash
curl -sI https://YOUR-NAME.github.io/.well-known/polis | head -1    # HTTP/2 200
polis validate https://YOUR-NAME.github.io                          # 0 failed
```

**Next posts:** `polis post next.md`, then `git add . && git commit -m "…" && git push`.
**Optional:** `polis register` joins the Discovery Service. Until you do, nobody's comments reach you, your posts don't
show in most followers' feeds, and your own comments don't reach the people you reply to. A site works without it: [what works without a Discovery Service](../concepts/without-a-discovery-service.md).

**Your key** is `.polis/keys/id_ed25519` on this computer. It is never in the repository; check
`https://YOUR-NAME.github.io/.polis/keys/id_ed25519` answers 404.

## 4 · On Vercel, as a static site

Your site at `https://PROJECT.vercel.app` (or a domain of your own), served by Vercel from a git repository. Choose
`PROJECT`, the Vercel project's name, first: the address is part of every page.

1. Make the site as in 3, with `export POLIS_BASE_URL="https://PROJECT.vercel.app"`, and push it to a repository of any
   name on GitHub, with the same check that `.polis/` and `.env` aren't in it.
2. In Vercel, import that repository as the project `PROJECT`, with the framework preset **Other**, no build command, and
   the repository's root as the output directory.
3. Check it: `curl -sI https://PROJECT.vercel.app/.well-known/polis | head -1` (200), then
   `polis validate https://PROJECT.vercel.app` (0 failed), and that `https://PROJECT.vercel.app/.polis/keys/id_ed25519`
   answers 404.

Upload with git, not by dragging the folder or deploying it with the Vercel command line: git leaves `.polis/` and `.env`
out, and an upload of the folder may not.

**Your key** stays on this computer, as with GitHub Pages.

## 5 · A remote instance of your own (experimental)

⚠️ **Experimental.** A remote instance is polis's server running for you on a host, today Vercel: your site answers,
receives messages and runs your agent while your computer is off. You make it from an existing site with
[`polis branch`](../../cli/user/command-reference.md#polis-branch), which continues the site at the new address, then put
it live with [`polis branch deploy`](../../cli/user/command-reference.md#polis-branch-deploy). Signing in to it uses a
recovery key that stays on your computer ([how](../../webapp/user/user-manual.md#signing-in-to-your-own-instance-experimental)).
What the instance can sign, and what you keep: [who holds your key](../security/who-holds-your-key.md#on-a-remote-instance-of-your-own).

## Next

- After your first deploy: [host your own site](self-hosting.md), on what to upload, backups, upgrades and a new key.
- Write and manage your site in the app: [the user manual](../../webapp/user/user-manual.md).
- Every command: [the command reference](../../cli/user/command-reference.md).
- Change how it looks: [themes](themes.md).
- Build your own website from a polis site: [your own website](your-own-website.md).
