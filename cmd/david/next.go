package main

import (
	"fmt"
	"io"

	"github.com/algoboy-kevin/go-david/internal/next"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// nextFlags is the single set of options next parses from pflag (A8).
type nextFlags struct {
	showJSON *bool
	limit    *int
	phase    *string
}

// bindNextFlags binds `david next [--json] [--limit N] [--phase P]` to pflag.
// --limit is the number of ordered actions to print; --phase restricts the
// requirements considered to one phase.
func bindNextFlags(fs *pflag.FlagSet) *nextFlags {
	return &nextFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object with the action, item, reasons, files to read and fixed steps"),
		limit:    bindInt(fs, "limit", 1, "print at most N actions in rule order (1 to 100, default 1)"),
		phase:    bindString(fs, "phase", "", "consider only requirements in this phase, as written in their state files"),
	}
}

func newNextCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "next",
		Short: "print the next action, why, which files to read and the fixed steps",
		Long: "next chooses one action by rule from the stored states, links, needs, priorities, phase and open reviews.\n" +
			"It is advice and writes nothing: a pending review that requires approval and holds the top candidate is shown as user_review; " +
			"otherwise eligible requirements are ordered must, should, could, then by lowest numeric ID. " +
			"An item with blocked: true, unmet needs or a pending approval review is never offered.",
		Example: "  david next\n" +
			"  david next --json\n" +
			"  david next --phase v0.1 --limit 3",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("next", "pass --json, --limit N or --phase P"))
	fl := bindNextFlags(cmd.Flags())
	cmd.RunE = verbRun("next", func(_ *cobra.Command, positional []string) int {
		return runNextBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runNext(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newNextCmd(), args, stdout, stderr)
}

// runNextExit is the adapter the parent registers in cli.go.
func runNextExit(e env, args []string) int { return runNext(args, e.Stdout, e.Stderr) }

// runNextBody is the only I/O in this card: it finds the workspace, loads the
// decoded items with the shared loader, collects workspace paths for the read
// field, then prints the pure engine's text or JSON. next is advice, so its
// answer always exits 0; only bad usage or a missing workspace exits 2.
func runNextBody(fl *nextFlags, positional []string, stdout, stderr io.Writer) int {
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david next: takes no arguments, got %d\nfix: run david next [--json] [--limit N] [--phase P]\n", len(positional))
		return exitUsage
	}
	limit := *fl.limit
	if limit < 1 || limit > 100 {
		fmt.Fprintf(stderr, "david next: --limit %d is outside 1..100\nfix: pass a whole number from 1 to 100\n", limit)
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david next: %v\nfix: run david next inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		fmt.Fprintf(stderr, "david next: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david next: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	for _, p := range probs {
		// Malformed siblings are diagnostics, not a refusal: advice still
		// exits 0, and the stdout envelope is still parseable.
		fmt.Fprintln(stderr, p.String())
	}

	in := next.Input{
		Requirements: items.Requirements,
		Features:     items.Features,
		Specs:        items.Specs,
		Reviews:      items.Reviews,
		Paths:        paths,
		DocsRoot:     ws.Config.DocsRoot,
	}
	results, err := next.Decide(in, next.Options{Phase: *fl.phase, Limit: limit})
	if err != nil {
		fmt.Fprintf(stderr, "david next: %v\nfix: pass a positive --limit no greater than 100\n", err)
		return exitUsage
	}
	if *fl.showJSON {
		b, err := next.JSON(results, limit)
		if err != nil {
			fmt.Fprintf(stderr, "david next: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, next.Text(results))
	return exitOK
}
