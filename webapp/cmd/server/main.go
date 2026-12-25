// SPDX-License-Identifier: AGPL-3.0-only

// polis-server is the local web app alone, without the CLI's commands.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/polis-sites/polis/cli-go/pkg/cmd"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/webapp/internal/server"
	"github.com/polis-sites/polis/webapp/internal/webui"
)

// Version is set at build time with -ldflags
var Version = "dev"

func main() {
	discovery.SetProduct("polis-server", Version) // every discovery-service request names this program
	server.OneLinePerLogEntry()                   // one log entry, one line: a value cannot forge a second
	c := parseArgs(os.Args[1:])
	c.Options.CLIVersion = Version

	// Get the embedded web UI filesystem
	webFS, err := fs.Sub(webui.Assets, "www")
	if err != nil {
		log.Fatal("Failed to create sub filesystem:", err)
	}

	server.Run(webFS, c.DataDir, c.Options)
}

// parseArgs reads the command line by the CLI's one rule: nothing typed is
// ignored, and a mistake is the CLI's usage error.
func parseArgs(args []string) server.CommandLine {
	fs := flag.NewFlagSet("polis-server", flag.ContinueOnError)
	fs.Usage = printUsage
	c := server.DeclareFlags(fs)
	cmd.ParseArgs(fs, args, server.CommandLineSynopsis)
	return *c
}

func printUsage() {
	fmt.Print(`polis server - run the local web app

Usage:
  polis-server [options]

Options:
  -d, --data-dir <path>   Site directory to serve (default: current directory)
  -p, --port <n>          Port to bind on localhost (default: auto-pick)
      --dev               Developer mode: run as a site other people can reach,
                          for testing. Its API takes delivery of messages, and
                          messages can be sent only to sites at a public
                          address, not to another one on this computer. You are
                          still recognised as the owner.
      --mirror            Serve a read-only clone; default --owner
      --reader            Reader surface (default --editor for --owner)
  -h, --help              Show this help
`)
}
