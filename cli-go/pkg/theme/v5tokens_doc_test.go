// SPDX-License-Identifier: AGPL-3.0-only

package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The themes concept page lists the whole token contract. ⛔ The list is
// made from V5Tokens, never written by hand: this test fails when the page
// and the declaration differ. Refresh with
// POLIS_UPDATE_THEME_TOKENS=1 go test ./pkg/theme/ -run TestTheThemesPageListsEveryToken

// tokenGroups puts each token under the job it does on the page. A token
// added to the contract without a group fails the test, so the page can
// never silently leave one out.
var tokenGroups = []struct {
	title  string
	tokens []string
}{
	{"Colour", []string{"scheme", "site", "text", "text-soft", "text-muted", "ink", "accent-2", "panel", "bar", "wordmark"}},
	{"Type", []string{"font-content", "font-heading", "font-ui", "heading-color", "heading-weight", "heading-style", "heading-case", "date-style"}},
	{"Page background and texture", []string{"bg", "bg-gradient", "bg-gradient-angle", "texture", "texture-colors", "texture-scale", "texture-density", "texture-strength", "top-bar"}},
	{"Cards", []string{"surface", "card-hover", "card-texture", "card-edge", "rollover", "rollover-color"}},
	{"Links and quotes", []string{"link-style", "action", "action-ink", "quote-style"}},
	{"The site's mark", []string{"mark", "mark-style", "mark-2", "mark-ink"}},
	{"Shape and motion", []string{"corner-radius", "spacing", "stroke-weight", "motion"}},
}

const (
	tokensBegin = "<!-- tokens:begin (made from cli-go/pkg/theme/v5tokens.go; do not edit by hand) -->"
	tokensEnd   = "<!-- tokens:end -->"
)

// allowedCell is what a token may hold, in a reader's words.
func allowedCell(t V5Token) string {
	choices := make([]string, len(t.Allowed))
	for i, a := range t.Allowed {
		choices[i] = "`" + a + "`"
	}
	list := strings.Join(choices, " · ")
	switch t.Kind {
	case V5Colour:
		return "a colour (`#rgb` or `#rrggbb`)"
	case V5Choice:
		return list
	case V5ChoiceOrColour:
		return list + ", or a colour"
	case V5Colours:
		return "one to three colours (or `site`), separated by commas"
	case V5Font:
		return "a font from the list below"
	case V5ChoiceOrFont:
		return list + ", or a font from the list below"
	}
	return list
}

// tokensSection is the page's generated block.
func tokensSection() (string, error) {
	byName := map[string]V5Token{}
	for _, t := range V5Tokens {
		byName[t.Name] = t
	}
	seen := map[string]bool{}
	var b strings.Builder
	b.WriteString(tokensBegin + "\n\n")
	fmt.Fprintf(&b, "The contract is version **%s**, with %d tokens.\n", V5ContractVersion, len(V5Tokens))
	for _, g := range tokenGroups {
		fmt.Fprintf(&b, "\n### %s\n\n| Token | Values | Default | What it changes |\n|---|---|---|---|\n", g.title)
		for _, n := range g.tokens {
			t, ok := byName[n]
			if !ok {
				return "", fmt.Errorf("tokenGroups names %q, which is not a token", n)
			}
			if seen[n] {
				return "", fmt.Errorf("tokenGroups names %q twice", n)
			}
			seen[n] = true
			changes := strings.ReplaceAll(t.Changes, "|", "\\|")
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %s |\n", t.Name, allowedCell(t), t.Default, changes)
		}
	}
	for _, t := range V5Tokens {
		if !seen[t.Name] {
			return "", fmt.Errorf("the token %q is in no group: add it to tokenGroups", t.Name)
		}
	}
	b.WriteString("\n### Fonts\n\nA font token names one of these families, never an address; polis builds the address. A name not in the list draws in the default font.\n\n")
	for _, f := range V5FontNames() {
		fmt.Fprintf(&b, "- %s\n", f)
	}
	b.WriteString("\n" + tokensEnd)
	return b.String(), nil
}

func TestTheThemesPageListsEveryToken(t *testing.T) {
	want, err := tokensSection()
	if err != nil {
		t.Fatal(err)
	}
	page := filepath.Join("..", "..", "..", "docs", "general", "concepts", "themes.md")
	data, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	i, j := strings.Index(text, tokensBegin), strings.Index(text, tokensEnd)
	if i < 0 || j < i {
		t.Fatalf("%s has no token list between %q and %q", page, tokensBegin, tokensEnd)
	}
	got := text[i : j+len(tokensEnd)]
	if got == want {
		return
	}
	if os.Getenv("POLIS_UPDATE_THEME_TOKENS") == "1" {
		if err := os.WriteFile(page, []byte(text[:i]+want+text[j+len(tokensEnd):]), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("docs/general/concepts/themes.md's token list differs from V5Tokens: refresh with " +
		"POLIS_UPDATE_THEME_TOKENS=1 go test ./pkg/theme/ -run TestTheThemesPageListsEveryToken")
}
