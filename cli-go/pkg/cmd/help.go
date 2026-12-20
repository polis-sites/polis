// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"flag"
	"fmt"
	"strings"
)

// ⭐ EVERY COMMAND'S --help PRINTS HELP, AND DOES NOTHING ELSE.
//
// Before this, -h and --help reached each handler, which made of them what it
// could: some printed their flags under the internal name ("Usage of
// publish:"), rotate-key printed an empty usage, validate and about ran, and
// `comment draft --help` made a draft. Execute now asks commandHelp first:
//
//   - a command with a fuller help of its own (branch, clone, mcp, serve,
//     recover) still prints it;
//   - a command that parses its flags with newFlagSet prints its lines from
//     the command list followed by its options, then exits;
//   - a command with subcommands prints its own usage page;
//   - any other command prints its lines from the command list (usageText).
//
// TestEveryCommandPrintsHelpAndDoesNothingElse runs every command with --help.

// ownHelpCommands print a fuller help of their own when given --help.
var ownHelpCommands = map[string]bool{
	"branch": true, "clone": true, "mcp": true, "serve": true, "recover": true,
}

// flagHelpCommands parse their flags with newFlagSet before doing anything,
// so their --help is the flag set's: their lines and their options.
var flagHelpCommands = map[string]bool{
	"init": true, "render": true, "post": true, "republish": true, "discover": true,
	"rebuild": true, "rotate-key": true, "unpublish": true, "notifications": true,
	"register": true, "unregister": true, "license": true, "did": true,
}

// groupUsage prints the usage page of a command with subcommands.
var groupUsage = map[string]func(){
	"comment":    printCommentUsage,
	"blessing":   printBlessingUsage,
	"dm":         printDMUsage,
	"tag":        printTagUsage,
	"attest":     printAttestUsage,
	"projection": printProjectionUsage,
	"actor":      printActorUsage,
}

// helpRequested is set when the command line asks for help, and helpWords to
// the words naming the command asked about ("notifications list").
var (
	helpRequested bool
	helpWords     []string
)

// wantsHelp reports whether args ask for help: -h or --help before any "--".
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

// commandWords is the command and the words after it up to the first flag:
// the most specific name the help could be for.
func commandWords(command string, args []string) []string {
	words := []string{command}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			break
		}
		words = append(words, a)
	}
	return words
}

// commandHelp prints the help for command when args ask for it, and reports
// whether it did (the caller then exits). A command whose own parsing prints
// its help is left to do so.
func commandHelp(command string, args []string) bool {
	if !wantsHelp(args) {
		return false
	}
	helpRequested = true
	helpWords = commandWords(command, args)
	switch command {
	case "help", "--help", "-h":
		return false // the whole command list
	}
	if ownHelpCommands[command] || flagHelpCommands[command] {
		return false
	}
	if usage, ok := groupUsage[command]; ok {
		usage()
		return true
	}
	lines := usageLinesFor(helpWords)
	if lines == "" {
		exitUsage(fmt.Sprintf("Unknown command: %s", command), printUsage)
	}
	fmt.Print("Usage:\n" + lines)
	return true
}

// usageLinesFor returns the lines of the command list (usageText) for the
// longest prefix of words that has any, each entry with its continuation
// lines; "" when no prefix has one.
func usageLinesFor(words []string) string {
	for n := len(words); n > 0; n-- {
		if out := usageLinesExact(strings.Join(words[:n], " ")); out != "" {
			return out
		}
	}
	return ""
}

func usageLinesExact(name string) string {
	prefix := "  polis " + name
	var b strings.Builder
	in := false
	for _, line := range strings.Split(usageText, "\n") {
		if line == "Examples:" {
			break // the examples are not the command's usage
		}
		switch {
		case strings.HasPrefix(line, prefix) && (len(line) == len(prefix) || line[len(prefix)] == ' '):
			in = true
		case in && strings.HasPrefix(line, "    "):
			// a continuation of the entry (its description, or init's flags)
		default:
			in = false
		}
		if in {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// newFlagSet is flag.NewFlagSet for a command: name is the command as typed,
// and its help is the command's lines from the command list, then its options,
// unless the command sets a fuller Usage. parseArgs reads the command line
// into it.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		words := helpWords
		if len(words) == 0 {
			words = strings.Fields(name)
		}
		out := fs.Output()
		lines := usageLinesFor(words)
		if lines == "" {
			lines = "  polis " + name + "\n"
		}
		fmt.Fprint(out, "Usage:\n"+lines)
		hasFlags := false
		fs.VisitAll(func(*flag.Flag) { hasFlags = true })
		if hasFlags {
			fmt.Fprintln(out, "\nOptions:")
			fs.PrintDefaults()
		}
	}
	return fs
}
