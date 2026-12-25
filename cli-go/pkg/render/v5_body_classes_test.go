// SPDX-License-Identifier: AGPL-3.0-only

package render

import (
	"strings"
	"testing"
)

// A v5 body keeps no class but action, whoever wrote it and however the class
// is written; what is not a class stays.
func TestAV5BodyKeepsNoClassButAction(t *testing.T) {
	const md = `<p class="sr-only">hidden words</p>

<p class="empty p-name">restyled</p>

<a class="action" href="https://a.example/">Sign up</a>
<a class='sr-only action wide' href="https://a.example/">Join</a>

<span data-note='a class="kept" note' data-class="kept">words saying class="shown"</span>

` + "```go\nx := `class=\"code\"`\n```\n"
	got, err := v5BodyHTML(md)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"sr-only", "empty", "p-name", "wide", "language-go"} {
		if strings.Contains(got, gone) {
			t.Errorf("%s left in the body:\n%s", gone, got)
		}
	}
	if n := strings.Count(got, ` class="action"`); n != 2 {
		t.Errorf("%d action classes, want 2:\n%s", n, got)
	}
	for _, kept := range []string{"hidden words", "restyled", `data-class="kept"`, "a class=&#34;kept&#34; note", "shown", "code"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%q lost from the body:\n%s", kept, got)
		}
	}
	// v3 and v4 draw a body as they always have.
	if old, _ := MarkdownToHTML(md); !strings.Contains(old, `class="sr-only"`) || !strings.Contains(old, `class="empty p-name"`) {
		t.Errorf("the shared renderer changed:\n%s", old)
	}
	// A commenter's words, drawn from what was cached, follow the same rule.
	if words := v5CommentersWords(`<p class="sr-only">x</p><a class="action" href="https://a.example/">y</a>`, false); strings.Contains(words, "sr-only") || !strings.Contains(words, `class="action"`) {
		t.Errorf("a commenter's words = %s", words)
	}
}
