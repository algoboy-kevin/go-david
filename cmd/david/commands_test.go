package main

import (
	"bytes"
	"sort"
	"strings"
	"testing"
)

// The no-moving-parts test discovers verbs by parsing `david --help`, which
// means a command that cobra hides would silently escape the hermetic coverage.
// This closes that hole from the other side: the root command tree and the help
// text must name the same set, so adding a verb cannot make it invisible.
func TestHelpListsEveryCommandInTheTree(t *testing.T) {
	var out, errb bytes.Buffer
	root := newRootCmd(&out, &errb)

	var inTree []string
	for _, c := range root.Commands() {
		if c.Name() == "help" && c.Deprecated != "" {
			continue
		}
		inTree = append(inTree, c.Name())
	}
	sort.Strings(inTree)

	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("david --help: %v (stderr %q)", err, errb.String())
	}

	var inHelp []string
	in := false
	for _, line := range strings.Split(out.String(), "\n") {
		if line == "Available Commands:" {
			in = true
			continue
		}
		if in {
			if strings.TrimSpace(line) == "" {
				break
			}
			inHelp = append(inHelp, strings.Fields(line)[0])
		}
	}
	sort.Strings(inHelp)

	if strings.Join(inTree, ",") != strings.Join(inHelp, ",") {
		t.Errorf("root tree [%s] and help [%s] disagree: a verb in one is invisible in the other",
			strings.Join(inTree, " "), strings.Join(inHelp, " "))
	}
	if len(inTree) < 10 {
		t.Errorf("only %d commands in the root tree; the enumeration is not working", len(inTree))
	}
}
