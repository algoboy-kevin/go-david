package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// newGraphFlagSet builds the flag set for `david graph [--critical] [--json]`
// (A8). graph takes no positional arguments.
func newGraphFlagSet() (*flag.FlagSet, *bool, *bool) {
	fs := flag.NewFlagSet("graph", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	critical := fs.Bool("critical", false, "print the critical path")
	showJSON := fs.Bool("json", false, "print one schema:1 JSON object")
	return fs, critical, showJSON
}

// runGraph is the I/O half of the graph verb. It returns the A8 exit code: 0
// on success, 1 on a refusal (a cycle or a loader finding), 2 when it cannot
// run (bad flag or no workspace). The parent registers this function with the
// dispatcher; register nothing here.
func runGraph(args []string, stdout, stderr io.Writer) int {
	fs, critical, showJSON := newGraphFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(stdout)
			_ = fs.Parse([]string{"--help"})
			return exitOK
		}
	}
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "david graph: %v\nfix: pass --critical or --json\n", err)
		return exitUsage
	}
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
