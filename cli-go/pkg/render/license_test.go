package render

import (
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/license"
)

// A refusal of search is said whatever else the licence states. It was said
// only beside a training term, so a licence refusing search alone showed
// readers no notice at all.
func TestARefusalOfSearchIsAlwaysSaid(t *testing.T) {
	const said = "Search indexing is not permitted."
	alone := &license.Terms{Search: license.Disallow, Terms: "https://a.example/license"}
	if got := TermsSummary(alone); got != said {
		t.Errorf("search refused alone reads %q, want %q", got, said)
	}
	if got := licenseNoticeHTML(alone); !strings.Contains(got, said) {
		t.Errorf("the notice leaves out the refusal: %q", got)
	}
	for _, train := range []string{"", license.Allow, license.Disallow} {
		for _, input := range []string{"", license.Allow, license.Disallow} {
			got := TermsSummary(&license.Terms{TrainAI: train, Search: license.Disallow, AIInput: input})
			if strings.Count(got, said) != 1 {
				t.Errorf("train-ai=%q ai-input=%q: %q does not say it once", train, input, got)
			}
		}
	}
}
