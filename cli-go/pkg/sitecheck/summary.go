// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// A report in plain words: an answer in one sentence, then the few statements
// that make it true, each naming the checks behind it. validate.polis.pub draws
// it, and any other reader of a report may. It lives here, beside the checks and
// their explanations, so a new check cannot be added without a place in it
// (TestEveryCheckBelongsToAStatement).
//
// ⛔ Three rules. A site's answer says what was not checked, and never that
// everything passed. An unsigned file is never called signed (Check.Absent).
// A statement claims only what the checks under it found in THIS report.

// The answers a summary or a statement can give.
const (
	AnswerGood    = "good"
	AnswerWarning = "warning"
	AnswerProblem = "problem"
	// AnswerNone: nothing was settled either way.
	AnswerNone = "none"
)

// Summary is a report in plain words.
type Summary struct {
	Answer   string    `json:"answer"`
	Headline string    `json:"headline"`
	Text     string    `json:"text"`
	Sections []Section `json:"sections"`
}

// Section is a titled group of statements.
type Section struct {
	Title      string      `json:"title"`
	Statements []Statement `json:"statements"`
}

// Statement is one plain sentence about what was checked.
type Statement struct {
	Answer string `json:"answer"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	// Fix is what the owner can do about a problem, with who it is for ("If
	// this is your site:").
	FixFor string `json:"fix_for,omitempty"`
	Fix    string `json:"fix,omitempty"`
	// Checks are the checks behind the statement, as positions in the report's
	// checks (a display website's report can hold one check more than once).
	Checks []int `json:"checks,omitempty"`
	// Address is a site this statement is about, to check on its own.
	Address string `json:"address,omitempty"`
}

// DisplayNote is what a caller found about the website an address is on: that
// it shows a polis site, and whether that site's author allowed it.
type DisplayNote struct {
	Authorised bool
	Sites      []string
	Problem    string
}

// runFacts are what a run learned that no check's outcome says.
type runFacts struct {
	notAPolisSite bool   // the identity address answers with a web page
	notAnItem     bool   // the file is not a signed item of any kind
	noKey         bool   // the site's key could not be read
	retiredKey    bool   // the signature was made with a key since replaced
	witnessedAt   string // the earliest verified outside record of the item
	exposed       int    // private names the site served
	exposedKey    bool   // one of them holds a private key
}

// The statements a site's checks are gathered under.
const (
	groupKey     = "key"
	groupSigned  = "signed"
	groupPrivate = "private"
	groupCrawl   = "crawl"
	groupWorks   = "works"
	groupItems   = "items"
	groupItem    = "item"
	groupDisplay = "display"
)

var siteGroups = []string{groupKey, groupSigned, groupPrivate, groupCrawl, groupWorks, groupItems}

var checkGroups = map[string]string{
	"identity.well_known":          groupKey,
	"identity.key_history":         groupKey,
	"identity.key_history_head":    groupKey,
	"identity.key_history_witness": groupKey,
	"identity.did_document":        groupKey,
	"identity.messages_key":        groupKey,
	"identity.key_files":           groupKey,
	"identity.key_match":           groupKey,
	"identity.key_perms":           groupKey,

	"content.following": groupSigned,
	"content.blessed":   groupSigned,
	"content.license":   groupSigned,

	"identity.private_files_served": groupPrivate,

	"content.license_robots": groupCrawl,
	"content.license_rsl":    groupCrawl,

	"bundle.declared":     groupWorks,
	"bundle.json":         groupWorks,
	"bundle.registry":     groupWorks,
	"bundle.hosting":      groupWorks,
	"bundle.capabilities": groupWorks,
	"policy.syntax":       groupWorks,
	"index.consistency":   groupWorks,
	"agents.acts":         groupWorks,

	"content.posts":        groupItems,
	"content.comments":     groupItems,
	"content.attestations": groupItems,
	"content.tags":         groupItems,
	"content.witnesses":    groupItems,

	"content.artifact": groupItem,
	"content.hash":     groupItem,
	"content.witness":  groupItem,

	"display.confirmation": groupDisplay,
	"display.authorised":   groupDisplay,
	"display.posts":        groupDisplay,
}

// words are a problem (or a warning) said plainly, by check.
type words struct{ title, text, fix string }

var problemWords = map[string]words{
	"identity.well_known": {"Its signing key can’t be read",
		"The file that should hold the site’s public key is broken, or has no key in it. Without the key, nothing the site signed can be checked.",
		"run polis validate in the site’s folder. It says what is wrong with the file."},
	"identity.key_history": {"Its record of its keys is broken",
		"The site keeps a signed record of every key it has used. This one doesn’t hold together, so a signature made with an older key can’t be relied on.",
		"don’t rebuild the record by hand, because its old signatures can’t be made again. Restore .well-known/polis from a backup."},
	"identity.key_history_head": {"It names more than one current key",
		"The site’s files disagree about which key it signs with now, so a reader can’t tell which one to trust.", ""},
	"identity.key_history_witness": {"Its record of its keys doesn’t match the outside one",
		"Either an outside record of this site’s keys disagrees with what the site publishes, or a confirmation it shows doesn’t check out. A key may have been left out, or a date changed.", ""},
	"identity.did_document": {"Its two identity files disagree",
		"The site publishes its key in two places, and the second is broken or out of date. Software that reads that one could trust the wrong key.", ""},
	"identity.messages_key": {"Its key for private messages can’t be trusted",
		"The key other sites use to send it private messages isn’t signed by the site. Someone could have swapped it to read them.", ""},
	"bundle.declared": {"Some of its content isn’t where it says",
		"The site says where it keeps what it publishes, and at least one of those places is empty.", ""},
	"bundle.json": {"Its guide to its own content is broken",
		"The file that says what kinds of things the site publishes, and where, can’t be used as it is.", ""},
	"index.consistency": {"Its list of what it published is wrong",
		"Some entries can’t be read, or don’t match what the site has. Readers and other sites use the list to find things.", ""},
	"policy.syntax": {"Some of its rules can’t be read",
		"A rule that can’t be read is ignored, so the site may not be doing what its owner meant.",
		"the rules are in policies/rules.jsonl, and the check below names the line."},
	"content.following": {"Its follow list doesn’t check out",
		"It can’t be read, or it doesn’t match its signature, which means it was changed after signing.", ""},
	"content.blessed": {"The comments it chose to show don’t check out",
		"The list can’t be read, or it doesn’t match its signature, which means it was changed after signing.", ""},
	"content.license": {"Its terms of use don’t check out",
		"They’re missing, can’t be read, or don’t match their signature. Don’t rely on what they say.",
		"state your terms again from your site, which signs them as they now stand."},
	"content.posts": {"Some of its posts don’t check out",
		"At least one is missing, or isn’t what the site signed.", ""},
	"content.comments": {"Some of its comments don’t check out",
		"At least one is missing, or isn’t what the site signed.", ""},
}

var warningWords = map[string]words{
	"content.license_robots": {"Crawlers are told something its author didn’t sign",
		"The instructions that search engines and AI crawlers get here don’t match the author’s signed terms. A company between the site and its readers can change them, so the site itself may be fine.", ""},
	"content.license_rsl": {"Its terms for machines don’t match the ones it signed",
		"The copy of its terms that crawlers read isn’t the one its signed terms produce.", ""},
	"bundle.hosting": {"Its menu doesn’t suit where it’s published",
		"Its pages were made for a different kind of web host, so the menu may lead nowhere in places, or show less than it could.", ""},
	"bundle.capabilities": {"What it says it can do is out of date",
		"The site publishes a note of what it can answer, and does something else when asked.", ""},
}

// wordsFor is how a check that found something is put. A check with no words of
// its own is named by its explanation.
func wordsFor(c Check) words {
	table := problemWords
	if c.Outcome == OutcomeWarning {
		table = warningWords
	}
	if w, ok := table[c.ID]; ok {
		return w
	}
	name := c.ID
	if e, ok := Explanations[c.ID]; ok {
		name = e.Title
	}
	return words{title: "Something to look at: " + lowerFirst(name), text: "The check below says what it found."}
}

// Summarise puts a report into plain words. display is what the caller found
// about the website the address is on; nil when it shows no polis site.
func Summarise(r *Report, display *DisplayNote) *Summary {
	if r == nil {
		return nil
	}
	s := &summariser{r: r, host: hostName(r.Target)}
	var out *Summary
	switch {
	case r.FatalError != "" || r.facts.notAPolisSite:
		out = s.notFound()
	case s.hasDisplayChecks():
		return s.displaySite()
	case r.Scope == ScopeArtifact:
		if display != nil && (r.facts.noKey || r.facts.notAnItem) {
			return displayPage(s.host, display, s.all())
		}
		out = s.item()
	default:
		out = s.site()
	}
	if display != nil {
		out.Sections = append([]Section{{Title: "The website it’s on", Statements: []Statement{displayStatement(s.host, display)}}}, out.Sections...)
		if last := &out.Sections[len(out.Sections)-1]; last.Title == cantCheckTitle {
			last.Statements = append(last.Statements, noCopyControl)
		} else {
			out.section(cantCheckTitle, []Statement{noCopyControl})
		}
	}
	return out
}

type summariser struct {
	r    *Report
	host string
}

func (s *summariser) all() []int {
	out := make([]int, len(s.r.Checks))
	for i := range out {
		out[i] = i
	}
	return out
}

func (s *summariser) find(id string) (int, *Check) {
	for i := range s.r.Checks {
		if s.r.Checks[i].ID == id {
			return i, &s.r.Checks[i]
		}
	}
	return -1, nil
}

func (s *summariser) hasDisplayChecks() bool {
	for _, c := range s.r.Checks {
		if c.Family == FamilyDisplay {
			return true
		}
	}
	return false
}

// ---- an address with nothing to check ----

func (s *summariser) notFound() *Summary {
	out := &Summary{Answer: AnswerNone, Sections: []Section{}}
	e := s.r.FatalError
	switch {
	case s.r.Refused:
		out.Headline = "We couldn’t check " + s.host
		out.Text = "Its server isn’t taking requests right now. That says nothing about the site. Try again in a few minutes."
	case s.r.Scope == ScopeArtifact:
		out.Headline = "We couldn’t open that address"
		out.Text = "There’s nothing there, or the site didn’t answer. Check the address for a typo."
	case strings.Contains(e, "which was not followed"):
		out.Headline = "There’s no polis site at " + s.host
		out.Text = "The address leads to a different website. If that’s the one you meant, check it at its own address."
	case s.r.facts.notAPolisSite || strings.Contains(e, "failed with status"):
		out.Headline = "There’s no polis site at " + s.host
		out.Text = "Check the address for a typo. This only works for polis sites, and for websites that show a polis site’s posts."
	default:
		out.Headline = "We couldn’t reach " + s.host
		out.Text = "It didn’t answer. Check the address for a typo, or try again in a moment."
	}
	return out
}

// ---- a site ----

func (s *summariser) site() *Summary {
	r := s.r
	t := r.Totals
	ran, notRun := t.Passed+t.Failed+t.Warning, t.NotApplicable

	var fix, look, good []Statement
	for _, g := range siteGroups {
		var fine []int
		troubled := false
		for i, c := range r.Checks {
			if checkGroup(c.ID) != g {
				continue
			}
			switch c.Outcome {
			case OutcomeFailed:
				fix, troubled = append(fix, s.trouble(i)), true
			case OutcomeWarning:
				look, troubled = append(look, s.trouble(i)), true
			case OutcomePassed:
				fine = append(fine, i)
			}
		}
		if len(fine) > 0 {
			good = append(good, s.goodStatement(g, fine, troubled))
		}
	}

	out := &Summary{}
	posts := "We haven’t checked its posts."
	if r.Listed != nil && r.Listed["post"] == 0 {
		posts = "We haven’t checked what it published."
	}
	if _, c := s.find("content.posts"); c != nil && c.Outcome != OutcomeNotApplicable {
		posts = "" // a run that checked each item says so in its statements
	}
	switch {
	case r.facts.exposedKey:
		out.Answer = AnswerProblem
		out.Headline = "This site is showing a private key"
		out.Text = "Anyone who downloads it may be able to sign posts as " + s.host + ". Until the owner replaces the key, a good signature from this site doesn’t prove much."
	case len(fix) > 0:
		out.Answer = AnswerProblem
		out.Headline = "We found " + counted(len(fix), "problem") + " with this site"
		out.Text = join(fix[0].Text, posts)
		if len(fix) > 1 {
			out.Text = join("They’re listed first below.", posts)
		}
	case len(look) > 0:
		out.Answer = AnswerWarning
		things := "one thing"
		if len(look) > 1 {
			things = counted(len(look), "thing")
		}
		out.Headline = join("The site checks out, with "+things+" to look at.", posts)
		out.Text = fmt.Sprintf("%s passed %d of the %d checks we made on the site itself.", s.host, t.Passed, ran)
	default:
		out.Answer = AnswerGood
		out.Headline = join("The site checks out.", posts)
		out.Text = fmt.Sprintf("%s passed %s we made on the site itself.", s.host, allChecks(ran))
	}
	if len(fix) == 0 && !r.facts.exposedKey {
		if posts != "" {
			if r.Listed != nil && r.Listed["post"] == 0 {
				out.Text += " Each thing it published has its own signature, so to check one, paste its address above."
			} else {
				out.Text += " Each post has its own signature, so to check a post, paste that post’s address above."
			}
		}
		if notRun > 0 {
			out.Text += fmt.Sprintf(" The %s we didn’t make %s listed below.", counted(notRun, "check"), isAre(notRun))
		}
	}

	if len(fix) > 0 {
		out.section("What needs fixing", fix)
	}
	if len(look) > 0 {
		out.section("Worth a look", look)
	}
	if len(fix)+len(look) > 0 {
		out.section("What’s fine", good)
	} else {
		out.section("What we found", good)
	}
	out.section("What this didn’t check", s.notChecked())
	out.section(cantCheckTitle, cantCheck("what’s here"))
	return out
}

// trouble is the statement for one check that found something.
func (s *summariser) trouble(i int) Statement {
	c := s.r.Checks[i]
	answer := AnswerProblem
	if c.Outcome == OutcomeWarning {
		answer = AnswerWarning
	}
	w := wordsFor(c)
	if c.ID == "identity.private_files_served" {
		w = words{"Something private is exposed",
			fmt.Sprintf("We asked for %s that should never be public. %s came back.", counted(c.Examined, "file"), number(s.r.facts.exposed)),
			"stop your server handing it out. If it holds a password, change that too."}
		if s.r.facts.exposedKey {
			w.text = strings.TrimSuffix(w.text, ".") + ", and at least one of them holds a private key."
			if s.r.facts.exposed == 1 {
				w.text = strings.TrimSuffix(w.text, ", and at least one of them holds a private key.") + ", and it holds a private key."
			}
			w.fix = "take the file down first, then change your key. Taking it down isn’t enough, because someone may already have a copy."
		}
	}
	st := Statement{Answer: answer, Title: w.title, Text: w.text, Checks: []int{i}}
	if w.fix != "" {
		st.FixFor, st.Fix = "If this is your site:", w.fix
	}
	return st
}

// goodStatement is what a group's passed checks add up to. rest is true when
// another check of the group found something, so the words claim only the rest.
func (s *summariser) goodStatement(group string, ids []int, rest bool) Statement {
	st := Statement{Answer: AnswerGood, Checks: ids}
	passed := map[string]*Check{}
	for _, i := range ids {
		passed[s.r.Checks[i].ID] = &s.r.Checks[i]
	}
	switch group {
	case groupKey:
		st.Title = "Its signing key is in order"
		history, witness := passed["identity.key_history"], passed["identity.key_history_witness"]
		switch {
		case rest:
			st.Title = "The rest of its key details are in order"
			st.Text = "These checks found nothing wrong."
		case history != nil && witness != nil && witness.Absent == "":
			st.Text = "The site publishes the key it signs with, its record of that key is complete, and an outside record agrees."
		case history != nil:
			st.Text = "The site publishes the key it signs with, and its record of that key holds together. We had no outside record to compare it with."
		default:
			st.Text = "The site publishes the key it signs with. It keeps no record of earlier keys that we could check."
		}
	case groupSigned:
		s.signedStatement(&st, passed)
	case groupPrivate:
		c := s.r.Checks[ids[0]]
		st.Title = "Nothing private is exposed"
		st.Text = fmt.Sprintf("We asked for %s that should never be public, such as its private key. None came back.", counted(c.Examined, "file"))
		if len(c.Findings) > 0 {
			st.Title = "Nothing private is exposed, as far as we could see"
			st.Text = fmt.Sprintf("We asked for files that should never be public, such as its private key. None came back, but its server wouldn’t answer for %d of them.", len(c.Findings))
		}
	case groupCrawl:
		st.Title = "Crawlers are told the same terms you are"
		st.Text = "Its instructions to search engines and AI crawlers match the terms its author signed."
		if rest || len(ids) < 2 {
			st.Title = "One of its files for crawlers matches its terms"
			st.Text = "What it says is what the author signed."
		}
	case groupItems:
		st.Title = "What it published checks out"
		st.Text = "Each item we looked at is what the site signed, or isn’t signed, which is allowed."
	default:
		st.Title = "It’s in working order"
		var parts []string
		if passed["bundle.declared"] != nil && passed["bundle.json"] != nil {
			parts = append(parts, "its content is where it says it is")
		}
		if passed["policy.syntax"] != nil {
			parts = append(parts, "its public rules can be read")
		}
		if rest || len(parts) == 0 {
			parts = []string{"these checks found nothing wrong"}
		}
		if rest {
			st.Title = "The rest is in working order"
		}
		st.Text = upperFirst(list(parts)) + "."
		if len(parts) == 2 {
			st.Text = upperFirst(parts[0]) + ", and " + parts[1] + "."
		}
	}
	return st
}

// signedStatement names what was signed and what was not: an unsigned list is
// allowed, and is never called signed.
func (s *summariser) signedStatement(st *Statement, passed map[string]*Check) {
	var signed, unsigned []string
	for _, x := range []struct{ id, name string }{
		{"content.following", "its follow list"},
		{"content.blessed", "the comments it chose to show"},
		{"content.license", "its terms of use"},
	} {
		c := passed[x.id]
		switch {
		case c == nil:
		case c.Absent == AbsentSignature:
			unsigned = append(unsigned, x.name)
		default:
			signed = append(signed, x.name)
		}
	}
	var text []string
	if len(signed) > 0 {
		st.Title = "What it signed hasn’t been changed"
		text = append(text, upperFirst(list(signed))+" "+isArePlural(signed)+" exactly as signed.")
	}
	if len(unsigned) > 0 {
		line := upperFirst(list(unsigned)) + " " + isntArent(unsigned) + " signed. That’s allowed, but we can’t tell whether anyone has changed "
		if isArePlural(unsigned) == "is" {
			line += "it."
		} else {
			line += "them."
		}
		text = append(text, line)
		if len(signed) == 0 {
			st.Answer = AnswerNone
			st.Title = "Its lists aren’t signed"
			if len(unsigned) == 1 {
				st.Title = upperFirst(unsigned[0]) + " " + isntArent(unsigned) + " signed"
				st.Text = "That’s allowed, but we can’t tell whether anyone has changed " + map[bool]string{true: "it.", false: "them."}[isArePlural(unsigned) == "is"]
				return
			}
		}
	}
	st.Text = strings.Join(text, " ")
}

// notChecked is every check that did not run, by why.
func (s *summariser) notChecked() []Statement {
	byCause := map[string][]int{}
	for i, c := range s.r.Checks {
		if cause := CauseOf(c); cause != "" {
			byCause[cause] = append(byCause[cause], i)
		}
	}
	var out []Statement
	if ids := byCause[CauseItemLevel]; len(ids) > 0 {
		out = append(out, Statement{Answer: AnswerNone, Title: "Each post and comment", Checks: ids,
			Text: listedWords(s.r.Listed) + "Each has its own signature, which a site check doesn’t look at. To check one, paste its address above."})
	}
	if ids := byCause[CauseMissing]; len(ids) > 0 {
		out = append(out, Statement{Answer: AnswerNone, Title: "What wasn’t there, or couldn’t be read", Checks: ids,
			Text: "Most of these are normal: a site that states no terms of use, for example, has none to check. Open this for the reason in each case."})
	}
	if ids := byCause[CauseOwnerOnly]; len(ids) > 0 {
		out = append(out, Statement{Answer: AnswerNone, Title: "What only the owner can see", Checks: ids,
			Text: "Its private key, private rules and activity log never leave the site, so nobody can check them from outside. The owner can, on their own machine."})
	}
	return out
}

const cantCheckTitle = "What this can’t check"

func cantCheck(what string) []Statement {
	return []Statement{
		{Answer: AnswerNone, Title: "Whether what it says is true", Text: "A signature proves which site published something, not that you should believe it."},
		{Answer: AnswerNone, Title: "Who was at the keyboard", Text: "It shows that the site’s key signed " + what + ", not which person used the key."},
	}
}

// ---- one item ----

// itemNouns are what each kind of item is called on its own.
var itemNouns = map[string]string{
	"post": "post", "comment": "comment", "attestation": "statement", "licence": "statement of terms",
	"tag file": "tag", "follow file": "follow list", "blessing list": "list of comments",
}

func (s *summariser) item() *Summary {
	r := s.r
	noun, signer := "item", s.host
	if r.About != nil {
		if n, ok := itemNouns[r.About.Kind]; ok {
			noun = n
		}
		if h := hostName(r.About.Site); h != "" {
			signer = h
		}
	}
	sigAt, sig := s.find("content.artifact")
	hashAt, hash := s.find("content.hash")
	witAt, wit := s.find("content.witness")
	if sig == nil {
		return s.notFound()
	}
	signed := sig.Outcome == OutcomePassed && sig.Absent == ""
	fix := "make sure the words are still yours, then publish it again from your site. That signs it as it now stands."
	mine := "If this is your " + noun + ":"

	out := &Summary{}
	how := "How we know"
	var sts []Statement
	switch {
	case r.facts.notAnItem:
		return &Summary{Answer: AnswerNone, Headline: "There’s nothing signed at that address",
			Text:     "It isn’t a post, comment or other item polis knows how to check. Paste the address of the post itself, or of the whole site.",
			Sections: []Section{{Title: "What we found", Statements: []Statement{{Answer: AnswerNone, Title: "Not a polis item", Text: "The file there carries none of the details a signed item starts with.", Checks: s.all()}}}}}
	case r.facts.noKey:
		out.Answer = AnswerNone
		out.Headline = "We couldn’t check this " + noun
		out.Text = "We couldn’t read " + signer + "’s signing key, so there was nothing to check the signature against. It may not be a polis site."
		sts = append(sts, Statement{Answer: AnswerNone, Title: "No key to check against", Text: "Every polis site publishes the key it signs with. We didn’t find one here.", Checks: []int{sigAt}})
	case sig.Outcome == OutcomeNotApplicable:
		out.Answer = AnswerNone
		out.Headline = "We couldn’t check this " + noun
		out.Text = "It carries something this checker doesn’t recognise, perhaps from a newer version of polis. That doesn’t mean anything is wrong with it."
		sts = append(sts, Statement{Answer: AnswerNone, Title: "The signature couldn’t be settled", Text: "The reason is below.", Checks: []int{sigAt}})
	case sig.Outcome == OutcomeFailed:
		out.Answer = AnswerProblem
		out.Headline = "This isn’t what " + signer + " signed"
		out.Text = "The words don’t match the signature that came with them. They were changed after signing, or the site never signed them. Don’t rely on this copy."
		sts = append(sts, Statement{Answer: AnswerProblem, Title: "The signature doesn’t match", Text: "It wasn’t made for these words with " + signer + "’s key.", FixFor: mine, Fix: fix, Checks: []int{sigAt}})
	case !signed:
		how = "What we found"
		out.Answer = AnswerNone
		out.Headline = "This " + noun + " isn’t signed"
		out.Text = "That’s allowed, but it means nobody can tell whether " + signer + " wrote it as it stands, or whether it has been changed."
		sts = append(sts, Statement{Answer: AnswerNone, Title: "There’s no signature to check", Text: "Publishing it again with polis would add one.", Checks: []int{sigAt}})
	default:
		out.Answer = AnswerGood
		out.Headline = signer + " published this, and it hasn’t changed since"
		out.Text = "The signature matches the site’s key, and the words match the signature."
		text := "Only someone holding that site’s private key could have made this signature."
		if r.facts.retiredKey {
			text = "It was signed with a key the site has since replaced. The site’s own record shows it held that key at the time the " + noun + " gives."
		}
		sts = append(sts, Statement{Answer: AnswerGood, Title: "Signed by " + signer, Text: text, Checks: []int{sigAt}})
	}

	if hash != nil {
		st := Statement{Checks: []int{hashAt}}
		switch hash.Outcome {
		case OutcomePassed:
			st.Answer, st.Title, st.Text = AnswerGood, "Not a character has changed", "The "+noun+" still matches the fingerprint taken when it was signed."
			if !signed {
				st.Title, st.Text = "It matches its own fingerprint", "That catches an accident. It doesn’t prove who wrote it, because anyone can make a new fingerprint."
			}
		case OutcomeFailed:
			st.Answer, st.Title, st.Text = AnswerProblem, "The words have changed", "They no longer match the fingerprint recorded for this version."
			if signed {
				st.Title = "Its fingerprint is wrong"
				st.Text = "The signature is good, but the fingerprint recorded for this version isn’t for these words."
				st.FixFor, st.Fix = mine, "publish it again from your site, which records a new one."
				out.Answer = AnswerProblem
				out.Headline = signer + " signed this, but its fingerprint is wrong"
				out.Text = "The signature matches the site’s key. The fingerprint the site recorded for this version doesn’t match the words, so something went wrong when it was published."
			}
		default:
			st.Answer, st.Title, st.Text = AnswerNone, "No fingerprint to compare", "It doesn’t carry one we can check."
			if signed {
				st.Text += " The signature already covers what it says."
			}
		}
		sts = append(sts, st)
	}

	if wit != nil {
		st := Statement{Answer: AnswerNone, Title: "The date is the author’s word", Checks: []int{witAt}}
		switch {
		case wit.Outcome == OutcomeFailed:
			st.Answer, st.Title = AnswerProblem, "Its outside record doesn’t check out"
			st.Text = "The site says an outside service recorded this " + noun + ", but that service’s signature doesn’t match. Don’t rely on the date."
			if out.Answer == AnswerGood {
				out.Answer = AnswerProblem
				out.Headline = signer + " published this, but its outside record doesn’t check out"
				out.Text = "The " + noun + " itself is signed and unchanged. The record that should confirm when it was published doesn’t match."
			}
		case wit.Outcome == OutcomeNotApplicable:
			st.Text = "We couldn’t read an outside record of this " + noun + ", so we can’t confirm when it was published. That isn’t a fault."
		case wit.Absent == AbsentWitness:
			st.Text = "No outside service recorded this " + noun + ", so we can’t confirm when it was published. That isn’t a fault."
		default:
			st.Answer, st.Title = AnswerGood, "An outside service saw it too"
			st.Text = "It recorded this version"
			if d := dayOf(r.facts.witnessedAt); d != "" {
				st.Text += " on " + d
			}
			st.Text += ", so it existed by then."
		}
		sts = append(sts, st)
	}
	out.section(how, sts)
	if signed {
		out.section(cantCheckTitle, cantCheck("this "+noun))
	}
	return out
}

// ---- a website that shows a polis site ----

func (s *summariser) displaySite() *Summary {
	out := &Summary{Answer: AnswerGood}
	var sources []string
	for _, src := range s.r.Sources {
		sources = append(sources, hostName(src.Target))
	}
	from := list(sources)

	var named, allowed, refused, unknown, withdrawn, here, gone, notLooked []int
	for i, c := range s.r.Checks {
		switch {
		case c.ID == "display.confirmation" && c.Outcome == OutcomePassed:
			named = append(named, i)
		case c.ID == "display.confirmation":
			out.Answer = AnswerProblem
			out.Headline = s.host + " says it shows a polis site, but not which one"
			out.Text = "The file that should name the site it shows doesn’t check out, so we can’t tell whose posts these are."
			out.section("What needs fixing", []Statement{{Answer: AnswerProblem, Title: "The website’s own file is wrong", Text: "It should name the polis site this website shows.", Checks: []int{i},
				FixFor: "If this is your website:", Fix: "serve the file your polis site gives you, under Enhance, “Your own website”, at /.well-known/polis-projection."}})
			return out
		case c.ID == "display.authorised" && c.Outcome == OutcomePassed:
			allowed = append(allowed, i)
		case c.ID == "display.authorised" && c.Outcome == OutcomeNotApplicable:
			unknown = append(unknown, i)
		case c.ID == "display.authorised" && strings.Contains(c.Detail, "has withdrawn"):
			withdrawn = append(withdrawn, i)
		case c.ID == "display.authorised":
			refused = append(refused, i)
		case c.Outcome == OutcomePassed:
			here = append(here, i)
		case c.Outcome == OutcomeNotApplicable:
			notLooked = append(notLooked, i)
		default:
			gone = append(gone, i)
		}
	}
	mine := "If this is your website:"
	var sts []Statement
	if len(withdrawn) > 0 {
		sts = append(sts, Statement{Answer: AnswerProblem, Title: "The author has withdrawn permission", Text: "The site signed a record allowing this website, and later signed another taking that back.", Checks: withdrawn})
	}
	if len(refused) > 0 {
		sts = append(sts, Statement{Answer: AnswerProblem, Title: "The author hasn’t confirmed it", Text: "This website names " + from + ", but we found no good signed record there naming this website back. Anyone can name a site, so that alone proves nothing.",
			FixFor: mine, Fix: "allow it from your polis site, under Enhance, “Your own website”.", Checks: refused})
	}
	if len(unknown) > 0 {
		sts = append(sts, Statement{Answer: AnswerNone, Title: "We couldn’t check the author’s permission", Text: "There is a record, but we couldn’t check its signature. The reason is below.", Checks: unknown})
	}
	if len(allowed) > 0 {
		sts = append(sts, Statement{Answer: AnswerGood, Title: "The author allowed it", Text: "This website names " + from + ", and that site’s signed record names this website back.", Checks: append(append([]int{}, named...), allowed...)})
	} else if len(sts) > 0 {
		sts[0].Checks = append(append([]int{}, named...), sts[0].Checks...)
	}
	if len(gone) > 0 {
		sts = append(sts, Statement{Answer: AnswerProblem, Title: "Some posts are missing", Text: "Its newest posts aren’t all at the addresses they should be, so a link to one may lead nowhere.", Checks: gone})
	}
	if len(here) > 0 {
		n := 0
		for _, i := range here {
			n += s.r.Checks[i].Examined
		}
		text := fmt.Sprintf("The %d newest are at the addresses they should be.", n)
		if n == 1 {
			text = "The newest is at the address it should be."
		}
		sts = append(sts, Statement{Answer: AnswerGood, Title: "The posts are here", Text: text, Checks: here})
	}
	if len(notLooked) > 0 {
		sts = append(sts, Statement{Answer: AnswerNone, Title: "We couldn’t look for its posts", Text: "The site has published none, or we couldn’t read its list of them.", Checks: notLooked})
	}

	var origins []Statement
	sourceTrouble := false
	for _, src := range s.r.Sources {
		sub, h := Summarise(src, nil), hostName(src.Target)
		st := Statement{Answer: sub.Answer, Address: src.Target}
		t := src.Totals
		switch sub.Answer {
		case AnswerGood:
			st.Title, st.Text = h+" checks out", fmt.Sprintf("It passed %s we made on the site itself. We haven’t checked the signature on each post.", allChecks(t.Passed))
		case AnswerWarning:
			st.Title, st.Text = h+" checks out, with something to look at", fmt.Sprintf("It passed %d of the %d checks we made on the site itself. We haven’t checked the signature on each post.", t.Passed, t.Passed+t.Warning)
		case AnswerProblem:
			sourceTrouble = true
			st.Title, st.Text = h+" has a problem", sub.Headline+". Its own result has the details."
		default:
			sourceTrouble = sourceTrouble || !src.OK()
			st.Title, st.Text = "We couldn’t check "+h, sub.Text
		}
		origins = append(origins, st)
	}

	shows := s.host + " shows posts from " + from
	switch {
	case len(withdrawn) > 0:
		out.Answer, out.Headline = AnswerProblem, shows+", but its author has withdrawn permission"
		out.Text = "The posts may be out of date, or not what the author publishes now. Read them at " + from + " instead."
	case len(refused) > 0:
		out.Answer, out.Headline = AnswerProblem, shows+", but the author hasn’t confirmed it"
		out.Text = "This may be a copy someone else made. The posts themselves are published and signed at " + from + "."
	case len(unknown) > 0:
		out.Answer, out.Headline = AnswerNone, shows+". We couldn’t check whether it has permission."
		out.Text = "The posts themselves are published and signed at " + from + "."
	case len(gone) > 0:
		out.Answer, out.Headline = AnswerProblem, shows+", with permission, but some are missing"
		out.Text = "The author signed a record naming this website. Some of the newest posts aren’t where readers will be sent."
	case sourceTrouble:
		out.Answer, out.Headline = AnswerProblem, shows+", which has a problem"
		out.Text = "The author allowed this website. The trouble is with the site the posts come from."
	default:
		out.Headline = shows + ", with permission"
		out.Text = "The author signed a record naming this website. The posts are published and signed at " + from + "."
	}
	out.section("What we found", sts)
	out.section("Where the posts come from", origins)
	out.section(cantCheckTitle, append(cantCheck("what’s here"), noCopyControl))
	return out
}

// ⛔ An authorised display proves which display the author allowed, and never
// that copying is prevented.
var noCopyControl = Statement{Answer: AnswerNone, Title: "Whether anyone else has copied it",
	Text: "Permission shows which website the author allowed. It does not stop anyone copying what is published."}

// displayPage is the answer for a page on a website that shows a polis site:
// the signed item is on the site, not here.
func displayPage(host string, d *DisplayNote, checks []int) *Summary {
	st := displayStatement(host, d)
	from := siteNames(d)
	out := &Summary{Answer: st.Answer, Headline: "This page is on a website that shows " + from + ", with permission",
		Text: "The signed post itself is at " + from + ". To check it, paste its address there."}
	if !d.Authorised {
		out.Headline = "This page’s website says it shows a polis site, but we can’t confirm it"
		out.Text = "This may be a copy someone else made. Look for the post on the author’s own site, and check that."
	}
	out.section("What we found", []Statement{st,
		{Answer: AnswerNone, Title: "The page itself carries no signature", Text: "Signatures are kept on the polis site, beside each post.", Checks: checks}})
	out.section(cantCheckTitle, []Statement{noCopyControl})
	return out
}

func displayStatement(host string, d *DisplayNote) Statement {
	from := siteNames(d)
	st := Statement{Answer: AnswerGood, Title: "The author allowed this website",
		Text: host + " names " + from + ", and that site’s signed record names this website back."}
	if len(d.Sites) == 1 {
		st.Address = d.Sites[0]
	}
	if !d.Authorised {
		st.Answer, st.Title = AnswerProblem, "The author hasn’t confirmed this website"
		st.Text = host + " says it shows a polis site"
		if d.Problem != "" {
			st.Text += ", but " + strings.TrimSuffix(d.Problem, ".")
		}
		st.Text += "."
	}
	return st
}

func siteNames(d *DisplayNote) string {
	var names []string
	for _, x := range d.Sites {
		names = append(names, hostName(x))
	}
	if len(names) == 0 {
		return "a polis site"
	}
	return list(names)
}

// ---- words ----

func (s *Summary) section(title string, sts []Statement) {
	if len(sts) > 0 {
		s.Sections = append(s.Sections, Section{Title: title, Statements: sts})
	}
}

// checkGroup is where a check is gathered. A check from a newer build that this
// table does not name still gets a place.
func checkGroup(id string) string {
	if g, ok := checkGroups[id]; ok {
		return g
	}
	return groupWorks
}

func hostName(addr string) string {
	if u, err := url.Parse(addr); err == nil && u.Host != "" {
		return u.Host
	}
	return addr
}

// listedWords says what a site's index lists: "This site lists 2 posts and 1 tag. "
func listedWords(n map[string]int) string {
	var parts []string
	other := 0
	names := map[string]string{"post": "post", "comment": "comment", "attestation": "signed statement", "tag": "tag"}
	for _, k := range []string{"post", "comment", "attestation", "tag"} {
		if n[k] > 0 {
			parts = append(parts, counted(n[k], names[k]))
		}
	}
	for k, v := range n {
		if names[k] == "" {
			other += v
		}
	}
	if other > 0 {
		parts = append(parts, counted(other, "other item"))
	}
	if len(parts) == 0 {
		return ""
	}
	return "This site lists " + list(parts) + ". "
}

func counted(n int, noun string) string {
	digits := fmt.Sprint(n)
	if n >= 1000 {
		digits = fmt.Sprintf("%d,%03d", n/1000, n%1000)
	}
	if n == 1 {
		return "1 " + noun
	}
	return digits + " " + noun + "s"
}

func number(n int) string {
	if n == 1 {
		return "One"
	}
	return fmt.Sprint(n)
}

func allChecks(n int) string {
	if n == 1 {
		return "the 1 check"
	}
	return fmt.Sprintf("all %d checks", n)
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// isArePlural is the verb for a list of named things: "the comments it chose to
// show" and "its terms of use" are plural on their own.
func isArePlural(names []string) string {
	if len(names) == 1 && names[0] == "its follow list" {
		return "is"
	}
	return "are"
}

func isntArent(names []string) string {
	if isArePlural(names) == "is" {
		return "isn’t"
	}
	return "aren’t"
}

func list(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func join(a, b string) string { return strings.TrimSpace(a + " " + b) }

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// dayOf is an RFC 3339 time as a day a reader knows: "26 December 2026".
func dayOf(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ""
	}
	return t.UTC().Format("2 January 2006")
}
