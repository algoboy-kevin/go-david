package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// newTraceFlagSet builds the flag set for `david trace REF [--json]` (A8).
func newTraceFlagSet() (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet("trace", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	showJSON := fs.Bool("json", false, "print one schema:1 JSON object")
	return fs, showJSON
}

// runTrace is the I/O half of the trace verb: it finds the workspace, loads the
// items with the shared loader, then prints the pure tree. It returns the A8
// exit code: 0 on success, 1 on a refusal (unknown ref or loader finding), 2
// when it cannot run (bad flag or no workspace). The parent registers this
// function with the dispatcher; this file registers nothing itself.
func runTrace(args []string, stdout, stderr io.Writer) int {
	fs, showJSON := newTraceFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(stdout)
			_ = fs.Parse([]string{"--help"})
			return exitOK
		}
	}

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "david trace: %v\nfix: pass --json, or exactly one REF such as R14\n", err)
		return exitUsage
	}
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
