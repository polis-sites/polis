// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"errors"
	"flag"
	"reflect"
	"testing"
)

type testFlags struct {
	path, name string
	quiet      bool
}

func testFlagSet(v *testFlags) *flag.FlagSet {
	fs := newFlagSet("post")
	fs.StringVar(&v.path, "path", "", "")
	fs.StringVar(&v.name, "filename", "", "")
	fs.BoolVar(&v.quiet, "quiet", false, "")
	return fs
}

// Flags and arguments come in any order, and "--" ends the flags.
func TestReadArgsTakesFlagsAndArgumentsInAnyOrder(t *testing.T) {
	all := testFlags{path: "/writing/x", name: "y", quiet: true}
	for _, tc := range []struct {
		name string
		args []string
		want testFlags
		rest []string
	}{
		{"flags first", []string{"--path", "/writing/x", "--quiet", "--filename=y", "b.md", "extra.md"}, all, []string{"b.md", "extra.md"}},
		{"flags last", []string{"b.md", "extra.md", "--path", "/writing/x", "--quiet", "--filename=y"}, all, []string{"b.md", "extra.md"}},
		{"flags between", []string{"b.md", "-path", "/writing/x", "-quiet", "extra.md", "--filename", "y"}, all, []string{"b.md", "extra.md"}},
		{"a value that looks like a flag", []string{"b.md", "--filename", "--quiet"}, testFlags{name: "--quiet"}, []string{"b.md"}},
		{"a value that is --", []string{"--filename", "--", "b.md", "--quiet"}, testFlags{name: "--", quiet: true}, []string{"b.md"}},
		{"-- ends the flags", []string{"--quiet", "--", "--path", "-x"}, testFlags{quiet: true}, []string{"--path", "-x"}},
		{"a lone dash is an argument", []string{"-", "--quiet"}, testFlags{quiet: true}, []string{"-"}},
		{"an empty argument is an argument", []string{"", "--quiet"}, testFlags{quiet: true}, []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got testFlags
			rest, err := readArgs(testFlagSet(&got), tc.args, between(1, 2))
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want || !reflect.DeepEqual(rest, tc.rest) {
				t.Errorf("flags %+v, arguments %q; want %+v, %q", got, rest, tc.want, tc.rest)
			}
		})
	}
}

func TestReadArgsRefusesWhatItCannotUse(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"b.md", "--nope"}, "unknown flag: --nope"},
		{[]string{"--nope=1", "b.md"}, "unknown flag: --nope=1"},
		{[]string{"b.md", "---path", "x"}, "unknown flag: ---path"},
		{[]string{"b.md", "--path"}, "--path requires a value"},
		{[]string{"b.md", "c.md"}, "unexpected argument: c.md"},
		{[]string{"b.md", "--", "--nope"}, "unexpected argument: --nope"},
		{[]string{"--quiet"}, "missing argument"},
		{[]string{"b.md", "--quiet=perhaps"}, `invalid boolean value "perhaps" for -quiet: parse error`},
	} {
		var v testFlags
		if _, err := readArgs(testFlagSet(&v), tc.args, exactly(1)); err == nil || err.Error() != tc.want {
			t.Errorf("%q: error %v, want %q", tc.args, err, tc.want)
		}
	}
	var v testFlags
	if _, err := readArgs(testFlagSet(&v), []string{"b.md", "--help"}, exactly(1)); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("--help: %v, want flag.ErrHelp", err)
	}
}
