// SPDX-License-Identifier: AGPL-3.0-only

// polis-full is the bundled polis binary with both CLI commands and the serve command.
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
	// Set version for CLI commands
	cmd.Version = Version
	cmd.Product = "polis-full"
	discovery.SetProduct(cmd.Product, Version)

	// Check if first argument is "serve" to start the server
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		runServer(os.Args[2:], Version)
	} else {
		// Dispatch to CLI command handler
		cmd.Execute(os.Args[1:])
	}
}

func printServeUsage() {
	fmt.Print(`polis serve - run the local web app

Usage:
  polis serve [options]

Options:
  -d, --data-dir <path>   Site directory to serve (default: current directory)
  -p, --port <n>          Port to bind on localhost (default: auto-pick)
      --dev               Developer mode: enable the localhost messaging UI
                          (compose/send). DMs are read-only on localhost by
                          default — a served export is offline and DMs are a
                          networked feature. With --dev the send/compose UI is
                          shown for development + testing; delivery to a real
                          peer still requires a reachable network.
      --mirror            Serve a read-only clone (data tenancy); default --owner
      --reader            Reader surface (default --editor for --owner)
  -h, --help              Show this help

Read an exported archive offline:
  unzip your .polis export, run 'polis serve' inside it, open the localhost URL,
  and enter your password to read your messages. See 'polis dm decrypt --help'
  for the CLI extract path.
`)
}

// parseServeArgs reads serve's command line by the CLI's one rule: nothing
// typed is ignored, and a mistake is the CLI's usage error.
func parseServeArgs(args []string) server.CommandLine {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.Usage = printServeUsage
	c := server.DeclareFlags(fs)
	cmd.ParseArgs(fs, args, server.CommandLineSynopsis)
	return *c
}

func runServer(args []string, cliVersion string) {
	server.OneLinePerLogEntry() // one log entry, one line: a value cannot forge a second
	c := parseServeArgs(args)
	c.Options.CLIVersion = cliVersion // for metadata

	// Get the embedded web UI filesystem
	webFS, err := fs.Sub(webui.Assets, "www")
	if err != nil {
		log.Fatal("Failed to create sub filesystem:", err)
	}

	server.Run(webFS, c.DataDir, c.Options)
}
