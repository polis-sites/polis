// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// maxDisplayNameLen bounds the name typed at `polis init`.
const maxDisplayNameLen = 100

// PromptForDisplayName asks for the name readers will see on the site, and
// returns what was typed, trimmed. Enter, or a read error, returns "": the
// site states no name until its owner gives one.
//
// ⛔ NOTHING IS PRE-FILLED. Before this question, init published the machine's
// git user.name (often the owner's login) as the site's author and title,
// without asking; a suggested default the owner accepts with enter would be the
// same thing.
//
// ⚠️ Only ever called for an interactive terminal, with no --author given. A
// non-interactive init states the name it was given, or none.
func PromptForDisplayName(in io.Reader, out io.Writer) string {
	fmt.Fprint(out, "Your name, as readers will see it on your site (press enter to leave it blank): ")
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		return ""
	}
	name := strings.Join(strings.Fields(answer), " ")
	if len(name) > maxDisplayNameLen {
		name = name[:maxDisplayNameLen]
		name = strings.ToValidUTF8(name, "")
	}
	return name
}
