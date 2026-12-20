// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/polis-sites/polis/cli-go/pkg/license"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/site"
)

// licensePromptText is the choice shown at `polis init` and by `polis license`.
//
// Four properties it has to hold, each learned the hard way:
//
//   - ⛔ NOTHING IS PRE-SELECTED. The recommendation is shown as TEXT and is
//     never the answer pressing enter gives. A default nobody chose is not a
//     choice, and it is the same imposition whether it arrives silently or
//     behind a prompt someone dismissed. Pressing enter states NOTHING.
//     (An earlier version pre-selected `reserved`.)
//   - The machine values are SHOWN. Nobody should agree to something opaque,
//     and it teaches the vocabulary in passing.
//   - NON-RETROACTIVITY IS STATED AT THE MOMENT OF CHOOSING. It is the property
//     people otherwise discover far too late — when they tighten their terms
//     and find their whole archive unchanged.
//   - "Unstated" is a GENUINE option. Forcing a declaration is its own
//     imposition, and unknown is a defined state rather than a gap.
const licensePromptText = `
Your posts can carry terms describing how others may use them.

  1. Reserved  (recommended)
     Read and quote freely with a link back. Search engines may index
     your work and send people to it. AI training and answer-engine
     summaries require asking.
     → train-ai=n  search=y  ai-input=n  attribution=required

  2. Open
     Anyone may use your work for anything, including AI training.
     → train-ai=y  search=y  ai-input=y

  3. Unstated
     Publish no terms. Readers fall back to their own assumptions.

You can change this at any time with 'polis license'. Note that terms are
not retroactive — posts already published keep the terms they were signed
with.

Press enter to state nothing for now.

Choice: `

// isInteractive reports whether there is a human at the other end to ask.
//
// When there is not, `polis init` states NOTHING rather than picking on the
// user's behalf. A script that wants terms passes --license.
func isInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// PromptForLicense asks the user to choose terms and returns the choice name.
//
// Only ever called for an interactive terminal. Non-interactive callers pass
// --license explicitly, and hosted signup states nothing at all; no path may
// decide for the user.
//
// ⛔ EVERY ANSWER THAT IS NOT AN EXPLICIT CHOICE RETURNS "none". Empty input, a
// typo, and a read error alike. Terms are a signed statement of intent, so the
// only input that may produce one is input that names it — a mistyped "r" must
// never publish a licence, and the cost of the two failure directions is not
// symmetric: an unwanted grant is irreversible for everything already
// published, an unwanted silence costs one `polis license reserved`.
func PromptForLicense(in *os.File, out *os.File) string {
	fmt.Fprint(out, licensePromptText)
	reader := bufio.NewReader(in)
	answer, err := reader.ReadString('\n')
	if err != nil && answer == "" {
		return "none"
	}
	switch strings.TrimSpace(answer) {
	case "1", "reserved":
		return "reserved"
	case "2", "open":
		return "open"
	default:
		// "", "3", "none", "unstated", and anything unrecognised.
		return "none"
	}
}

// describeLicenseChoice prints what was actually chosen. `polis init` must SHOW
// the choice, not merely record it — the whole consent argument rests on the
// user having seen it.
//
// ⚠️ The nil branch is now the DEFAULT outcome of `polis init`, not an edge
// case: pressing enter at the prompt states nothing. So it has to say how to
// state terms later. That sentence is the whole difference between DECLINING a
// choice and never being told there was one.
func describeLicenseChoice(choice string, terms *license.Terms) {
	if terms == nil {
		fmt.Println("[i] Licence: none stated. Your posts publish no terms.")
		fmt.Println("    You can state them whenever you like — nothing here is final:")
		fmt.Println("      polis license reserved   the recommendation")
		fmt.Println("      polis license open       grant everything")
		fmt.Println("      polis license            show what this site says today")
		return
	}
	fmt.Printf("[✓] Licence: %s\n", terms.Profile)
	fmt.Printf("    %s\n", license.ContentUsage(terms))
	if terms.AIInput != "" {
		fmt.Printf("    ai-input=%s (RSL — summarising into an answer)\n", terms.AIInput)
	}
	if terms.Attribution != "" {
		fmt.Printf("    attribution=%s\n", terms.Attribution)
	}
	fmt.Println("    Terms are not retroactive: posts already published keep the")
	fmt.Println("    terms they were signed with.")
}

func handleLicense(args []string) {
	remaining := plainArgs("license", args, between(0, 1), "[reserved|open|none]")

	dir := getDataDir()
	if !isPolisSite(dir) {
		exitErrorCode(codeNotReady, "Not a polis site directory (no .well-known/polis found)")
	}

	// No argument: report the current state rather than changing anything.
	if len(remaining) == 0 {
		terms, err := site.SiteTerms(getSite())
		if err != nil {
			exitError("Failed to read licence: %v", err)
		}
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "license",
				"data":    map[string]interface{}{"terms": terms, "pointer": site.LicensePointer(getSite())},
			})
			return
		}
		if terms == nil {
			fmt.Println("[i] This site states no terms.")
			fmt.Println()
			fmt.Println("    Your posts don't carry terms describing how others may use them.")
			fmt.Println("    Run `polis license reserved` (or `open`) to state some.")
			fmt.Println()
			fmt.Println("    Terms are not retroactive — stating them now applies to posts")
			fmt.Println("    published from here on, not to your archive.")
			return
		}
		describeLicenseChoice("", terms)
		fmt.Printf("    Signed source: %s\n", site.LicensePointer(getSite()))
		return
	}

	choice := remaining[0]
	if _, _, err := license.ParseProfileName(choice); err != nil {
		exitErrorCode(codeInvalidRequest, "%v", err)
	}

	privKey, err := loadPrivateKey(dir)
	if err != nil {
		exitErrorCode(codeNotReady, "Failed to load private key: %v", err)
	}

	// The action layer's one implementation, the one /v1/site/license runs, in
	// process: it signs or withdraws, and renders the site so every page that
	// states its terms states these.
	set, err := ops.SetTerms(cliContext(), ops.TermsSite{
		Site:        getSite(),
		BaseURL:     baseURL,
		PrivateKey:  privKey,
		NewRenderer: func() (ops.SiteRenderer, error) { return newCascadeRenderer(dir) },
		Emit:        func(action string, fields map[string]any) { logCLIAction(action, fields) },
		Warn: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[!] "+format+"\n", args...)
		},
	}, choice)
	if errors.Is(err, ops.ErrTermsRefused) {
		exitErrorCode(codeInvalidRequest, "%v", err)
	}
	if err != nil {
		exitError("Failed to change the terms: %v", err)
	}

	if jsonOutput {
		data := map[string]interface{}{"terms": set.Terms, "rendered": set.Rendered}
		if set.Terms == nil {
			// terms: null is the withdrawn state, the same shape a bare
			// `polis license` returns for a site that never stated any, so a
			// script gets one answer to "what does this site say".
			data["terms"] = nil
			data["pointer"] = site.LicensePointer(getSite())
		}
		outputJSON(map[string]interface{}{"status": "success", "command": "license", "data": data})
		return
	}
	if set.Terms == nil {
		fmt.Println("[✓] Licence withdrawn. This site now states no terms.")
		fmt.Println("    Posts already published are unchanged — they keep the terms")
		fmt.Println("    they were signed with.")
	} else {
		describeLicenseChoice(choice, set.Terms)
	}
	fmt.Println()
	if set.Rendered {
		fmt.Println("[✓] site rendered: every page that states your terms says so now")
	} else {
		fmt.Println("[i] run 'polis render' to bring every page in line with this")
	}
}
