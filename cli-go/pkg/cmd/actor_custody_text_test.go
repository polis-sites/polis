// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"strings"
	"testing"

	"github.com/polis-sites/polis/cli-go/pkg/actor"
)

// A grant state beside an agent's act is the discovery service's record of the
// grant, not the grant: the text says so, and says what not-found means, once.
func TestCustodyTextSaysWhatAGrantStateMeans(t *testing.T) {
	const grant = "https://alice.example/content/pub.polis.core/attestation/g.json"
	c := &actor.CustodyCheck{
		Site:  "alice.example",
		Limit: actor.CustodyLimit,
		Events: &actor.CustodyEvents{
			Source: "https://ds.example", Examined: 2, SignedWithYourKey: 2, SignedByAgent: 2,
			AgentActs: []actor.CustodyAgentAct{
				{ID: "1", Type: "pub.polis.post.published", Agent: "Claude Code", Grant: grant, GrantState: actor.GrantStateNotFound},
				{ID: "2", Type: "pub.polis.post.published", Agent: "Claude Code", Grant: grant, GrantState: actor.GrantStateNotFound},
			},
		},
	}
	out := captureRosieLines(t, func() { printCustodyCheck(c) })
	if !strings.Contains(out, "(service's record of the grant: not-found)") {
		t.Fatalf("the state is not labelled as the service's record:\n%s", out)
	}
	if !strings.Contains(out, "no record of this grant") || !strings.Contains(out, "not about the grant") {
		t.Fatalf("not-found is not explained in plain words:\n%s", out)
	}
	if n := strings.Count(out, "no record of this grant"); n != 1 {
		t.Fatalf("the explanation is printed %d times, want once:\n%s", n, out)
	}
}
