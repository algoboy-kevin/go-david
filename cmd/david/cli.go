package main

import (
	"errors"
	"fmt"
	"io"
)

// exit codes (A8): 0 success, 1 findings or refusal, 2 cannot run / bad usage
const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
)

// cliError is the typed error every verb returns. run turns it into stderr text + an exit code.
type cliError struct {
	Code int    // exitFindings or exitUsage
	Msg  string // one line, no trailing newline
	Fix  string // optional one line; printed as "fix: <Fix>" on the next line
}

func (e *cliError) Error() string { return e.Msg }

func usageErrorf(format string, a ...any) *cliError {
	return &cliError{Code: exitUsage, Msg: fmt.Sprintf(format, a...)}
}

// env is what a verb may touch: no verb may use os.Stdout/os.Stderr/os.Args directly.
type env struct {
	Stdout io.Writer
	Stderr io.Writer
}

type verb struct {
	Name    string
	Summary string // one line for the usage list
	Run     func(e env, args []string) error
	// RunExit is the A8 exit-code form (0 success, 1 refusal or findings,
	// 2 cannot run / bad usage). A verb sets exactly one of Run and RunExit.
	RunExit func(e env, args []string) int
}

// verbs returns the registered verbs, in the order they appear in usage.
func verbs() []verb {
	return []verb{
		{Name: "check", Summary: "check references, duplicate IDs and dependency cycles", RunExit: runCheckExit},
		{Name: "graph", Summary: "print the feature dependency graph", RunExit: runGraphExit},
		{Name: "init", Summary: "create the workspace skeleton and config", RunExit: runInitExit},
		{Name: "list", Summary: "print one line per item", RunExit: runListExit},
		{Name: "new", Summary: "scaffold one item with the next free ID", RunExit: runNewExit},
		{Name: "review", Summary: "print pending reviews or one review's detail", RunExit: runReviewExit},
		{Name: "show", Summary: "print one item's detail or body", RunExit: runShowExit},
		{Name: "trace", Summary: "print the connected tree for one item", RunExit: runTraceExit},
		{Name: "validate", Summary: "check item files against their schema", Run: runValidate},
		{Name: "version", Summary: "print the version", Run: runVersion},
	}
}

// runGraphExit adapts graph to the dispatcher's env.
func runGraphExit(e env, args []string) int { return runGraph(args, e.Stdout, e.Stderr) }

// runListExit adapts an int-returning verb to the dispatcher's env.
func runListExit(e env, args []string) int { return runList(args, e.Stdout, e.Stderr) }

// runShowExit adapts show to the dispatcher's env.
func runShowExit(e env, args []string) int { return runShow(args, e.Stdout, e.Stderr) }

func writeUsage(w io.Writer) {
	fmt.Fprintln(w, "david - manage a project's product documents as files")
	fmt.Fprintln(w, "usage: david <command> [flags] [arguments]")
	fmt.Fprintln(w, "commands:")
	for _, v := range verbs() {
		fmt.Fprintf(w, "  %-9s %s\n", v.Name, v.Summary)
	}
	fmt.Fprintln(w, "run 'david <command> --help' for a command's flags")
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stderr)
		return exitUsage
	}

	name := args[0]
	switch name {
	case "--help", "-h", "help":
		writeUsage(stdout)
		return exitOK
	}

	for _, v := range verbs() {
		if v.Name != name {
			continue
		}
		if v.RunExit != nil {
			return v.RunExit(env{Stdout: stdout, Stderr: stderr}, args[1:])
		}
		err := v.Run(env{Stdout: stdout, Stderr: stderr}, args[1:])
		if err == nil {
			return exitOK
		}
		var ce *cliError
		if errors.As(err, &ce) {
			fmt.Fprintf(stderr, "david %s: %s\n", name, ce.Msg)
			if ce.Fix != "" {
				fmt.Fprintf(stderr, "fix: %s\n", ce.Fix)
			}
			return ce.Code
		}
		fmt.Fprintf(stderr, "david %s: %v\n", name, err)
		return exitFindings
	}

	fmt.Fprintf(stderr, "david: unknown command %q\n", name)
	fmt.Fprintln(stderr, "fix: run 'david --help' for the list of commands")
	return exitUsage
}
