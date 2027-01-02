# The polis app

*For* [Writers](../../README.md#writing-on-polis) — *Kind* [Guide](../../README.md#kinds-of-page) — *Component* [Webapp](../README.md) — *See also* [guide](../../general/guides/get-started.md) · [guide](connect-your-ai.md) · [concept](../../general/security/who-holds-your-key.md)

The polis app is where you write and look after your site in a browser. It is at `/_/` on your site, the same app
everywhere: on polis.pub (`https://<handle>.polis.pub/_/`), and on your own computer when you run `polis serve`.
Haven't got a site yet? Start with [get started](../../general/guides/get-started.md). If you'd rather use the command
line, everything here can also be done with [the polis CLI](../../cli/user/command-reference.md).

## Contents

- [Opening the app](#opening-the-app): on polis.pub, on your computer, on a remote instance
- [Finding your way](#finding-your-way)
- [write](#write): posts, edits, drafts, and the comments waiting on your posts
- [gather](#gather): reading, following and replying
- [message](#message): private conversations
- [enhance](#enhance): your settings, group by group
- [Your feed](#your-feed), [your key](#your-key), [taking it with you](#taking-it-with-you) and [being found](#being-found)
- On your own computer: [publishing](#publishing-a-site-from-your-computer), [hooks](#hooks), [security](#security),
  [file structure](#file-structure)
- [Troubleshooting](#troubleshooting)

## Opening the app

### On polis.pub

**Making a site.** On [polis.pub](https://polis.pub), under **Host it for me**, pick a handle and give your email address.
polis.pub sends a **Welcome to polis** email: type its six-digit code into the page, or click **Create my site** in it.
That confirms your email, makes your site at `https://<handle>.polis.pub` and opens its app with help out. Your site
follows `discover.polis.pub` so you have something to read from the start.

Until you do one of them, your site is unconfirmed. After 7 days you get a reminder; after 14 days the site is archived. It is
kept, not deleted, and can be recovered.

**Signing in.** Choose **sign in** on polis.pub and give your email address. You get a **Sign in to polis** email: click
its link, or, if it shows a six-digit code, type the code where you're signing in. The link lasts 15 minutes and works
once. There is no password. If you didn't ask for the email, ignore it: nothing happens.

To change your email address, or sign out of every browser at once, go to *enhance* › *You*.

### On your own computer

Make the site first, with `polis init` in an empty folder ([get started](../../general/guides/get-started.md#2--on-this-computer-only)
shows the whole thing). Then, in that folder:

```bash
polis serve
```

It prints your site's address and a one-time link to the app, and opens the link in your browser. The link works once,
in one browser. To open the app somewhere else, stop `polis serve` and start it again for a new link.
`--port 8765` keeps the same port each time; without it a free one is picked. `polis-server` is the same server without
the other commands.

There's no account and no sign-in: the app works on the files in that folder, and your key never leaves your computer.
Run `polis init` first: `polis serve` in a folder with no site opens an empty app, and says so where you started it.

### Signing In to Your Own Instance (experimental)

⚠️ **Experimental.** This applies only to a **remote** instance: your own polis server on a host such as Vercel,
made with `polis branch` and `polis branch deploy`. A laptop needs no sign-in, and polis.pub uses email (above).

- **The first time**, the setup screen shows a challenge. Save its **Copy message only** text, sign it on your own
  computer with the recovery key `polis branch` made (`polis recover sign --domain <your site> --challenge challenge.txt`), and paste
  the signature back. Then add a **passkey** (your device's fingerprint, face or PIN), which is how you sign in
  from then on.
- **Lost every passkey?** The same recovery-key signature signs you in again.
- ⛔ **Keep the recovery key off the server.** It proves the instance is yours; anyone holding it can claim it.

## Finding your way

The app has four sections, each an icon at the top right: **gather** (what others write), **write** (what you write),
**message** (private conversations) and **enhance** (your settings). The **?** beside them explains the section you're
in.

Each section is one box at the top of the page, with a column of cards under it. The box holds:

- **+**, which starts something new in that section: a post in *write*, a conversation in *message*;
- filters, such as *posts* and *comments*: pick one to see only that kind, or none to see everything;
- the section's name.

Click a card to read it in full, and click again to fold it. **Esc** steps back out of whatever you opened.
Top left, **view my site »** opens your public site as readers see it. At the bottom, **invite** gives you your follow
link to share (on polis.pub it can also email up to three invitations a day), and **faq** opens kay, your guide to polis.

Each section has its own address, so you can bookmark it: `/_/gather`, `/_/write`, `/_/message`, `/_/enhance`.

## write

Everything you've written: your posts, and your comments on other people's.

### Writing a post

1. In *write*, press **+**. The editor opens in place, with buttons for headings, bold, italic, code, links and lists,
   and **md** to type markdown directly. **×** (or **Esc**) closes it.
2. Write. The first line becomes the title.
3. Press **Publish**. polis signs the post with your key and publishes it: "Published, signed with your key."

A post's address is made from the date and its title, like `/posts/20261220/first-walk.html`. To choose another, fill
in **Address** in the editor, for example `/writing/my-post`.

While you write a new post, the app saves it as a draft as you type. ⚠️ The app can't open a draft again yet: drafts
are kept in `.polis/bundles/pub.polis.core/posts/drafts/` in your site.

### Changing or taking down a post

Press **edit** on the post. Change it and press **Republish**: it is signed again with your key, so readers can still tell
it's yours, and its earlier versions are kept.

To take it down, press **unpublish** in the same editor. The post leaves your site and polis, and its text goes to your
drafts (above). Only posts can be unpublished.

### Comments on your posts

Someone who comments on your post publishes the comment on **their own** site. It appears beside your post only once
you **bless** it: a blessing is your signed yes, this comment belongs beside your writing.

The **waiting** filter in *write* shows the comments waiting for you. On each:

- **Bless** shows it on your site;
- **not here** declines it;
- **unbless** takes back one you blessed before.

To have some comments shown without waiting, use *enhance* › *People* › **Show straight away**: anyone, people you
follow, or no one. Rosie, your helper, applies that choice, so it works only while Rosie is on (*enhance* › *Agents*).

⚠️ Comments reach you through the polis directory, so a site on your own computer or host receives them only once it is
[registered](#being-found). The rules for who may comment are your site's policies ([policies](../../cli/user/policies.md)).

## gather

What's happening around you: posts from people you follow, replies to you, and who followed you, newest first. Nothing
is ranked, boosted or hidden by an algorithm.

The menu at the box's left end chooses what gather shows:

- **latest from my network**: the people you follow, and your own posts and comments among them;
- **latest from all polis**: everything published across polis;
- **manage my network**: who you follow and who follows you, to follow or unfollow, by handle, by latest post or A to Z;
- **search all polis**: people and sites, and posts by a word of their title. Type an address like `maren.polis.pub`
  to go straight to that site.

The **new** filter shows only what arrived since you last looked, and a red dot marks each new card.

**To follow someone**, find them and press **Follow** (or **Follow back**). Their posts then come to gather. Following
is a signed list on your own site, so it goes with you if you move.

**To reply**, open a post's comments by clicking its comment count and write in the box that opens; **focus mode** opens
the full editor. Your reply is published on your own site, signed by you, and shows under the post once its writer
blesses it. **↗** opens the post on its writer's own site.

## message

Private conversations, one card for each person. You can message anyone **you follow who follows you back**; that keeps
strangers out.

Press **+** (**Start a conversation**), pick someone, write, and send. **Ctrl+Enter** (⌘+Enter on a Mac) sends too.
The **unread** filter shows conversations with something new.

**Set a message password** (*enhance* › *People* › **Message password**). Until you do, the server your site runs on
could read your messages. With one, they are locked in your browser before they leave it, and only you and the person
you write to can read them. It needs at least 12 characters, or at least 8 that mix
letters with numbers, capitals or symbols. Setting it gives you a **recovery phrase**: save it, because it's the only way back in if
you forget the password. What the lock protects, and what it doesn't: [direct-message encryption](../../general/security/dm-encryption.md).

⚠️ A site that is only files on a host (GitHub Pages, say) can't receive messages: delivery needs a running server.

## enhance

Your settings, in five groups. Click a card to open it, and again to close it; **search settings** finds one by name.
To go further than the settings, see [make polis your own](../../general/guides/customize-polis.md).

| Group | What's in it |
|---|---|
| **You** | **Name on your posts**; **Avatar** (**Randomise** draws a new one; `polis site set avatar` chooses its colours and pattern); on polis.pub, **Email**; on polis.pub and remote instances, **Signed in here** (sign out; on a remote instance, also sign out everywhere) |
| **Your site** | **Address** (and **Visit**); **About you**, the few lines in markdown a visitor sees when they open your site's mark; **Theme**; **Terms of use**; **Something looks stale?** › **Rebuild**, which remakes every page; and, where your site offers them, **Your own website** and **Webhooks** |
| **People** | **Show straight away** (whose comments appear without waiting, [above](#comments-on-your-posts)); **Message password** |
| **Agents** | **Rosie**; on polis.pub, **Your agent address**; **Tokens**; and each agent you've connected |
| **Your data** | **Your key** (**Copy**, **Rotate**); **The polis directory**; **Take it with you** (**Download**) |

### Site theme

**Theme** › **Change** picks one of the themes polis ships; **Randomise** gives the theme a new look (colours, fonts
and the feel of its cards), and **Revert** goes back to the one before. A theme changes how your
public site looks to everyone, not the app. For more (your own colours and fonts), ask an agent you've connected, or
see [themes](../../general/guides/themes.md).

### Terms of use

**Terms of use** › **Change** says what others may do with your writing: **reserved** (read and quote with a link back,
search allowed, no AI training), **open** (anything, AI training included), or none stated. New terms apply from then
on: posts keep the terms they were published under. What each means, and how to choose: [set your terms](../../signet/guides/set-your-terms.md).

### Rosie and other agents

**Rosie** approves or turns away comments on your posts by the rules you've set, and nothing else. Her row says
whether she's on. On polis.pub she is offered by polis.pub, which says so beside her name and may have switched her on
for you; on your own computer she starts off. You can switch her on or off at any time, and everything she does is marked as hers.

**Your agent address** (polis.pub) is what you give Claude, ChatGPT, Cursor or another app that speaks MCP, so it can
work on your site under the permissions you tick. **Tokens** are for a script or an app that can't open that window.
Every agent you connect is listed here, with what it has done, and you can disconnect it at any time. All of it:
[connect your AI](connect-your-ai.md). Who else can act as you, and why: [who holds your key](../../general/security/who-holds-your-key.md).

### Your own website

If you build a website of your own that shows your posts its own way, **Your own website** › **Add a website** records
that it is yours: it names your site, and your site signs that it's yours. **Webhooks** tell it when you post, each one
signed. How to build one: [your own website](../../api/developer/reference.md#your-own-website-projections) and
[webhooks](../../api/developer/reference.md#webhooks).

## Your feed

Your site has a feed, so anyone can follow it in a feed reader: `https://<your site>/feed.xml` (Atom). Every page names
it, so most readers find it from your site's address alone.

## Your key

Everything you write is signed with your key. *enhance* › *Your data* › **Your key** shows its public half (**Copy**).

**Rotate** replaces it with a new key. Do this if you think someone else may have your key. Moving a site off
polis.pub makes a new key for you ([move your site off polis.pub](../../general/guides/move-off-polis-pub.md)). Everything signed with the old key still verifies, because
your site keeps a signed record of every key it has had.

On your own computer, publish the site afterwards: the new key is in `.well-known/polis`, and readers check your posts
against the copy on your host.

## Taking it with you

*enhance* › *Your data* › **Take it with you** › **Download** gives you a zip of your whole site: posts, comments,
settings and your key.

⛔ **The download holds your private key** (`.polis/keys/id_ed25519`), your settings (`.env`) and more. Anyone with the
file can sign as you. Keep it private, and delete it once you've moved. What to do with it, and how to make the key
yours alone: [moving from hosted to your own machine](../../general/security/who-holds-your-key.md#moving-from-hosted-to-your-own-machine).

## Being found

*enhance* › *Your data* › **The polis directory** says whether your site is listed. Being listed is how other sites find
your posts and comments, and how comments on your posts reach you.

A polis.pub site is listed for you. A site on your own computer or host isn't, until you run `polis register` in its
folder. The app has no button for it. What works without being listed: [without a Discovery Service](../../general/concepts/without-a-discovery-service.md).

## Publishing a site from your computer

When the app runs on your computer, what you publish is in the site's folder. Nobody else sees it until you upload
the folder to a host, leaving `.polis/` and `.env` out. [Get started](../../general/guides/get-started.md) has the first
deploy to GitHub Pages and Vercel; [host your own site](../../general/guides/self-hosting.md) covers what to upload,
backups, upgrades and a new key. To upload after every post without thinking about it, use a [hook](#hooks).

## Hooks

A hook is a script the app runs after something happens, most often to upload your site. Put it in
`.polis/webapp/hooks/` in your site, named for its event, and make it executable (`chmod +x`):

| File | Runs after |
|---|---|
| `post-publish.sh` | a new post is published |
| `post-republish.sh` | a post is changed |
| `post-comment.sh` | a comment is blessed: by you, by Rosie, or one of yours by another writer |

Hooks run only from the app on your own computer (`polis serve`), never from the command line and never on
polis.pub. A hook runs in your site's folder and is stopped after 30 seconds. If it fails, the post is still published,
and the failure is logged. It must be inside your site's folder, a symlink included.

A hook gets these settings, and the same as JSON on its standard input:

| Setting | Example |
|---|---|
| `POLIS_EVENT` | `post-publish` |
| `POLIS_PATH` | `content/pub.polis.core/post/20261220/second-walk.md` |
| `POLIS_TITLE` | `Second walk` (for a comment, what it replies to) |
| `POLIS_VERSION` | `sha256:7e88c695…` |
| `POLIS_TIMESTAMP` | `2026-12-20T22:58:46Z` |
| `POLIS_SITE_DIR` | `.` |
| `POLIS_CONFIG_DIR` | `.polis` |
| `POLIS_COMMIT_MESSAGE` | `Publish: Second walk` (`Update: …` for a change, `Comment blessed: …` for a comment) |

A hook that uploads a git-hosted site:

```bash
#!/bin/sh
git add -A && git commit -q -m "$POLIS_COMMIT_MESSAGE" && git push -q
```

## Security

The app on your computer listens on `localhost` only (`--port` changes the port, and nothing changes the address), and
has no login.

**What the local server trusts.** A request is you, the owner, when it reaches the localhost listener AND presents this
start's secret: the cookie the one-time link set in your browser, or, from a script, the header `X-Polis-Launch-Secret`
holding the contents of `.polis/serve/launch-secret`. Each start makes a new secret, so a link or secret from an earlier
start no longer works. Anything else that reaches the port is not you: another account on the same machine, a dev
container, a forwarded port, or a program that cannot read your files gets your public pages and nothing more. A page
from another site open in your browser is refused as you even if your cookie rides along, and so is a request addressed
to any name but `localhost`, `127.0.0.1` or `[::1]`.

```bash
# A script acting as you on the running server (port as printed):
curl -H "X-Polis-Launch-Secret: $(cat .polis/serve/launch-secret)" http://localhost:8765/v1/site/status
```

⚠️ **What it does not protect against.** A program running under your own account can read the secret file, and it can
read your private key in `.polis/keys/`, which is worth more than any session: that is out of scope, here as for any
local tool. And browsers send `localhost` cookies to every port on `localhost`, so a page another account on the machine
serves on a different port, if you open it in the same browser, would receive your cookie; on a shared machine, don't
open other people's local servers in the browser you use for polis.

The server reads your private key to sign, and never sends it anywhere: only signatures leave. Keep `.polis/` and
`.env` private, and never upload them. The full model: [the security model](../../general/security/security-model.md).

## File structure

A site is one folder. What matters for the app:

- **`.polis/`** is private: your key (`.polis/keys/`), drafts, the app's settings, hooks and logs. Never upload it.
- **`.env`** holds the site's address (`POLIS_BASE_URL`) and local settings. Never upload it either. A setting in your
  shell's environment wins over `.env`.
- **Everything else** is your public site: your signed posts under `content/`, and the pages made from them.

Every file, folder by folder: [the command reference's directory structure](../../cli/user/command-reference.md#directory-structure),
and a real site toured file by file: [a polis site, file by file](../../general/guides/a-site-file-by-file.md).

## Troubleshooting

- **The app says "Open the link polis serve printed".** The link works once, in one browser. Stop `polis serve`
  and start it again for a new one.
- **The app is empty, or says the site isn't set up.** Run `polis init` in the folder first, or start the server
  in the right folder (`--data-dir` points it elsewhere).
- **Nobody's comments arrive.** A site on your own computer or host needs [registering](#being-found). Then check the
  **waiting** filter in *write*.
- **A page looks out of date.** *enhance* › *Your site* › **Something looks stale?** › **Rebuild**. On your own
  computer, publish the site again afterwards.
- **A hook didn't run.** Check it's in `.polis/webapp/hooks/`, named for its event, executable, and that you published
  from the app, not the command line.
- **The polis directory says "Not reachable just now".** The directory didn't answer, or your site has
  `DISCOVERY_SERVICE_URL=none`. Your site still works; see [without a Discovery Service](../../general/concepts/without-a-discovery-service.md).
- **The polis.pub email didn't come.** Look in spam, and ask again after a minute. A link lasts 15 minutes and works
  once.
