// SPDX-License-Identifier: AGPL-3.0-only

// polis is the Go CLI for the polis decentralized social network.
package main

import (
	"os"

	"github.com/polis-sites/polis/cli-go/pkg/capability"
	"github.com/polis-sites/polis/cli-go/pkg/cmd"
)

// Version is set at build time with -ldflags
var Version = "dev"

// OperatorBuild is set to "1" at build time with -ldflags for the copy an
// operator installs beside its hosting service: every site it draws is served
// by that service (capability.SetOperatorBuild). Empty in every released build.
var OperatorBuild = ""

func main() {
	// Set version from build-time ldflags
	cmd.Version = Version
	if OperatorBuild == "1" {
		capability.SetOperatorBuild()
	}

	// Execute the CLI
	cmd.Execute(os.Args[1:])
}
