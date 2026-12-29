# Roadmap: what polis doesn't do

*For* [Writers](../README.md#writing-on-polis) · [Developers](../README.md#building-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Concept](../README.md#kinds-of-page) — *See also* [concept](plain-answers.md) · [reference](security/security-model.md#9-known-limitations) · no recipe yet

*Last reviewed: 2026-12-29. The maintainer reviews this page before every release.*

This page lists what polis does not do, sorted by why. "Not yet" and "never" are different
answers, so they are kept apart. Each gap says what you can do today instead. There are no
dates here, and nothing is listed as coming unless we mean to build it.

For the security design's own limits, see the [security model](security/security-model.md#9-known-limitations).
For known flaws in published signatures, see [known integrity issues](security/known-issues.md).
For where polis is headed in the long run, see [the vision](vision.md#the-roadmap).

Several gaps below are about the Discovery Service. [What works without a Discovery
Service](concepts/without-a-discovery-service.md) sorts every feature into three groups: what
**works with no Discovery Service**; what **needs one for now, until comments can travel without
one**; and what **needs one by nature**.

## By design

These are choices, not missing work. We do not plan to change them.

| Gap | What you can do today |
|---|---|
| **Your identity is a domain and a key, not an account.** A site you run yourself has no account at all. On polis.pub you have something like one, so that you can sign in, but your identity is still your site's address and its key. There is no user ID or central registry. | Get a free `<name>.polis.pub` address, or use a domain you own. |
| **A lost key with no copy cannot be recovered**, by anyone. | Keep a backup of `.polis/keys/`. On polis.pub, polis.pub holds your key, so losing your laptop loses nothing ([who holds your key](security/who-holds-your-key.md)). |
| **On a hosted service, the host holds your key.** Whoever holds it can sign anything as you. | Hold your own: download your site with its key, run it yourself, and rotate ([who holds your key](security/who-holds-your-key.md#moving-from-hosted-to-your-own-machine)). |
| **No token, coin, blockchain or wallet.** | Nothing to buy. Signatures are ordinary SSH signatures. |
| **Blessing decides only what a post's author shows.** Nothing hides an unblessed comment from anyone else. | An unblessed comment stays on its writer's site, readable there. |
| **A Discovery Service never acts for you.** It doesn't apply your rules or bless a comment. Automatic blessing is done by your own site's agent, Rosie, only with your permission (a grant you can withdraw), and every act she takes is marked. | Your own site applies your rules and makes every blessing, by your hand or by Rosie's. |
| **Some things need a Discovery Service by nature:** gather's "all of polis" view, the directory of sites, and witnessing. They are about the whole network, which no single site can see. | Read the sites you follow directly. A post with no witness still verifies. |
| **polis.pub never runs a site's own scripts.** A polis.pub site can't add JavaScript of its own. | Change how your site looks with its theme's tokens and your own CSS. |
| **Signed formats never change.** A signature made today verifies forever; everything else may change before 1.0. | Rely on signatures; expect `.well-known/polis`, the index, frontmatter and the `/v1` API to change, with notice in the changelog ([stability](../spec/stability.md)). |

## Not there yet

We mean to build these.

| Gap | Our approach | What you can do today |
|---|---|---|
| **No group publishing or group messages.** A site has one key and one author; messages are one to one. | The design is not settled. | Several people can share one site, but they then share its key and their posts can't be told apart. |
| **No self-serve account deletion on polis.pub.** | Delete your account from the owner app. | Email privacy@polis.pub to delete your account; download your site first (*enhance* › *Your data* › *Take it with you* › *Download*) if you want to keep it ([what deleting cannot remove](security/who-holds-your-key.md#deleting-your-polispub-account)). |
| **@ mentions.** A post can't name another site so that its author hears of it. | The design is not settled: a mention could be a tag that names a site, or a mention term in a site's own vocabulary. | Link to the site in your post. |
| **The server on your laptop doesn't yet do everything polis.pub's does.** The owner app is the same, but its API answers only on your machine, and nothing runs while it is stopped: no background actors on a schedule, and nothing signed without you there. | Everything polis.pub does that doesn't need a machine that is always on. | Run a remote instance of your own, which is reachable and runs its actors on a schedule, or use polis.pub. |
| **Passkey sign-in on polis.pub.** | Sign in to polis.pub with a passkey as well as by emailed link. | polis.pub signs you in with an emailed link. A remote instance of your own uses passkeys (experimental). A laptop needs no sign-in. |

## Known limitations, addressed as needed

We track these. They are true today, and we will address them when they start to matter.

| Gap | What you can do today |
|---|---|
| **There is one Discovery Service, and its code is not packaged for others to run yet.** Its [source](https://github.com/polis-sites/discovery-service) is public and its HTTP API is documented. | Run with no Discovery Service (`DISCOVERY_SERVICE_URL=none`), or write one against the [API reference](https://github.com/polis-sites/discovery-service/blob/main/docs/api-reference.md). There is no conformance suite to test it against. |
| **A site uses exactly one Discovery Service.** If there were two, sites on different ones would not see each other's comments or follows. Several Discovery Services are an aspiration with no design yet. Two things come first: people wanting it, and the Discovery Service's source being open. The source is open now; the first is not true yet. | Nothing; only one exists. |
| **polis.pub's hosting service is not open source.** The CLI and the self-hosted server are (AGPL-3.0), and so are the specs (CC-BY-4.0) and the signing packages (Apache-2.0). | Run the self-hosted server, or a remote instance of your own. |
| **A self-hosted server doesn't run what polis.pub runs in the background.** On polis.pub, background actors watch every site: Patrol checks its files every hour (key permissions, a leaked key, a script polis did not ship), Medic repairs what Patrol finds and applies upgrades, Judge verifies its signatures, key history and attestations, and Clerk and Chaplain find and repair any disagreement between the site and the Discovery Service. polis.pub also refuses AI training crawlers your terms don't allow. A self-hosted server does none of this on its own ([actors](concepts/actors.md)). | `polis validate https://your.site` runs the checks Patrol and Judge share, from anywhere. `tailor --apply` makes the upgrades Medic makes on polis.pub ([upgrade a site](../cli/user/upgrade-a-site.md)). Your terms are still stated in `robots.txt`, `rsl.xml` and response headers. |
| **A comment reaches its post's author only through a Discovery Service.** The commenter's site registers it with the Discovery Service, and the author's site learns of it from there. There is no route from one site to the other. | Use ds.polis.pub. With no Discovery Service, a comment is saved on your site and sent nowhere ([without a Discovery Service](concepts/without-a-discovery-service.md)). |
| **No Webmention or Micropub.** A polis site doesn't send or receive Webmentions, and apps can't post to it through Micropub. Both are compatible with polis: its pages already carry the microformats2 they read (`h-entry`, `in-reply-to`, `h-card`). We'll add them if people ask; [open an issue](https://github.com/polis-sites/polis/issues) to say you would use them. | To reply to a page on another site, write a post that links to it. To write from an app, use the owner app, the CLI or the `/v1` API. |
| **No search of what posts say.** Gather's *search all polis* finds people and sites, and posts by a word of their title, because the Discovery Service holds a post's title, never its text. Searching the text needs a search service, and there is not yet enough writing on polis to make one worth building. | Search by title in gather. Public posts are ordinary web pages, so a web search engine finds them too (`site:polis.pub`, or your own domain). |
| **Without a Discovery Service, comments stay on your own site.** Your comment always appears on your own site. Reaching the post's author (the author's site, their blessing queue, comment counts and notifications) needs a Discovery Service. Without one, your followers' feeds show your posts but not yet your comments. | Use ds.polis.pub. Without one, your own posts show the number you blessed and other sites' posts show 0; neither is the full count ([what a count means](concepts/without-a-discovery-service.md#what-a-comment-count-means)). |
| **On polis.pub, the AI crawler block matches user-agent strings only.** A crawler that lies gets through. | Your terms are also in `robots.txt`, `rsl.xml` and response headers, for crawlers that read them. |
| **polis.pub sites share one domain.** Browsers treat every `<name>.polis.pub` as the same site, because polis.pub is not on the Public Suffix List (the list browsers use to tell where one site ends and another begins). The only thing keeping polis.pub sites apart is that no site can publish script. | Use a domain you own for your site. The detail is in the [security model, 8.15](security/security-model.md#815-tenants-share-polispubs-domain). |
| **A self-hosted site's private key lives in the site's folder.** Uploading the whole folder by hand publishes it. | Deploy with git, which leaves it out by the `.gitignore` `polis init` writes, and see [deploying](../cli/user/command-reference.md#deploying-never-upload-polis-or-env); `polis validate https://your.site` fails if your key is served. |
| **Only eight types are signed.** A custom content type is not signed. | Use the built-in types for anything that must verify. |
| **Releases can't yet be rebuilt byte for byte**, and polis.pub can run a version before it is released. | Releases are signed and carry SBOMs; verify with the published release key. |
| **There is no documented way to run your own always-on server** on a machine or VPS of your own: no container image, service file or reverse-proxy guide. The one always-on option documented is a remote instance, today on Vercel and experimental. | Publish to a static host, which needs nothing running ([what a static host can do](guides/self-hosting.md#what-a-static-host-can-do-and-what-needs-a-running-server)), or try a [remote instance](guides/get-started.md#5--a-remote-instance-of-your-own-experimental). |
| **The bash CLI is a maintained subset of the Go CLI.** It may not get every update; the Go CLI leads. | Use the Go CLI. The gaps are listed in [implementation parity](../cli/implementation-parity.md). |
| **polis is a one-person project.** | Pull requests are welcome and applied by hand ([contributing](contributing.md)). |
| **No trusted timestamps beyond a witness.** A post's own date is the author's claim. | Register with a Discovery Service, which witnesses what it sees ([witnesses](../signet/spec/witness.md)). |

## Undecided

We have not decided whether to build these.

| Question | What you can do today |
|---|---|
| **Friends-only posts.** | Send a direct message: it is end-to-end encrypted to its recipient ([DM encryption](security/dm-encryption.md)). |
| **A direct comment path**: whether a comment should reach its post's author without a Discovery Service, and if so how. | Use ds.polis.pub. |
| **Bridging to ActivityPub or AT Protocol.** | Every v5 site publishes an Atom feed (`/feed.xml`) that any feed reader can follow. |
| **Reputation.** polis computes no score. | Sites publish signed attestations about each other; they are claims, and you decide what to make of them. |
| **Key revocation and pre-rotation.** A thief who holds your key and rotates first wins. | Rotate as soon as you suspect a copy (`polis rotate-key`). |
| **Pinning a site's identity key.** A verifier trusts whatever key a domain serves at first contact. | Check a site's key history and its witnesses (`polis validate`). Direct messages already pin a recipient's messages key on first use. |
| **Post-quantum signatures and encryption.** | Nothing yet: signatures are Ed25519 and messages use NaCl box. A new algorithm would be a new signed format, so existing signatures stay Ed25519 and keep verifying. |
| **Themes shared between sites.** | Choose one of the built-in themes, or set your theme's tokens. |
