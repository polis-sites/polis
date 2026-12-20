// SPDX-License-Identifier: AGPL-3.0-only

// polis is the Go CLI for the polis decentralized social network.
package main

import (
	"os"

	"github.com/polis-sites/polis/cli-go/pkg/cmd"
)

// Version is set at build time with -ldflags
var Version = "dev"

func main() {
	// Set version from build-time ldflags
	cmd.Version = Version

	// Execute the CLI
	cmd.Execute(os.Args[1:])
}
