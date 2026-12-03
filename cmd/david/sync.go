package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/algoboy-kevin/go-david/internal/cards"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// syncFlags is the single set of options sync parses from pflag (A8).
type syncFlags struct {
	cards    *string
	showJSON *bool
	gate     *bool
}

// bindSyncFlags binds `david sync --cards FILE|- [--json] [--gate]` to pflag.
func bindSyncFlags(fs *pflag.FlagSet) *syncFlags {
	return &syncFlags{
		cards:    bindString(fs, "cards", "", "read the cards JSON from FILE, or from stdin when FILE is -"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
		gate:     bindBool(fs, "gate", false, "exit 1 when a candidate card cites no item or an unknown item"),
	}
}

const syncFlagFix = "pass --cards FILE or --cards -, and optionally --json or --gate"

func newSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "compare stored states with cards and print read-only proposals",
		Long: "sync reads cards JSON, applies the workspace's\n" +
			"active_card_statuses mapping and prints what each card implies, the\n" +
			"proposed state moves and the reconcile block. It writes nothing: a\n" +
			"card can move an item towards in_progress or a done candidate only,\n" +
			"and verified always stays a check gate.\n\n" +
			"Two input shapes are accepted, and they mean the same document:\n" +
			"  [{\"id\":\"GD-1\",\"status\":\"ready\",\"body\":\"product: R8\"}]\n" +
			"  {\"schema\":1,\"cards\":[{\"id\":\"GD-1\",\"status\":\"ready\",\"body\":\"product: R8\"}]}\n" +
			"The bare array is what `hermes kanban list --json` emits. Only the\n" +
			"`product:` line in a card body is parsed (bare F#/R# ids, space\n" +
			"separated). Which status counts as active comes from\n" +
			"active_card_statuses in .david/config.yaml; unknown top-level keys are\n" +
			"rejected, extra keys on a card are ignored.\n\n" +
			"--gate turns a candidate card with no product citation into exit 1;\n" +
			"the reconcile and the writes are identical without it.",
		Example: "  david sync --cards cards.json\n" +
			"  david sync --cards - --json\n" +
			"  david sync --cards - --gate",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("sync", syncFlagFix))
	fl := bindSyncFlags(cmd.Flags())
	cmd.RunE = verbRun("sync", func(_ *cobra.Command, positional []string) int {
		return runSyncBody(fl, positional, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

// runSync is the injectable I/O entry point. Unlike executeCommand it keeps
// the supplied reader: --cards - must read injected stdin, never os.Stdin.
func runSync(args []string, stdout, stderr io.Writer, stdin io.Reader) int {
	cmd := newSyncCmd()
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if stdin != nil {
		cmd.SetIn(stdin)
	}
	cmd.SetArgs(normalizeLegacyFlags(cmd, args))
	if err := cmd.Execute(); err != nil {
		return reportError(stderr, err)
	}
	return exitOK
}

// runSyncExit is the adapter for an env-based caller. The parent registers
// newSyncCmd() in cli.go; it does not need this adapter.
func runSyncExit(e env, args []string, stdin io.Reader) int {
	return runSync(args, e.Stdout, e.Stderr, stdin)
}

// runSyncBody is the only I/O in this verb. Exit codes follow A8: 0 success,
// 1 a finding (a card cites an item that is not in the workspace), 2 cannot
// run (bad flags, unreadable/invalid card input, missing workspace).
func runSyncBody(fl *syncFlags, positional []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david sync: takes no arguments, got %d\nfix: run david sync --cards FILE or --cards -\n", len(positional))
		return exitUsage
	}
	path := *fl.cards
	if path == "" {
		fmt.Fprintf(stderr, "david sync: --cards is required\nfix: pass --cards FILE or --cards -\n")
		return exitUsage
	}

	var data []byte
	var err error
	if path == "-" {
		if stdin == nil {
			fmt.Fprintf(stderr, "david sync --cards -: no input reader\nfix: pass --cards FILE instead\n")
			return exitUsage
		}
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		fmt.Fprintf(stderr, "david sync --cards %s: read cards: %v\nfix: pass a readable card file or use --cards -\n", path, err)
		return exitUsage
	}

	doc, err := cards.Parse(data)
	if err != nil {
		fmt.Fprintf(stderr, "david sync --cards %s: %v\nfix: pass a cards array or one JSON object with schema 1\n", describeCards(path), err)
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david sync: %v\nfix: run david sync inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var cfgErr *workspace.ConfigError
		if errors.As(err, &cfgErr) {
			for _, p := range cfgErr.Problems {
				fmt.Fprintln(stderr, p.String())
			}
			fmt.Fprintln(stderr, "fix: correct .david/config.yaml, then run david sync again")
			return exitUsage
		}
		fmt.Fprintf(stderr, "david sync: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	stored := storedStates(items)
	active := func(status string) bool { return cards.IsActive(status, ws.Config.ActiveCardStatuses) }
	report := cards.Analyze(doc, stored, active)

	failCode, failMessage, failFix, failed := cards.Failure(report)
	gateOnly := false
	if !failed && *fl.gate {
		failCode, failMessage, failFix, failed = cards.GateFailure(report)
		gateOnly = failed
	}
	if failed {
		if *fl.showJSON {
			b, jerr := cards.RenderFailure(failCode, failMessage, failFix)
			if jerr != nil {
				fmt.Fprintf(stderr, "david sync: render json: %v\n", jerr)
				return exitUsage
			}
			fmt.Fprintf(stdout, "%s\n", b)
		} else {
			fmt.Fprint(stdout, cards.RenderText(report))
			if gateOnly {
				// The report has no line for a card with no citation, so
				// --gate names the finding after the reconcile block.
				fmt.Fprintf(stdout, "error  %s  %s  fix: %s\n", failCode, failMessage, failFix)
			}
		}
		return exitFindings
	}

	if *fl.showJSON {
		b, jerr := cards.RenderJSON(report)
		if jerr != nil {
			fmt.Fprintf(stderr, "david sync: render json: %v\n", jerr)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
	} else {
		fmt.Fprint(stdout, cards.RenderText(report))
	}
	return exitOK
}

// describeCards keeps the unreadable-file diagnostic readable for stdin.
func describeCards(path string) string {
	if path == "-" {
		return "stdin"
	}
	return path
}

// storedStates is the adapter from the shared loader to the pure analyzer.
// Items are visited in slice order; the analyzer never iterates this map.
func storedStates(items output.Items) map[string]string {
	stored := make(map[string]string)
	for _, r := range items.Requirements {
		stored[r.ID] = string(r.State)
		for _, c := range r.Criteria {
			stored[c.ID] = string(c.State)
		}
	}
	for _, f := range items.Features {
		stored[f.ID] = string(f.State)
	}
	for _, s := range items.Specs {
		stored[s.ID] = string(s.State)
	}
	for _, v := range items.Reviews {
		stored[v.ID] = string(v.State)
	}
	for _, d := range items.Documents {
		stored[d.ID] = string(d.State)
	}
	return stored
}
