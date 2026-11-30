package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// graphFlags is the single set of options graph parses from pflag.
type graphFlags struct {
	critical *bool
	showJSON *bool
}

// bindGraphFlags binds `david graph [--critical] [--json]` (A8) to pflag.
func bindGraphFlags(fs *pflag.FlagSet) *graphFlags {
	return &graphFlags{
		critical: bindBool(fs, "critical", false, "print the critical path"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
	}
}

func newGraphCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "graph",
		Short:         "print the feature dependency graph",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("graph", "pass --critical or --json"))
	fl := bindGraphFlags(cmd.Flags())
	cmd.RunE = verbRun("graph", func(_ *cobra.Command, positional []string) int {
		return runGraphBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runGraph(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newGraphCmd(), args, stdout, stderr)
}

// runGraph is the I/O half of the graph verb. It returns the A8 exit code: 0
// on success, 1 on a refusal (a cycle or a loader finding), 2 when it cannot
// run (bad flag or no workspace). The parent registers this function with the
// dispatcher; register nothing here.
func runGraphBody(fl *graphFlags, positional []string, stdout, stderr io.Writer) int {
	critical, showJSON := fl.critical, fl.showJSON
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david graph: takes no arguments, got %d\nfix: run david graph [--critical] [--json]\n", len(positional))
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david graph: %v\nfix: run david graph inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		fmt.Fprintf(stderr, "david graph: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	g, err := output.BuildGraph(items)
	if err != nil {
		return writeGraphFailure(stdout, *showJSON, err)
	}
	path, err := output.CriticalPath(g)
	if err != nil {
		return writeGraphFailure(stdout, *showJSON, err)
	}

	// --json is the machine surface and already carries the critical path, so
	// it wins when both flags are given.
	if *showJSON {
		b, err := output.GraphJSON(g, path, items)
		if err != nil {
			fmt.Fprintf(stderr, "david graph: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	if *critical {
		fmt.Fprintf(stdout, "critical path (%d): %s\n", len(path), strings.Join(path, " -> "))
		return exitOK
	}
	text, err := output.RenderMermaid(g, items)
	if err != nil {
		return writeGraphFailure(stdout, *showJSON, err)
	}
	fmt.Fprint(stdout, text)
	return exitOK
}

// graphFinding is the A8 error envelope used by graph --json.
type graphFinding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type graphEnvelope struct {
	Schema  int           `json:"schema"`
	Command string        `json:"command"`
	OK      bool          `json:"ok"`
	Error   *graphFinding `json:"error,omitempty"`
}

// writeGraphFailure writes one finding to stdout (A8): JSON for --json, one
// compact text line otherwise. "Cannot run" diagnostics go to stderr instead.
func writeGraphFailure(stdout io.Writer, showJSON bool, err error) int {
	code, message, fix := "graph_error", err.Error(), "run david validate"
	var refusal *output.Refusal
	if errors.As(err, &refusal) {
		code = "dependency_cycle"
		message = refusal.Problem.Message
		fix = refusal.Problem.Fix
	}
	if showJSON {
		b, mErr := json.Marshal(graphEnvelope{
			Schema:  1,
			Command: "graph",
			OK:      false,
			Error:   &graphFinding{Code: code, Message: strings.TrimSpace(message), Fix: fix},
		})
		if mErr != nil {
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitFindings
	}
	fmt.Fprintf(stdout, "error  %s  %s  fix: %s\n", code, strings.TrimSpace(message), fix)
	return exitFindings
}
