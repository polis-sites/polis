// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
)

// CommandLineSynopsis is what follows `polis serve` or `polis-server` in its
// usage line: the options DeclareFlags declares.
const CommandLineSynopsis = "[--data-dir <path>] [--port <n>] [--dev] [--owner|--mirror] [--editor|--reader]"

// CommandLine is what a server was given on its command line.
type CommandLine struct {
	DataDir string
	Options RunOptions
}

// DeclareFlags declares the server's options on fs and returns where they are
// read into: one set for `polis serve` and `polis-server`. The caller parses,
// with the CLI's parser.
//
// Two axes, each taking one value:
//
//	--owner / --mirror   data tenancy (default --owner)
//	--editor / --reader  surface (default --editor for --owner, --reader for --mirror)
//
// --mirror with --editor is refused when the server starts (resolveModes).
func DeclareFlags(fs *flag.FlagSet) *CommandLine {
	c := &CommandLine{DataDir: "."}
	fs.StringVar(&c.DataDir, "data-dir", c.DataDir, "Site directory to serve")
	fs.StringVar(&c.DataDir, "d", c.DataDir, "Same as --data-dir")
	port := func(v string) error {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return errors.New("not a port (1 to 65535)")
		}
		c.Options.Port = p
		return nil
	}
	fs.Func("port", "Port to bind on localhost", port)
	fs.Func("p", "Same as --port", port)
	// Developer mode: enable the localhost messaging UI (read-only by
	// default). See docs/cli/user/command-reference.md (polis serve).
	fs.BoolVar(&c.Options.DevMode, "dev", false, "Developer mode")
	choose := func(axis *string, value string) {
		fs.BoolFunc(value, "", func(string) error {
			if *axis != "" {
				return fmt.Errorf("conflicts with --%s", *axis)
			}
			*axis = value
			return nil
		})
	}
	choose(&c.Options.DataMode, DataModeOwner)
	choose(&c.Options.DataMode, DataModeMirror)
	choose(&c.Options.Surface, SurfaceEditor)
	choose(&c.Options.Surface, SurfaceReader)
	return c
}
