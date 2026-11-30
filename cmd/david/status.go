package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/status"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// statusFlags is the single set of options status parses from pflag (A8).
type statusFlags struct {
	showJSON *bool
}

// bindStatusFlags binds `david status [--json]` to pflag.
func bindStatusFlags(fs *pflag.FlagSet) *statusFlags {
	return &statusFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON dashboard"),
	}
}

const statusFlagFix = "pass --json"

func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "print the dashboard: counts, progress, reviews, next action and problems",
		Long: "status prints the workspace dashboard: counts by kind and state from the workspace index, " +
			"criteria progress per requirement, requirement progress per feature and per phase, " +
			"pending reviews by severity, the next action chosen by internal/next, and the validate and " +
			"check problem counts. It computes those counts from the same pure rule packages validate and " +
			"check call; it never runs either verb and writes nothing.",
		Example: "  david status\n" +
			"  david status --json",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("status", statusFlagFix))
	fl := bindStatusFlags(cmd.Flags())
	cmd.RunE = verbRun("status", func(_ *cobra.Command, positional []string) int {
		return runStatusBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newStatusCmd(), args, stdout, stderr)
}

// runStatusExit is the adapter the parent registers in cli.go.
func runStatusExit(e env, args []string) int { return runStatus(args, e.Stdout, e.Stderr) }

// runStatusBody is the only I/O in this card. It reads the workspace through
// the shared loader and computes the two problem counts from the same pure
// functions validate and check use; no verb is invoked, no file is written.
func runStatusBody(fl *statusFlags, positional []string, stdout, stderr io.Writer) int {
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david status: takes no arguments, got %d\nfix: run david status [--json]\n", len(positional))
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david status: %v\nfix: run david status inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var cfgErr *workspace.ConfigError
		if errors.As(err, &cfgErr) {
			for _, p := range cfgErr.Problems {
				fmt.Fprintln(stderr, p.String())
			}
			fmt.Fprintln(stderr, "fix: correct .david/config.yaml, then run david status again")
			return exitUsage
		}
		fmt.Fprintf(stderr, "david status: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david status: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	for _, p := range probs {
		// A malformed sibling is a diagnostic, not a refusal: the dashboard
		// still has a parseable envelope and the problems include it.
		fmt.Fprintln(stderr, p.String())
	}

	// validate's count uses validate's own file selection and its pure
	// validator. A failure to read those files is "cannot compute", not a
	// guessed zero.
	validateKnown := true
	validateProblems := 0
	files, err := validateFiles(src, nil)
	if err != nil {
		validateKnown = false
		fmt.Fprintf(stderr, "david status: cannot compute validate problems: %v\n", err)
	} else {
		results, _ := validate.ValidateAll(files)
		for _, r := range results {
			validateProblems += len(r.Problems)
		}
	}

	// The check count is the same finding stream check renders: index, refs,
	// cycles, state gates, approval gates, required sections, the AGENTS.md
	// block and evidence resolution. --rev and --diff are not status flags, so
	// those two optional passes are the only parts of check absent here.
	idx, findings := workspace.BuildIndex(buildRefItems(items, itemFiles(paths)))
	findings = append(findings, workspace.CheckRefs(idx)...)
	findings = append(findings, workspace.CheckCycles(idx)...)
	findings = append(findings, gates.Check(items, ws.Config)...)
	findings = append(findings, gates.CheckApproval(items, ws.Config)...)
	findings = append(findings, checkMissingSections(items, ws.Config)...)
	// The managed block is part of check's stream (A11). It is easy to forget
	// here because it is the only finding that reads a file outside the items,
	// and forgetting it made `status` print 0 warnings where `check` printed 1 -
	// the two verbs disagreeing about the same workspace.
	findings = append(findings, checkAgentsBlock(func(path string) ([]byte, bool) {
		body, readErr := src.Read(path)
		if readErr != nil {
			return nil, false
		}
		return body, true
	}, ws.Config)...)
	findings = append(findings, gates.CheckEvidence(items, func(path string) ([]byte, bool) {
		body, readErr := src.Read(path)
		if readErr != nil {
			return nil, false
		}
		return body, true
	})...)
	findings = workspace.SortFindings(findings)
	checkErrors, checkWarnings := countFindings(findings)

	rep, err := status.Build(status.Input{
		Root:             ws.Root,
		Items:            items,
		Index:            idx,
		Config:           ws.Config,
		Paths:            paths,
		ValidateKnown:    validateKnown,
		ValidateProblems: validateProblems,
		CheckKnown:       true,
		CheckErrors:      checkErrors,
		CheckWarnings:    checkWarnings,
	})
	if err != nil {
		fmt.Fprintf(stderr, "david status: %v\n", err)
		return exitUsage
	}
	if *fl.showJSON {
		b, jsonErr := status.JSON(rep)
		if jsonErr != nil {
			fmt.Fprintf(stderr, "david status: render json: %v\n", jsonErr)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, status.Text(rep))
	return exitOK
}
