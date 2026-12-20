// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// ⭐ EVERY COMMAND READS ITS COMMAND LINE THROUGH parseArgs (or readArgs, its
// half that returns the error). The rules are the same everywhere:
//
//   - flags and arguments come in any order: `polis post a.md --license open`
//     is `polis post --license open a.md`;
//   - "--" ends the flags, so an argument that starts with "-" goes after it;
//   - each command says how many arguments it takes, and one too many, one too
//     few, an unknown flag or a flag without its value is a usage error. ⛔
//     Nothing typed is ever silently ignored: a dropped --license once
//     published a post under terms its author had not chosen;
//   - a usage error goes through usageError: text on stderr, or under --json
//     the invalid_request envelope. Either way exit 1, and nothing was done.
//
// TestEveryCommandReadsItsWholeCommandLine runs every command the dispatcher
// and the command list name against these rules.

// argCount is how many arguments a command takes, flags aside.
type argCount struct{ min, max int }

// noArgs is a command that takes flags only.
var noArgs = argCount{0, 0}

func exactly(n int) argCount        { return argCount{n, n} }
func between(min, max int) argCount { return argCount{min, max} }

// atLeast is for a command whose last argument may be several words.
func atLeast(n int) argCount { return argCount{n, int(^uint(0) >> 1)} }

// parseArgs reads args into fs and returns the arguments that are not flags.
// It ends the run on a usage error, and prints the help when asked for it.
// synopsis is what follows the command's name (fs's) in its usage line.
func parseArgs(fs *flag.FlagSet, args []string, count argCount, synopsis string) []string {
	rest, err := readArgs(fs, args, count)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(fs)
	}
	if err != nil {
		usageError(err, fs.Name(), synopsis)
	}
	return rest
}

// printHelp prints fs's help on stdout and ends the run.
func printHelp(fs *flag.FlagSet) {
	fs.SetOutput(os.Stdout)
	fs.Usage()
	os.Exit(0)
}

// plainArgs is parseArgs for a command that has no flags of its own.
func plainArgs(name string, args []string, count argCount, synopsis string) []string {
	return parseArgs(newFlagSet(name), args, count, synopsis)
}

// serverBinary is the web app's own binary, which is run by its own name, not
// as a polis command.
const serverBinary = "polis-server"

// usageError ends a run whose command line is wrong, naming the problem and
// the command's usage line.
func usageError(err error, name, synopsis string) {
	if name != serverBinary {
		name = "polis " + name
	}
	exitErrorCode(codeInvalidRequest, "%v\nUsage: %s", err, strings.TrimSpace(name+" "+synopsis))
}

// readArgs is parseArgs without the exit. The standard flag package stops at
// the first argument that is not a flag, so it is given one flag at a time.
func readArgs(fs *flag.FlagSet, args []string, count argCount) ([]string, error) {
	// The package prints its own complaint and usage; the caller says it once.
	out, usage := fs.Output(), fs.Usage
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	defer func() { fs.SetOutput(out); fs.Usage = usage }()

	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		one := args[i : i+1]
		if f := fs.Lookup(name); f == nil {
			if name != "h" && name != "help" {
				return nil, fmt.Errorf("unknown flag: %s", a)
			}
		} else if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !hasValue && (!ok || !b.IsBoolFlag()) {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", a)
			}
			one = args[i : i+2]
			i++
		}
		if err := fs.Parse(one); err != nil {
			return nil, err
		}
	}
	if len(rest) < count.min {
		return nil, errors.New("missing argument")
	}
	if len(rest) > count.max {
		return nil, fmt.Errorf("unexpected argument: %s", rest[count.max])
	}
	return rest, nil
}

// ParseArgs is parseArgs for a command line that is read outside this package:
// the bundled binary's serve, and polis-server's own. It takes the global --json itself, since such a
// command does not come through Execute.
func ParseArgs(fs *flag.FlagSet, args []string, synopsis string) {
	currentCommand = fs.Name()
	var own []string
	for i, a := range args {
		if a == "--" {
			own = append(own, args[i:]...)
			break
		}
		if a == "--json" {
			jsonOutput = true
			continue
		}
		own = append(own, a)
	}
	parseArgs(fs, own, noArgs, synopsis)
}
