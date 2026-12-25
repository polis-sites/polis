// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import "fmt"

// describeRosieOff is what an interactive `polis init` says about Rosie: she is
// off, and how to switch her on. ⛔ init never switches her on: that takes the
// owner's own grant, which only the owner's explicit choice makes.
func describeRosieOff() {
	fmt.Println("[i] Rosie: off. Comments will wait for you to approve them yourself.")
	fmt.Println("    Switch her on whenever you like, with the web app running (`polis serve`),")
	fmt.Println("    through the site's API: " + rosieSwitch(true))
}

// rosieSwitch names the one way to switch Rosie on or off: the owner-only
// operation agent.set_rosie. There is no CLI command for it, and the v5 owner
// app shows her state (enhance › Agents) without switching it.
func rosieSwitch(on bool) string {
	return fmt.Sprintf(`POST /v1/agents/rosie {"on": %t} (owner only).`, on)
}
