// SPDX-License-Identifier: AGPL-3.0-only

package sitecheck

import (
	"strings"
	"testing"
)

// A new check cannot ship without a place in the plain-words summary.
func TestEveryCheckBelongsToAStatement(t *testing.T) {
	for id := range Explanations {
		if _, ok := checkGroups[id]; !ok {
			t.Errorf("%s belongs to no group (summary.go, checkGroups)", id)
		}
	}
	for id := range checkGroups {
		if _, ok := Explanations[id]; !ok {
			t.Errorf("%s has a group and is no check", id)
		}
	}
	for _, table := range []map[string]words{problemWords, warningWords} {
		for id, w := range table {
			if _, ok := Explanations[id]; !ok {
				t.Errorf("%s has words and is no check", id)
			}
			if w.title == "" || w.text == "" {
				t.Errorf("%s: a problem needs a title and a sentence", id)
			}
		}
	}
}

// everyCheckShown fails unless each of the report's checks is under exactly one
// statement.
func everyCheckShown(t *testing.T, r *Report, s *Summary) {
	t.Helper()
	seen := make([]int, len(r.Checks))
	for _, sec := range s.Sections {
		if sec.Title == "" || len(sec.Statements) == 0 {
			t.Errorf("an empty section: %+v", sec)
		}
		for _, st := range sec.Statements {
			if st.Title == "" || st.Text == "" || st.Answer == "" {
				t.Errorf("an unfinished statement: %+v", st)
			}
			for _, i := range st.Checks {
				seen[i]++
			}
		}
	}
	for i, n := range seen {
		if n != 1 {
			t.Errorf("%s (%s) is under %d statements, want 1", r.Checks[i].ID, r.Checks[i].Outcome, n)
		}
	}
}

// siteReport is a site-level report over the real check ids, with the given
// outcomes; every other check passes, and the item-level and owner-only ones
// do not run.
func siteReport(outcomes map[string]Outcome) *Report {
	r := &Report{Target: "https://alice.example", Form: FormRemote, Scope: ScopeSite, Listed: map[string]int{"post": 2, "tag": 1}}
	for _, id := range []string{"identity.well_known", "identity.key_history", "identity.key_history_head", "identity.key_history_witness",
		"identity.did_document", "identity.messages_key", "content.following", "content.blessed", "content.license",
		"identity.private_files_served", "content.license_robots", "content.license_rsl", "bundle.declared", "bundle.json",
		"bundle.hosting", "bundle.capabilities", "policy.syntax"} {
		o, ok := outcomes[id]
		if !ok {
			o = OutcomePassed
		}
		c := Check{ID: id, Outcome: o, Detail: "d", Examined: 3}
		if o == OutcomeNotApplicable {
			c.Detail, c.Reason = "", "not there"
		}
		r.add(c)
	}
	for _, id := range siteOnlyChecks {
		r.na(id, FamilyContent, siteOnlyReason)
	}
	r.na("identity.key_files", FamilyIdentity, notServedOverHTTP)
	return r
}

func TestASitesSummaryLeadsWithWhatWasNotChecked(t *testing.T) {
	r := siteReport(nil)
	s := Summarise(r, nil)
	everyCheckShown(t, r, s)
	if s.Answer != AnswerGood || s.Headline != "The site checks out. We haven’t checked its posts." {
		t.Errorf("headline: %s %q", s.Answer, s.Headline)
	}
	if !strings.Contains(s.Text, "all 17 checks we made on the site itself") || !strings.Contains(s.Text, "checks we didn’t make are listed below") {
		t.Errorf("text: %q", s.Text)
	}
}

// Whatever one check finds, it leads, every check keeps its place, and no
// answer claims that everything passed.
func TestEachCheckThatFindsSomethingLeadsTheSummary(t *testing.T) {
	for _, c := range siteReport(nil).Checks {
		if c.Outcome != OutcomePassed {
			continue
		}
		for _, o := range []Outcome{OutcomeFailed, OutcomeWarning, OutcomeNotApplicable} {
			r := siteReport(map[string]Outcome{c.ID: o})
			s := Summarise(r, nil)
			everyCheckShown(t, r, s)
			want := map[Outcome]string{OutcomeFailed: AnswerProblem, OutcomeWarning: AnswerWarning, OutcomeNotApplicable: AnswerGood}[o]
			if s.Answer != want {
				t.Errorf("%s %s: answer %s, want %s", c.ID, o, s.Answer, want)
			}
			first := s.Sections[0].Statements[0]
			if o != OutcomeNotApplicable && (first.Answer != want || len(first.Checks) != 1 || r.Checks[first.Checks[0]].ID != c.ID) {
				t.Errorf("%s %s does not lead: %+v", c.ID, o, first)
			}
			if !strings.Contains(s.Headline+s.Text, "haven’t checked its posts") {
				t.Errorf("%s %s: the answer does not say the posts were not checked: %q", c.ID, o, s.Headline+" "+s.Text)
			}
			if strings.Contains(strings.ToLower(s.Headline+s.Text), "everything") {
				t.Errorf("%s %s: claims everything: %q", c.ID, o, s.Headline)
			}
		}
	}
}

// ⛔ Unsigned is allowed and passes, and is never called signed.
func TestAnUnsignedListIsNeverCalledSigned(t *testing.T) {
	r := siteReport(map[string]Outcome{"content.license": OutcomeNotApplicable})
	for i := range r.Checks {
		if id := r.Checks[i].ID; id == "content.following" || id == "content.blessed" {
			r.Checks[i].Absent = AbsentSignature
		}
	}
	s := Summarise(r, nil)
	for _, sec := range s.Sections {
		for _, st := range sec.Statements {
			if strings.Contains(st.Text, "exactly as signed") || (st.Answer == AnswerGood && strings.Contains(st.Title, "signed")) {
				t.Errorf("an unsigned list reads as signed: %+v", st)
			}
		}
	}
}

func TestAnItemsSummary(t *testing.T) {
	site, _ := signedRemoteSite(t, 1)
	ts := site.serve(t)
	rr := NewRemote()
	rr.SiteOnly = true
	post := rr.RunSite(ts.URL).PostToCheck
	r := NewRemote().RunArtifact(post)
	s := Summarise(r, nil)
	everyCheckShown(t, r, s)
	if s.Answer != AnswerGood || !strings.Contains(s.Headline, "published this, and it hasn’t changed since") {
		t.Errorf("a signed post: %s %q", s.Answer, s.Headline)
	}
	if r.About == nil || r.About.Kind != "post" || r.About.Published == "" {
		t.Errorf("a post's report says what it is about: %+v", r.About)
	}

	set := func(sig, hash, wit Check) *Report {
		r := &Report{Target: "https://alice.example/p.md", Scope: ScopeArtifact, About: &About{Kind: "post", Site: "https://alice.example"}}
		sig.ID, hash.ID, wit.ID = "content.artifact", "content.hash", "content.witness"
		r.add(sig)
		r.add(hash)
		r.add(wit)
		return r
	}
	ok, bad := Check{Outcome: OutcomePassed}, Check{Outcome: OutcomeFailed}
	na := Check{Outcome: OutcomeNotApplicable, Reason: "x"}
	for name, c := range map[string]struct {
		r              *Report
		answer, phrase string
	}{
		"changed":           {set(bad, bad, na), AnswerProblem, "isn’t what alice.example signed"},
		"unsigned":          {set(Check{Outcome: OutcomePassed, Absent: AbsentSignature}, ok, na), AnswerNone, "isn’t signed"},
		"wrong fingerprint": {set(ok, bad, na), AnswerProblem, "fingerprint is wrong"},
		"false witness":     {set(ok, ok, bad), AnswerProblem, "outside record doesn’t check out"},
		"cannot be settled": {set(na, na, na), AnswerNone, "couldn’t check this post"},
		"unwitnessed":       {set(ok, ok, Check{Outcome: OutcomePassed, Absent: AbsentWitness}), AnswerGood, "hasn’t changed since"},
	} {
		s := Summarise(c.r, nil)
		everyCheckShown(t, c.r, s)
		if s.Answer != c.answer || !strings.Contains(s.Headline, c.phrase) {
			t.Errorf("%s: %s %q", name, s.Answer, s.Headline)
		}
		if name == "unsigned" && strings.Contains(s.Headline+s.Text, "published this") {
			t.Errorf("an unsigned post is called published by the site: %q", s.Headline)
		}
	}
}

// An address with no polis site is told apart from one that did not answer and
// from a website that answers every address with its own page.
func TestAnAddressWithNoPolisSiteIsNotAProblemWithASite(t *testing.T) {
	for phrase, r := range map[string]*Report{
		"There’s no polis site at x.example": {Target: "https://x.example", Scope: ScopeSite, FatalError: "fetch failed with status 404"},
		"We couldn’t reach x.example":        {Target: "https://x.example", Scope: ScopeSite, FatalError: "no such host"},
		"We couldn’t open that address":      {Target: "https://x.example/a.md", Scope: ScopeArtifact, FatalError: "fetch failed with status 404"},
	} {
		if s := Summarise(r, nil); s.Answer != AnswerNone || s.Headline != phrase {
			t.Errorf("%s %q, want %q", s.Answer, s.Headline, phrase)
		}
	}
	page := &remoteSite{files: map[string]string{"/.well-known/polis": "<!doctype html><p>hello"}}
	ts := page.serve(t)
	if s := Summarise(NewRemote().RunSite(ts.URL), nil); s.Answer != AnswerNone || !strings.HasPrefix(s.Headline, "There’s no polis site at") {
		t.Errorf("a website that answers with a page: %s %q", s.Answer, s.Headline)
	}
}

func TestAPageOnADisplayWebsitePointsAtTheSite(t *testing.T) {
	r := &Report{Target: "https://shop.example/p", Scope: ScopeArtifact}
	r.facts.noKey = true
	r.na("content.artifact", FamilyContent, "no key")
	s := Summarise(r, &DisplayNote{Authorised: true, Sites: []string{"https://alice.example"}})
	everyCheckShown(t, r, s)
	if s.Answer != AnswerGood || !strings.Contains(s.Headline, "alice.example") {
		t.Errorf("%s %q", s.Answer, s.Headline)
	}
	if s := Summarise(r, &DisplayNote{Sites: []string{"https://alice.example"}, Problem: "no site it names has authorised it"}); s.Answer != AnswerProblem || strings.Contains(s.Headline, "with permission") {
		t.Errorf("unauthorised: %s %q", s.Answer, s.Headline)
	}
}

func TestAnItemsOpeningWordsArePlainText(t *testing.T) {
	got := opening("# Hello\n\n![a](b.png)\nSome **bold** and *soft* [link](https://x.example), `code` https://y.example/long/path, end.\n\n```\nskip me\n```\n\n> a\u202equote <script>alert(1)</script>\n", "Hello")
	if want := "Some bold and soft link, code, end. aquote alert(1)"; got != want {
		t.Errorf("opening = %q, want %q", got, want)
	}
	if got := opening("# Hello\n\n"+strings.Repeat("word ", 400), "Hello"); len([]rune(got)) > maxAboutOpening || !strings.HasSuffix(got, "…") {
		t.Errorf("a long opening is cut: %d characters", len([]rune(got)))
	}
	if got := opening(strings.Repeat("é", 4<<20), ""); len([]rune(got)) > maxAboutOpening {
		t.Errorf("megabytes on one line: %d characters", len([]rune(got)))
	}
	if got := listedKinds(map[string]int{"post": 2, "x": 1, "y": 3}); len(got) != 2 || got["other"] != 4 {
		t.Errorf("made-up kinds are counted together: %v", got)
	}
	for in, want := range map[string]string{`"Re: \"x\""`: `Re: "x"`, `'it''s'`: "it's", `Plain: title`: "Plain: title", `"a" and "b"`: `"a" and "b"`} {
		if got := unquoteTitle(in); got != want {
			t.Errorf("unquoteTitle(%s) = %q, want %q", in, got, want)
		}
	}
}
