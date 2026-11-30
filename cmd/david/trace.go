package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// traceFlags is the single set of options trace parses from pflag.
type traceFlags struct{ showJSON *bool }

// bindTraceFlags binds `david trace REF [--json]` (A8) to pflag.
func bindTraceFlags(fs *pflag.FlagSet) *traceFlags {
	return &traceFlags{showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object")}
}

func newTraceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "trace",
		Short:         "print the connected tree for one item",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("trace", "pass --json, or exactly one REF such as R14"))
	fl := bindTraceFlags(cmd.Flags())
	cmd.RunE = verbRun("trace", func(_ *cobra.Command, positional []string) int {
		return runTraceBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runTrace(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newTraceCmd(), args, stdout, stderr)
}

// runTraceBody is the I/O half of the trace verb. It returns the A8 exit code:
// 0 on success, 1 on a refusal, 2 when it cannot run.
func runTraceBody(fl *traceFlags, positional []string, stdout, stderr io.Writer) int {
	showJSON := fl.showJSON
	if len(positional) != 1 {
		fmt.Fprintf(stderr, "david trace: expected exactly one REF, got %d\nfix: run david trace R14\n", len(positional))
		return exitUsage
	}
	ref := positional[0]

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david trace: %v\nfix: run david trace inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		fmt.Fprintf(stderr, "david trace: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	nodes, ev, err := output.BuildTrace(ref, items)
	if err != nil {
		traceFailure(stdout, *showJSON, "unresolved_ref", err.Error(), "run david list to see valid ids")
		return exitFindings
	}

	if *showJSON {
		b, err := output.TraceJSON(ref, nodes, ev)
		if err != nil {
			fmt.Fprintf(stderr, "david trace: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, output.RenderTrace(nodes))
	return exitOK
}

// runTraceExit adapts trace to the verb.RunExit signature in cli.go. The
// parent registers it; no registration happens in this file.
func runTraceExit(e env, args []string) int { return runTrace(args, e.Stdout, e.Stderr) }

// traceFailure is the A8 finding inside an error envelope: JSON on stdout for
// --json, compact text on stdout otherwise. "Cannot run" diagnostics go to
// stderr, not here.
type traceError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type traceFailureEnvelope struct {
	Schema  int         `json:"schema"`
	Command string      `json:"command"`
	OK      bool        `json:"ok"`
	Error   *traceError `json:"error,omitempty"`
}

func traceFailure(stdout io.Writer, useJSON bool, code, message, fix string) {
	if useJSON {
		b, err := json.Marshal(traceFailureEnvelope{
			Schema:  1,
			Command: "trace",
			OK:      false,
			Error:   &traceError{Code: code, Message: strings.TrimSpace(message), Fix: fix},
		})
		if err != nil {
			return
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return
	}
	fmt.Fprintf(stdout, "error  %s  %s  fix: %s\n", code, strings.TrimSpace(message), fix)
}
