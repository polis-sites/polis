# Move your site off polis.pub

*For* [Writers](../../README.md#writing-on-polis) · [Hosts](../../README.md#hosting-your-own-site) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [concept](../security/who-holds-your-key.md) · [reference](../../cli/user/command-reference.md#polis-branch) · [guide](self-hosting.md)

A site on polis.pub can move to an address of your own, with a key only you have held, and everything you signed
before still checks out. This page takes you from the download to the moved site, live and checked.

## Should you?

**Move** if you want to hold your own key: on polis.pub, polis.pub holds it and signs for you
([who holds your key](../security/who-holds-your-key.md)). Moving is the only thing that ends that.

**Stay** if you'd miss what needs a running server: on a static host your site can't receive direct messages, Rosie
can't decide comments while your computer is off, and you write from your own computer rather than any browser
([what a static host can do](self-hosting.md#what-a-static-host-can-do-and-what-needs-a-running-server)). And your
address changes, which costs you something with every reader who knows the old one.

## What comes with you, and what doesn't

**Comes with you:** your posts and the comments you wrote, with their history; the sites you follow and the comments
you've blessed (signed again with the new key); your terms; your About page, theme and settings; your private rules,
drafts and comments waiting for you. Everything signed with the old key still verifies at the new address.

**Doesn't come:**

- **your address.** Your site is `https://your.domain` from now on, and other sites know you by the old one;
- **the address in your followers' follow lists**, which still names the old one. Your followers can find you at the
  new one once you register the new site and announce the move (step 7): the discovery service then records that the
  new site continues the old one;
- **your direct messages** and their key: set messages up again at the new site;
- **your agent connections and tokens**: connect them again;
- **your polis.pub listing** in the polis directory: register the new site.

## Why a new key

The key you download has been held by polis.pub, by polis.pub's snapshots (for up to 7 days), and by the zip you
downloaded. Keeping it would leave all three able to sign as you. So the move makes a new key on your own computer, and
the old one signs a handover to it, which is how readers know the new site is the same writer.

⛔ **Don't run `polis rotate-key` in the download itself.** The download still carries your polis.pub address, so the new
key would be recorded for `yourname.polis.pub`, while the site there goes on signing with the old one. The move below
makes the new key for you, at the new address.

## The move

**1. Download your site.** In the app on polis.pub: *enhance* › *Your data* › **Take it with you** › **Download**.
⛔ The zip holds your private key: keep it private.

**2. Install polis** on your computer ([get started](get-started.md#install-polis)).

**3. Make the moved site**, for the address it will live at:

```bash
polis branch polis-export-yourname.zip --to https://your.domain
```

All of this happens on your computer: nothing is sent anywhere, and your polis.pub site is not changed. It writes a
folder named after the new address (`--out` for another), with a new key, the handover signed by the old one, your
follows and blessings signed again, and every page made for the new address. It checks the result and writes nothing
if the check fails. It ends with lines like these:

```
[i] Appended epoch 1 to public_key_history, signed by the exported key under yourname.polis.pub
[i] Re-signed following.json under the new key
[i] Re-signed blessed.json under the new key
[i] Removed public_key_messages: the DM keyring stays with the origin, so set up DMs again at the new site
[i] polis validate on the new site: 19 passed, 0 failed, 0 warning, 9 not applicable
```

It also makes a recovery key, outside the folder (in `~/.polis/recovery/`). You need it only for a
[remote instance](get-started.md#5--a-remote-instance-of-your-own-experimental); for a static host, keep it or delete it.

**4. Look at it** on your computer, if you like: `polis serve --data-dir <the folder>`.

**5. Put it on your host**, from inside the folder, leaving `.polis/` and `.env` out
([what to upload](self-hosting.md#what-to-upload-and-what-never-to)). The folder's `.gitignore` already keeps them out
of git. On GitHub Pages, keep the empty `.nojekyll` the folder already has: it keeps `.well-known/` in.

**At your own domain.** The site must be served at exactly the address you gave `--to`, at its root: if that was
`https://your.domain`, then `your.domain`, not `www.your.domain`. From inside the folder:

```bash
git init -b main && git add . && git commit -m "Moved from polis.pub"
git ls-files | grep -E '^\.polis/|^\.env'      # must print nothing: .polis/ holds your new private key
```

then push it to a new GitHub repository of any name.

- **GitHub Pages.** In the repository's *Settings › Pages*, publish from the `main` branch, and enter `your.domain`
  under *Custom domain* (GitHub commits a `CNAME` file for it, so `git pull` before your next push). At your domain's
  DNS provider, point the name at GitHub: for a subdomain such as `blog.your.domain`, a `CNAME` record to
  `YOUR-NAME.github.io`; for the domain itself, `A` records to `185.199.108.153`, `185.199.109.153`, `185.199.110.153`
  and `185.199.111.153`. When the certificate is ready, tick *Enforce HTTPS*.
- **Vercel.** Import the repository as in [get started, Vercel](get-started.md#4--on-vercel-as-a-static-site) (preset
  **Other**, no build command, the root as output). In the project's *Settings › Domains*, add `your.domain`, and set the
  DNS record Vercel shows for it at your domain's DNS provider.

DNS can take a while to reach everyone; step 6 passes once `https://your.domain/.well-known/polis` answers 200.

**6. Check it from outside:**

```bash
polis validate https://your.domain
```

It should say `0 failed`, and list your old posts and comments as "verified against a RETIRED key": the old key, which
the site's key history says was current when they were signed.

**7. Be found again** (optional): `polis register` lists the new site in the polis directory, so comments reach you.
Then `polis branch announce` records the move: the discovery service checks the handover against the key it saw
`yourname.polis.pub` holding, and publishes that the new site continues the old one, so people who follow
`yourname.polis.pub` can find you at the new address. It changes nobody's follow list: following the new address is
still theirs to do.

**8. Delete the download** and any copy of it. It still holds the old key.

## What stays at yourname.polis.pub

Your polis.pub site is unchanged. It stays up under the old key, which polis.pub still holds, until you delete the
account: both sites are valid, and separate from now on. To point readers on, write a last post there saying where you
went. To delete the account, and what deleting can't remove:
[deleting your polis.pub account](../security/who-holds-your-key.md#deleting-your-polispub-account).

## Later

The new key is yours alone. If you ever think someone else has a copy (an upload that included `.polis/`, a lost
laptop), make another with `polis rotate-key` in the site's folder and upload again
([making a new key](self-hosting.md#making-a-new-key)). Everything signed before still verifies. A key that leaked can
still sign things that claim to be older than the rotation, so rotate as soon as you know.
