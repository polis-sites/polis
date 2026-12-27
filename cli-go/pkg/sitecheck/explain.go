// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import "strings"

// What each check is, why it matters, and where to learn more: the words any
// interface shows beside a result (validate.polis.pub's page, its API, an
// agent, and `polis validate` if it wants them). They live here, beside the
// checks, so a check and its explanation change together;
// TestEveryCheckIsExplained fails on a check with none.
//
// ⚠️ An explanation says what the check IS, never what one result means: the
// result's own detail, reason and findings say that. Keep each line true of
// every outcome.

// DocsBase is where the "learn more" links point: the published docs.
const DocsBase = "https://github.com/polis-sites/polis/blob/main/docs/"

// Link is one place to learn more.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Explanation is what one check is.
type Explanation struct {
	Title string `json:"title"`
	// What the check looks at.
	What string `json:"what"`
	// Why it matters to someone reading the site.
	Why   string `json:"why"`
	Learn []Link `json:"learn,omitempty"`
}

// FamilyExplanation is what a group of checks is about.
type FamilyExplanation struct {
	Title string `json:"title"`
	About string `json:"about"`
}

func doc(label, path string) Link { return Link{Label: label, URL: DocsBase + path} }

var (
	docSigning     = doc("What a signature covers", "signet/spec/signing-base.md")
	docKeyHistory  = doc("Key history", "signet/spec/key-history.md")
	docStaticHost  = doc("A site, file by file", "general/guides/a-site-file-by-file.md")
	docDID         = doc("did:web", "signet/spec/did-web.md")
	docWitness     = doc("Witnesses", "signet/spec/witness.md")
	docLicense     = doc("Terms of use", "signet/spec/license.md")
	docAttestation = doc("Attestations", "signet/spec/attestation.md")
	docBundles     = doc("Bundles", "general/concepts/bundles.md")
	docTypes       = doc("Content types", "general/concepts/content-types.md")
	docPolicy      = doc("Policy grammar", "general/reference/policy-grammar.md")
	docWhoHolds    = doc("Who holds your key", "general/security/who-holds-your-key.md")
	docSecurity    = doc("Security model", "general/security/security-model.md")
	docDM          = doc("Direct-message encryption", "general/security/dm-encryption.md")
	docAgents      = doc("Agent access", "handbook/agent-access.md")
	docTrust       = doc("Trust, provenance and terms", "paths/trust-provenance-and-terms.md")
)

// Families explains each group of checks.
var Families = map[string]FamilyExplanation{
	FamilyIdentity: {Title: "Identity",
		About: "Who the site is: the public key everything on it is signed with, published at a fixed place, and the record of every key it has held. Anyone can fetch these and check a signature without asking a central server."},
	FamilyBundle: {Title: "Structure",
		About: "How the site's content is organised: the bundles it declares, which name each kind of content, where its signed files live and where its pages are served."},
	FamilyIndex: {Title: "Index",
		About: "The site's public list of everything it has published. Readers, search and other sites use it to find the signed files."},
	FamilyPolicy: {Title: "Policy",
		About: "The site's public rules for what it accepts from others, such as who may comment. Policy governs what comes in; the site's terms of use govern what others may do with its work."},
	FamilyContent: {Title: "Signed content",
		About: "What the site published, each item signed with the site's key: posts, comments, attestations, tags, its follow list, and its terms. A signature lets anyone check who published a file and that it has not changed since."},
	FamilyAgents: {Title: "Agents",
		About: "What software acting for the site's owner did in their name. Every such act carries a mark naming the agent and the grant that allowed it."},
	FamilyDisplay: {Title: "Display website",
		About: "A website that is not a polis site but shows one: the site's owner built it to display their posts their own way. Two halves make it provably theirs: the website names the site, and the site signs a record naming the website. Either alone proves nothing."},
}

// Explanations explains each check, by check ID.
var Explanations = map[string]Explanation{
	"display.confirmation": {Title: "The website names the site",
		What:  "That the website has a file saying which polis site it shows, at the address where such files are kept, and that the file can be read.",
		Why:   "This is the website’s half of the arrangement. It proves nothing alone, because anyone can name any site.",
		Learn: []Link{docAttestation}},
	"display.authorised": {Title: "The site names the website",
		What:  "That the polis site has signed a record naming this website, that the signature is good, and that the record hasn’t been withdrawn.",
		Why:   "This is the half that counts. Only the site’s owner can sign it, so it proves the website is one they allowed.",
		Learn: []Link{docAttestation, docKeyHistory}},
	"display.posts": {Title: "Posts at their addresses",
		What:  "That the site’s newest posts open at their addresses on the website.",
		Why:   "polis.pub sends readers to those addresses. A post that isn’t there leaves them at a missing page.",
		Learn: []Link{docAttestation}},
	"bundle.hosting": {Title: "Made for the web host it’s on",
		What:  "Whether the site’s pages were made for the kind of host they’re on: a polis server, which can answer questions about the site, or a plain web host, which only hands out files.",
		Why:   "polis has to guess which it will be unless the owner says. A wrong guess leaves menu links that lead nowhere, or a menu that shows less than it could.",
		Learn: []Link{docStaticHost}},
	"bundle.capabilities": {Title: "What the site says it can do",
		What:  "Whether the note the site publishes about what it can answer (at /api/capabilities) matches what it does when asked.",
		Why:   "Other software reads that note before deciding how to talk to the site.",
		Learn: []Link{docStaticHost}},
	"identity.well_known": {Title: "The site’s identity file",
		What:  "That the site publishes its identity file (at /.well-known/polis), and that the file can be read and has a public key in it.",
		Why:   "This is where anyone finds the key that checks the site’s signatures. Without it, nothing on the site can be checked.",
		Learn: []Link{docWhoHolds, docSigning}},
	"identity.did_document": {Title: "The same key, in the standard format",
		What:  "That the site’s second identity file, did.json, names the same key as the first. It’s written in a web standard other software can read (did:web).",
		Why:   "If the two disagreed, different software would trust different keys.",
		Learn: []Link{docDID}},
	"identity.key_history": {Title: "Every key it has used",
		What:  "That the site’s record of its keys holds together: each change of key is signed by the key before it.",
		Why:   "When a site changes its key, this record is how its older posts can still be checked, without asking anyone else.",
		Learn: []Link{docKeyHistory}},
	"identity.key_history_head": {Title: "One current key",
		What:  "That the newest key in the record, the published key and the one in did.json are all the same.",
		Why:   "If they disagreed, nobody could tell which key the site signs with now.",
		Learn: []Link{docKeyHistory, docDID}},
	"identity.key_history_witness": {Title: "An outside record of its keys",
		What:  "Whether the record kept by the discovery service (which helps polis sites find each other) lists the same keys in the same order, and whether its confirmations of key changes are genuine.",
		Why:   "A site could quietly leave a key out of its own record, or change a date. A second record, kept by someone else, would show it.",
		Learn: []Link{docKeyHistory, docWitness}},
	"identity.messages_key": {Title: "Its key for private messages",
		What:  "That the key other sites use to send this one private messages is signed by the site.",
		Why:   "Otherwise someone in the middle could swap in a key of their own and read the messages.",
		Learn: []Link{docDM}},
	"identity.key_files": {Title: "Its private key is there",
		What:  "That the site’s private key is on the machine the site runs on.",
		Why:   "Only someone with the site’s files can check this. A private key is never published.",
		Learn: []Link{docWhoHolds}},
	"identity.key_perms": {Title: "Only the owner can read the private key",
		What:  "That the file holding the private key can’t be opened by other users of the same machine.",
		Why:   "Anyone who can read the key can sign as the site. This can’t be seen from outside.",
		Learn: []Link{docWhoHolds}},
	"identity.key_match": {Title: "The private and public keys are a pair",
		What:  "That the private key on the machine belongs with the public key the site publishes.",
		Why:   "If they didn’t match, everything the site signed from now on would fail. Only the owner can check it.",
		Learn: []Link{docWhoHolds}},
	"identity.private_files_served": {Title: "Private files stay private",
		What:  "Asks the site for each file it should never hand out (its private key, settings, logs and so on) and checks that none comes back.",
		Why:   "A site that hands out its private key lets anyone sign in its name. Only a request from outside can show this.",
		Learn: []Link{docSecurity}},
	"bundle.declared": {Title: "Its content is where it says",
		What:  "That each collection of content the site lists is at the address it gives.",
		Why:   "Readers and other sites follow those addresses. One that leads nowhere hides what the site published.",
		Learn: []Link{docBundles}},
	"bundle.json": {Title: "Its guide to its content",
		What:  "That the file describing what kinds of things the site publishes, and where each is kept, can be read and is complete.",
		Why:   "Other software uses it to find its way around the site.",
		Learn: []Link{docBundles, docTypes}},
	"bundle.registry": {Title: "Its private settings for themes and layout",
		What:  "That the site’s own note of its theme, layout and installed parts is sound.",
		Why:   "It’s never published, so only the owner can check it.",
		Learn: []Link{docBundles}},
	"index.consistency": {Title: "Its list matches what’s there",
		What:  "That everything on the site’s list of what it has published is there, and is the version the list says.",
		Why:   "Readers and search rely on the list. Missing or changed items would mislead them.",
		Learn: []Link{docTypes}},
	"policy.syntax": {Title: "Its rules can be read",
		What:  "That each public rule for what the site accepts, such as who may comment, is written in a way polis understands.",
		Why:   "A rule that can’t be read is ignored, so the site wouldn’t do what its owner meant.",
		Learn: []Link{docPolicy}},
	"content.posts": {Title: "Its posts",
		What:  "That each post is signed with the site’s key, or one it used before.",
		Why:   "A good signature shows this site published the post and nobody has changed it since.",
		Learn: []Link{docSigning}},
	"content.comments": {Title: "Its comments",
		What:  "That each comment this site wrote is signed with its key.",
		Why:   "A comment is kept on its writer’s own site and signed there, so anyone can confirm who wrote it, wherever it’s shown.",
		Learn: []Link{docSigning}},
	"content.attestations": {Title: "Its signed statements",
		What:  "That each statement the site has made, about itself or someone else, has a good signature.",
		Why:   "The signature is what shows the site really said it.",
		Learn: []Link{docAttestation}},
	"content.tags": {Title: "Its tags",
		What:  "That each tag the site has put on a post, its own or someone else’s, has a good signature.",
		Why:   "It shows the site itself applied the tag.",
		Learn: []Link{docSigning}},
	"content.witnesses": {Title: "Outside records of what it published",
		What:  "Whether an outside service recorded the site’s posts and comments as they appeared, and whether those records are genuine.",
		Why:   "They’re independent evidence of what was published and when. Having none isn’t a fault. Having a false one is.",
		Learn: []Link{docWitness}},
	"content.following": {Title: "Its follow list",
		What:  "That the list of sites it follows matches its signature, if it has one.",
		Why:   "The list is public. A signature shows the site itself published it.",
		Learn: []Link{docSigning}},
	"content.blessed": {Title: "The comments it chose to show",
		What:  "That the list of comments the site has chosen to show under its posts matches its signature, if it has one.",
		Why:   "The site decides which comments appear. The signed list is its word on it.",
		Learn: []Link{docSigning}},
	"content.license": {Title: "Its terms of use",
		What:  "That the terms the site states for how others may use its work are unchanged and signed with its key.",
		Why:   "Signed terms are the author’s own statement of what others may do with their work, such as train AI on it.",
		Learn: []Link{docLicense, docTrust}},
	"content.license_robots": {Title: "Instructions to crawlers",
		What:  "That the site’s robots.txt says the same as its signed terms.",
		Why:   "Search engines and AI crawlers read robots.txt, not the signed terms, so the two mustn’t disagree.",
		Learn: []Link{docLicense}},
	"content.license_rsl": {Title: "Its terms, for machines",
		What:  "That the copy of the site’s terms written for software (rsl.xml) is exactly what its signed terms produce.",
		Why:   "It’s how software reads the terms, so it has to say what the author signed.",
		Learn: []Link{docLicense}},
	"agents.acts": {Title: "What its AI agents did",
		What:  "That everything an agent wrote in the owner’s name is marked as an agent’s, and was something the owner had allowed.",
		Why:   "The record is private, so only the owner can check it.",
		Learn: []Link{docAgents}},

	// One item, checked at its own address.
	"content.artifact": {Title: "The signature",
		What:  "That the signature on this item was made with the key its site publishes, or one the site’s record shows it held at the time.",
		Why:   "A good signature shows who published it. Change one character and it no longer matches.",
		Learn: []Link{docSigning, docKeyHistory}},
	"content.hash": {Title: "The fingerprint",
		What:  "That the content matches the fingerprint (a short code worked out from every character) recorded for this version.",
		Why:   "If even one character changes, the fingerprint no longer matches.",
		Learn: []Link{docSigning}},
	"content.witness": {Title: "An outside record of it",
		What:  "Whether an outside service recorded this exact version, and whether that record is genuine.",
		Why:   "It’s independent evidence that this was published, and when. Having none isn’t a fault. Having a false one is.",
		Learn: []Link{docWitness}},
}

// ArtifactChecks are the checks an artifact run (one item at its own address)
// can emit. Site runs are declared in formParity.
var ArtifactChecks = []string{"content.artifact", "content.hash", "content.witness"}

// DisplayChecks are a display website's checks (pkg/displaycheck), run when an
// address has no .well-known/polis but serves /.well-known/polis-projection.
var DisplayChecks = []string{"display.confirmation", "display.authorised", "display.posts"}

// Why a check was not checked: the cause, in plain words. A not-applicable
// check carries its own exact reason; the cause groups those reasons so a
// reader learns once why five checks did not run, rather than five times.
const (
	// CauseOwnerOnly: the check needs files a site never serves.
	CauseOwnerOnly = "owner_only"
	// CauseItemLevel: a site-level run leaves each item to its own address.
	CauseItemLevel = "item_level"
	// CauseMissing: what the check looks at is not published, or something it
	// depends on could not be read.
	CauseMissing = "missing"
)

// CauseExplanation is what a cause means.
type CauseExplanation struct {
	Title string `json:"title"`
	About string `json:"about"`
}

// Causes explains each cause.
var Causes = map[string]CauseExplanation{
	CauseOwnerOnly: {Title: "Needs the site's own files",
		About: "A site never serves its private files (its signing key, private rules, settings and logs) over the web, so no check from outside can see them. The site's owner can run these checks with polis validate in the site's directory, or by asking their agent (site_validate)."},
	CauseItemLevel: {Title: "Checked at each item's own address",
		About: "A whole-site check looks at the site itself, not at every post, comment, attestation and tag on it, which can number in the thousands. Check one by giving its address, or run polis validate on the site to check them all."},
	CauseMissing: {Title: "Nothing to check, or something it needed was missing",
		About: "The site does not publish what this check looks at, or something the check depends on could not be read. The detail says which. Some of these are normal: most sites publish no did.json, for example."},
}

// siteLevelMarker is in every reason a site-only run gives for a skipped check.
const siteLevelMarker = "a site-level check does not"

// CauseOf is the cause of a not-applicable check, or "" for a check that ran.
func CauseOf(c Check) string {
	if c.Outcome != OutcomeNotApplicable {
		return ""
	}
	switch {
	case strings.HasPrefix(c.Reason, notServedOverHTTP):
		return CauseOwnerOnly
	case strings.Contains(c.Reason, siteLevelMarker):
		return CauseItemLevel
	}
	return CauseMissing
}
