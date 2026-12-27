# Host your own site

*For* [Hosts](../../README.md#hosting-your-own-site) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [guide](get-started.md) · [concept](../concepts/without-a-discovery-service.md) · [reference](../../cli/user/command-reference.md)

This page is for after your first deploy: you have a polis site in a folder on your computer, and a host serving it.
To get that far, start with [get started](get-started.md), which takes you through GitHub Pages and Vercel. This page
covers what comes next: what to upload, publishing again, backups, upgrades, a new key, and running with no
Discovery Service.

Want your own design at your own domain while polis.pub goes on running your site? That isn't self-hosting:
see [your own website, showing your polis site](your-own-website.md).

## What to upload, and what never to

Your site folder is both what you publish and where your private key lives. A static host serves whatever it is given,
so a deploy that copies the whole folder publishes your key, and anyone who downloads it can sign as you.

**Never upload:**

- **`.polis/`**: your private key (`.polis/keys/id_ed25519`), your messages, your private rules, drafts and logs;
- **`.env`**, and any file starting `.env`: your site's address and local settings.

**Do upload everything else**, including two things that start with a dot and look private but aren't:

- **`.well-known/`**: your site's identity and public key. Without it, nothing can check your posts.
- **every `.versions/` folder**: the history of each post.

And keep **`.nojekyll`** on GitHub Pages: without it GitHub leaves out `.well-known/`.

`polis init` writes a `.gitignore` that keeps `.polis/` and `.env*` out of git, so **git** gets this right on its own:

```bash
git add . && git commit -m "Publish" && git push
```

Never `git add -f` either of them. **Uploading some other way?** Leave the same two out. With rsync to a server of your
own:

```bash
rsync -a --delete --exclude '.polis/' --exclude '.env*' --exclude '.git/' ./ you@example.com:/var/www/example.com/
```

Any other static host works the same way, if it serves `/.well-known/polis` and you can keep `.polis/` and `.env` out
of what it gets.

**Check from outside after every change to how you deploy:**

```bash
polis validate https://example.com
```

It fetches your site as a reader would, and fails `identity.private_files_served` if the host serves your key or any
other private file. If it ever did, fix the deploy first, then [make a new key](#making-a-new-key).

## Publishing again

Each change happens in the folder first, then reaches readers when you upload:

```bash
polis post next.md                                          # a new post: signs it and makes its pages
polis republish content/pub.polis.core/post/20261220/next.md   # after editing a post in place
git add . && git commit -m "Publish: next" && git push      # or your own upload
```

With the app (`polis serve`), write and publish in the browser, then upload the same way. To upload after every
post without thinking about it, add a [hook](../../webapp/user/user-manual.md#hooks).

If pages look out of date, `polis render --force` remakes every page from your signed posts.

## Backups

Your host has a copy of your public site, and git has its history. **Neither has `.polis/`**, and that is the part you
can't make again:

- **your private key** (`.polis/keys/id_ed25519`). Lose it and nothing can sign as your site again, nor hand your site
  over to a new key: changing a key needs the old one to sign the handover.
- **your messages** and their keyring (`.polis/bundles/pub.polis.core/dm/`);
- your private rules, drafts, and the app's settings.

Back up the **whole folder**, `.polis/` and `.env` included, somewhere private: an encrypted disk, or a backup service
that only you can read. Never put the backup where the site is served from.

## Upgrading

**polis itself** is one program you replace. Run the install line again, which checks the new release's signature
first:

```bash
curl -fsSL https://raw.githubusercontent.com/polis-sites/polis/main/scripts/install.sh | bash
polis version
```


**Your site** sometimes needs bringing up to date too, when polis changes how a site is laid out. **Tailor** does that:
it is its own download (`tailor-<system>` on the releases page). In your site folder:

```bash
tailor            # a dry run: says what is due and changes nothing
tailor --apply    # makes the changes, after backing up each file it touches
```

On a site made by a recent polis it says "Site is up to date." Then `polis render --force`, and upload. Every step
Tailor takes, and how to take each one yourself: [upgrade a self-hosted site](../../cli/user/upgrade-a-site.md).

## Making a new key

Make a new key if your key may have been seen by someone else (a deploy that uploaded `.polis/`, a lost laptop).
Moving off polis.pub makes one for you: see [move your site off polis.pub](move-off-polis-pub.md).

```bash
polis rotate-key
```

Then **upload**: the new key is in `.well-known/polis`, and readers check your posts against the copy on your host.
Everything you signed with the old key still verifies, because your site keeps a signed record of every key it has
had ([key history](../../signet/spec/key-history.md)).

Use the command line for this on your own computer: the app's **Rotate** can't finish it when no Discovery Service is
set.

## What your site contacts by default

One thing outside your site is on by default, and one is offered when you register. `polis init` names both:

| What | Default | What it sends or loads | How to turn it off |
|---|---|---|---|
| **The Discovery Service** | `https://ds.polis.pub` | Nothing until you run `polis register`; from then on, publishing sends it your site's address, its public key and a notice of each post, so comments reach you, you get notifications, and the directory can list you | `DISCOVERY_SERVICE_URL=none` in your site's `.env` (or `DISCOVERY_SERVICE_URL` set to another service's URL) |
| **polis.pub's widget** | off on a site `polis init` makes; `polis register` offers to turn it on | Once on, your pages load polis.pub's script for Follow and reply, pinned by an integrity hash | `polis site set widget off` (and `on` to turn it on) |

Until you turn the widget on, your pages load nothing from polis.pub, and visitors have no Follow button or reply box.
`polis register` asks once, at your first registration, because that is when a comment or follow made through the
widget can first reach you: the Discovery Service accepts no reply to a site that isn't registered. A site made
before 0.81.0 keeps the widget on until you turn it off. With the Discovery Service off, your pages carry no widget
either, unless you run `polis site set widget on`. What else a page can ask of other
sites, and how to stop each: [registration and privacy](../security/registration-and-privacy.md).

## Running with no Discovery Service

The Discovery Service is how polis sites find each other: it carries comments to the people they reply to, builds
followers' feeds, and lists sites in the polis directory. A self-hosted site isn't listed until you run
`polis register`, once the site is live at its address.

You can also run with none at all, by putting `DISCOVERY_SERVICE_URL=none` in your site's `.env`. Each command then does
its own work and says what it skipped. Your site still publishes, signs and verifies, and you can still follow others.
What you give up, item by item: [without a Discovery Service](../concepts/without-a-discovery-service.md).

## What a static host can do, and what needs a running server

A static host (GitHub Pages, Vercel serving files, a web server of your own) serves files. Nothing on it runs.

| | Static host | Needs a running server |
|---|---|---|
| Readers read your posts, pages, feed and terms | ✅ | |
| Anyone checks your signatures | ✅ | |
| Readers see your comments and who you follow | ✅ as pages | as queries they can edit |
| Readers search your site | | ✅ |
| Others follow you; you follow them | ✅ | |
| Comments on your posts reach you | ✅ once you `polis register`; you bless them on your computer, then upload | |
| The app in a browser | on your own computer (`polis serve`) | to use it from anywhere |
| Receiving direct messages | | ✅ delivery is sent to your site's server |
| Rosie deciding comments while your computer is off | | ✅ |
| Your site changing by itself (upkeep, a new post's pages) | | ✅ nothing changes until you upload |
| Agents connected over MCP from anywhere | | ✅ |

polis draws the pages for one or the other, and guesses which unless you say:
`polis site set hosting static` or `polis site set hosting server`
([how it guesses](a-site-file-by-file.md#drawn-for-plain-files-or-for-a-server)). ⚠️ If you run the command line on the
same machine as your own polis server, set `hosting server`, or set `POLIS_MODE` in the site's `.env` as the server has
it: otherwise the command line draws the pages for plain files, and the server draws them again when it next starts.

GitHub Pages and Vercel answer a missing address with the site's `404.html` by themselves. Your own web server may need
to be told to (nginx: `error_page 404 /404.html;`, Apache: `ErrorDocument 404 /404.html`).

polis.pub is a running server, and so is a [remote instance](get-started.md#5--a-remote-instance-of-your-own-experimental)
of your own (experimental). A tour of a real static site, and its limits checked one by one:
[a polis site, file by file](a-site-file-by-file.md).
