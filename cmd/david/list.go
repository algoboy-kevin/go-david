package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// listFlags is the single set of options list parses from pflag.
type listFlags struct {
	phase    *string
	state    *string
	nextID   *bool
	showJSON *bool
}

// bindListFlags binds `david list [KIND] [--phase P] [--state S] [--next-id]
// [--json]` (A8) to pflag.
func bindListFlags(fs *pflag.FlagSet) *listFlags {
	return &listFlags{
		phase:    bindString(fs, "phase", "", "show only items in this phase"),
		state:    bindString(fs, "state", "", "show only items in this state"),
		nextID:   bindBool(fs, "next-id", false, "print the next free ID for KIND"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
	}
}

func newListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "list",
		Short:         "print one line per item",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("list", ""))
	fl := bindListFlags(cmd.Flags())
	cmd.RunE = verbRun("list", func(_ *cobra.Command, positional []string) int {
		return runListBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runList(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newListCmd(), args, stdout, stderr)
}

// runListBody is the I/O half of the list verb: it finds the workspace, reads and
// decodes the item files (loadItems, shared with show), then prints the pure
// result.
func runListBody(fl *listFlags, positional []string, stdout, stderr io.Writer) int {
	phase, state, nextID, showJSON := fl.phase, fl.state, fl.nextID, fl.showJSON
	if len(positional) > 1 {
		fmt.Fprintln(stderr, "david list: expected at most one KIND")
		fmt.Fprintln(stderr, "fix: use david list [R|F|S|REV|DOC]")
		return exitUsage
	}
	kind := output.Kind("")
	if len(positional) == 1 {
		kind = output.Kind(positional[0])
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david list: %v\n", err)
		fmt.Fprintln(stderr, "fix: run david list inside a git repository")
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		var ce *workspace.ConfigError
		if errors.As(err, &ce) {
			fmt.Fprintln(stderr, ce.Error())
			fmt.Fprintln(stderr, "fix: fix .david/config.yaml and run david list again")
		} else {
			fmt.Fprintln(stderr, err)
			fmt.Fprintln(stderr, "fix: run david init in this repository first")
		}
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	opt := output.Options{Kind: kind, Phase: *phase, State: *state, NextID: *nextID}
	if *showJSON {
		b, err := output.JSON(items, opt)
		if err != nil {
			return writeListError(stderr, err)
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	text, err := output.List(items, opt)
	if err != nil {
		return writeListError(stderr, err)
	}
	fmt.Fprint(stdout, text)
	return exitOK
}

func writeListError(stderr io.Writer, err error) int {
	var refusal *output.Refusal
	if errors.As(err, &refusal) {
		fmt.Fprintln(stderr, refusal.Problem.String())
		if refusal.Problem.Fix != "" {
			fmt.Fprintf(stderr, "fix: %s\n", refusal.Problem.Fix)
		}
		if refusal.Usage {
			return exitUsage
		}
		return exitFindings
	}
	fmt.Fprintf(stderr, "david list: %v\n", err)
	return exitFindings
}
