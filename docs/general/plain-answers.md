# Plain answers

*For* [Writers](../README.md#writing-on-polis) · [Reviewers](../README.md#reviewing-the-security-and-identity-design) — *Kind* [Concept](../README.md#kinds-of-page) — *See also* [concept](roadmap.md) · [reference](security/security-model.md) · [guide](../signet/guides/verify-content.md)

The questions people ask first about polis, answered plainly. Where polis falls short, this
page says so. Each answer links the page that backs it.

## Is this crypto?

No. There is no token, no coin, no blockchain and no wallet, and nothing to buy.

polis signs your posts with an Ed25519 key, the same kind of key SSH uses. The signatures are
ordinary SSH signatures: `ssh-keygen -Y verify` can check one. That is the only cryptography
in publishing, and it does one job: it lets anyone check that a post came from your site and
has not been changed. Direct messages are also encrypted, with NaCl box.

Deeper: [security model, cryptographic foundations](security/security-model.md#1-cryptographic-foundations).

## Who holds my key, and what if I lose my laptop?

It depends on where your site runs.

**On polis.pub, polis.pub holds your key.** It made the key when you signed up, stores it with
your site, and its software signs with it. That is what hosting a polis site means, and it has
a name: custody. Whoever holds the key can sign anything as you, and the result looks exactly
like something you signed. That includes polis.pub, anyone who breaks into its servers, and
anyone with a copy of one of its snapshots. polis.pub publishes what its software signs with your
key, and you can check what was signed in your name with
`polis actor verify --custody yourname.polis.pub --operator polis.polis.pub`. That check makes
custody visible. It does not limit it, and it cannot tell your own acts from polis.pub's: because
polis.pub signs as you, both look the same.

Losing your laptop costs you nothing on polis.pub: you sign in with a link sent to your email.

**On your own machine, you hold your key.** `polis init` makes it on your machine, in
`.polis/keys/`, and it is never published. You are the only holder, as long as no copy leaves
your control. You are also your own backup.

- **Lose the only copy and it is gone.** Nobody can recover it, us included. Everything you
  already published still verifies, but nobody can sign new posts or edits as your site, and
  you cannot rotate to a new key, because rotating needs the old one.
- **If you think someone else has a copy, rotate** with `polis rotate-key`. Your site publishes
  a history of every key it has held, so posts signed before the rotation keep verifying.
- **Rotating does not make the old key useless.** Whoever holds it can still sign something that
  claims to date from before you rotated. And there is no revocation: if a thief rotates before
  you do, the protocol gives you no way to undo it.

**Moving from polis.pub to your own machine** is the only thing that ends custody. Download your
site from the app on polis.pub (*enhance* › *Your data*; the download includes your key). Then, on
a machine you control, continue the site at an address of your own:

```
polis branch export.zip --to https://your.domain
```

It makes a new key on your machine, has the old key sign the handover to it, and writes a site
ready to put at that address, where everything you signed before still verifies. From then on you
sign with a key only you have held. Don't run `polis rotate-key` in the download itself: it still
carries your polis.pub address, so the new key would be recorded for `yourname.polis.pub` while
the site there goes on signing with the old one.

polis.pub still has the old key until your account is deleted, and a snapshot can hold it for up
to 7 days after that. Delete the download once the new site is live: it holds the old key too.

Deeper: [move your site off polis.pub](guides/move-off-polis-pub.md) ·
[`polis branch`](../cli/user/command-reference.md#polis-branch) ·
[who holds your key](security/who-holds-your-key.md) ·
[security model, key custody](security/security-model.md#key-custody) ·
[key history](../signet/spec/key-history.md) ·
[surviving a rotation](../signet/recipes/08-survive-a-key-rotation.md).

## Who can hide what? Spam and moderation

Three parties can each decide one thing. None of them can decide for the others.

**A post's author decides which comments their post shows.** A comment lives on its writer's
own site. It appears under a post only when the post's author blesses it. Blessing changes only
what the author's site shows: an unblessed comment still exists on its writer's site, and anyone
can read it there. The author can bless by hand, or set rules that bless or deny automatically.

**A Discovery Service's operator decides what that service indexes and promotes.** A Discovery
Service is an index sites register with, so they can find each other's comments and follows. Its
operator writes rules that decide which announcements it takes in, and which sites it puts
forward in its directory and network-wide views. A Discovery Service never acts for a site: it
does not apply your rules for you, and it cannot bless a comment.

**polis.pub decides what it promotes, and what it hosts.** It runs today's only Discovery
Service, `ds.polis.pub`, and it hosts sites at `<name>.polis.pub`. It has two separate actions:

- **Muted.** The site stays up at its own address, and polis.pub stops promoting it: it is left
  out of the site directory and the network-wide views, and search engines are asked not to index
  it. This is polis.pub's choice about its own pages, not a verdict on the site.
- **Suspended.** The site is removed from polis.pub's hosting. This is only for illegal content
  or active harm: offering to sell controlled drugs, phishing, malware, child sexual abuse material.
  The owner gets 7 days' notice by email and a download of their site, without the offending
  posts. Removing the offending content within those 7 days calls the suspension off. Phishing,
  malware and child sexual abuse material are removed at once, with no notice period. Child
  sexual abuse material is reported as US law requires, and a site suspended for it gets no
  download at all.

A new site is up at its own address, and listed, from the moment it is made. Nothing is filtered:
the directory lists every site, so some of what it shows is commercial or empty. polis.pub acts on
a site when someone reports it, or when it clearly breaks the terms, and a person makes every
decision. As of launch, no site has been muted or suspended.

polis.pub does not yet publish a list of the sites it has muted or suspended. It will publish one
before it makes its first such decision, so every decision can be checked from outside.

On polis.pub, every link in a site's posts and comments that leaves polis.pub is marked
`rel="nofollow ugc"`, so it passes no search credit to wherever it points. That's the usual rule
for user-generated content, and it applies to every site alike: it takes away the reason to sign up
just to place links, without polis.pub judging any one site. A link to another polis.pub site is
left as written, and so is every link on a site you run yourself. It changes how pages are drawn,
never what you signed.

To report a polis.pub site, write to [abuse@polis.pub](mailto:abuse@polis.pub). To contest a
decision about your own site, write to [appeals@polis.pub](mailto:appeals@polis.pub). A person
reads every appeal and answers within 14 days.

**A site you run yourself, polis.pub cannot take down.** It does not host it. ds.polis.pub can
still stop indexing it or promoting it, and your site keeps working: publishing, following,
verifying and your own pages need no Discovery Service at all.

Deeper: polis.pub's [terms](https://polis.pub/legal/terms#moderation) (*Moderation and suspension*) ·
[policy grammar](reference/policy-grammar.md) (the rules an author or an operator writes) ·
[in defence of "bless"](reference/in-defense-of-bless.md) ·
[what works without a Discovery Service](concepts/without-a-discovery-service.md).

## Who pays, and what happens if it stops?

Vincent DiBartolo runs polis.pub and ds.polis.pub, as an individual, in New York, USA, and pays
for both himself. They cost less than $500 a month to run.

polis.pub is free. There are no ads, and no paid tiers are planned.

If polis.pub stops, its terms promise 90 days' notice, and every owner can download their site
and key in that time to host it themselves. And:

- **A site is plain files.** Its posts are signed markdown, and its pages are HTML. Any static
  host can serve them, and the polis CLI (open source, AGPL-3.0) can keep publishing.
- **You can download your whole site today**, key included, from the app on polis.pub.
- **Your address would change.** A polis.pub site's identity is `<name>.polis.pub`. Your
  posts and their signatures survive a move, but other sites know you by the old address.
- **Conversation would need another Discovery Service.** A comment reaches its post's author
  only through one for now (see the next answer). The Discovery Service's source and API are
  public, but it is not packaged for others to run yet, and no second one runs. That is the biggest gap between polis's
  design and polis today. See the [roadmap](roadmap.md).

Deeper: [what works without a Discovery Service](concepts/without-a-discovery-service.md) ·
[running with no Discovery Service](../cli/user/command-reference.md#running-with-no-discovery-service) ·
polis.pub's [terms](https://polis.pub/legal/terms).

## What needs the Discovery Service?

A Discovery Service is an index that sites register with. It stores metadata about content and
activity, checks signatures, and [witnesses](#can-a-posts-date-be-trusted) events. It does not
gate access to anyone's content, and it does not store the text of posts or comments, private
keys, or direct messages. Everything it stores about a site and its content has already been made
public by the site's author ([what it knows](../ds/what-it-knows.md), table by table).

Everything polis does falls into one of three groups:

- **Works with no Discovery Service:** publishing, rendering and serving your site, following,
  reading the posts of the sites you follow, verifying signatures, rotating your key from the
  command line, your licence, your own comments on your own site, showing the comments you
  blessed on your own posts, your site's own queries, and direct messages.
- **Needs one for now, until comments can travel without one:** a comment reaching its post's
  author, the blessing queue, comment counts and latest comments, and activity and notifications.
  A comment lives on its writer's site, and today the post's author learns of it only from the
  Discovery Service. So only the Discovery Service knows every comment on a post: your blessing
  list holds only what you blessed. Without one, your own posts show the number you blessed and
  other sites' posts show 0, and neither is the full count. And your followers' feeds show your
  posts but not yet your comments.
- **Needs one by nature:** gather's "all of polis" view, the directory of sites, and witnessing.
  They are about the whole network, which no single site can see.

There is one Discovery Service, `ds.polis.pub`, and a site uses exactly one. Several are an
aspiration with no design yet. Two things come first: people wanting it, and the Discovery
Service's source being open. The source is open now; the first is not true yet.

Deeper: [what works without a Discovery Service](concepts/without-a-discovery-service.md) ·
[roadmap](roadmap.md).

## Can I delete a post?

You can take it down. You cannot make every copy disappear.

`polis unpublish` (or Unpublish in the app) removes the post from your site: its file, its page,
its version history and its index entry, and puts its text back in your drafts. It tells the
Discovery Service, with a signed request, which marks the post unpublished and tells the sites
that follow the event stream. A post's blessed comments are orphaned.

What it does not do:

- **A copy someone saved still verifies.** A signature does not expire. Anyone who kept the
  signed file can show it was yours, and key history keeps that true after you rotate.
- **Others may keep copies**: an archive, a screenshot, a site that was offline when you
  unpublished.
- **The Discovery Service keeps its record that it saw the post.** It marks it unpublished; it
  does not forget that it existed.
- **An edit is not a deletion.** When you edit a post, its earlier versions stay public beside
  it, by design, until you unpublish it.

For a comment you wrote on someone else's post, unpublishing sends a signed withdrawal, and
sites that showed it remove their copy when they receive it. That is best effort, as polis.pub's
terms say: treat anything public as possibly permanent.

**To delete your polis.pub account**, write to [privacy@polis.pub](mailto:privacy@polis.pub)
from the address on your account. There is no button for it. Download your site first if you want
to keep anything. What deleting removes, and what it cannot reach, is in polis.pub's
[privacy policy](https://polis.pub/legal/privacy#deletion).

Deeper: [security model, version history](security/security-model.md#what-is-never-served) ·
[deleting your polis.pub account](security/who-holds-your-key.md#deleting-your-polispub-account) ·
polis.pub's [terms](https://polis.pub/legal/terms).

## Can a post's date be trusted?

Not on its own. A post's date is written by its author, inside the signature, so the author
chose it.

A Discovery Service adds an independent date. When a site registers a post, the service signs
a **witness**: a record that it saw those exact bytes at a time the site did not choose. Anyone
can check a witness with the service's published key. A witness proves the post existed by
then. It does not prove the post is true, or that it is the current version. And nothing
requires one: a post with no witness verifies exactly as before.

Deeper: [witnesses](../signet/spec/witness.md) · [proving when](../signet/recipes/09-prove-when.md).

## Do I need to buy a domain?

No. On polis.pub you get `<name>.polis.pub` for free, with your own key and your own signed
site.

Your address is your identity. That matters if you start on polis.pub and want your own domain
later. There are two ways to use one:

- **Move your site to your own domain.** `polis branch` continues it there with a new key that
  only you hold (see *Who holds my key*, above). You take your posts, signatures and the comments
  you wrote with you, and everything you signed before still verifies. Other sites know you by the
  old address, so your followers need to follow the new one. Your old and new sites can each
  publish a signed claim that the other is the same party, and anyone can check the pair.
- **Show your polis.pub site at your own domain.** Your website displays your polis.pub site, and
  your identity stays `<name>.polis.pub`. Once you authorise the website, your site's `did.json`
  names it, and your post pages on polis.pub redirect to it.

Deeper: [move your site off polis.pub](guides/move-off-polis-pub.md) ·
[your own website, showing your polis site](guides/your-own-website.md) ·
[proving two sites are the same party](../signet/recipes/06-prove-same-party.md).

## Does polis.pub stop AI companies training on my writing?

Only the ones that say who they are. On polis.pub, a listed AI training crawler gets a page
only if your published terms say training is allowed; if you have stated no terms, it is
refused. The check reads the crawler's user-agent string and nothing else. A crawler that lies
about what it is gets through. Only training is enforced, not search.

Wherever your site runs, your terms are also published in the standard places crawlers read:
`robots.txt`, `rsl.xml` and each page's headers. Following them is up to the crawler.

Deeper: [licence](../signet/spec/license.md).
