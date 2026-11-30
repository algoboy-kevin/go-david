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

// showFlags is the single set of options show parses from pflag.
type showFlags struct {
	body     *bool
	showJSON *bool
	section  *string
	maxChars *int
}

// bindShowFlags binds `david show REF [--body] [--section H] [--max-chars N]
// [--json]` (A8) to pflag. pflag takes "-1" as the value of --max-chars.
func bindShowFlags(fs *pflag.FlagSet) *showFlags {
	return &showFlags{
		body:     bindBool(fs, "body", false, "print the Markdown body"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
		section:  bindString(fs, "section", "", "print only this section of the body"),
		maxChars: bindInt(fs, "max-chars", 0, "bound the printed body to N characters"),
	}
}

func newShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "show",
		Short:         "print one item's detail or body",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("show", "pass --body, --section H, --max-chars N or --json"))
	fl := bindShowFlags(cmd.Flags())
	cmd.RunE = verbRun("show", func(_ *cobra.Command, positional []string) int {
		return runShowBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runShow(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newShowCmd(), args, stdout, stderr)
}

// runShowBody is the I/O half of the show verb. It returns the A8 exit code: 0
// on success, 1 on a refusal (unknown ref or section), 2 when it cannot run (bad
// flag or no workspace).
func runShowBody(fl *showFlags, positional []string, stdout, stderr io.Writer) int {
	body, showJSON, section, maxChars := fl.body, fl.showJSON, fl.section, fl.maxChars
	if len(positional) != 1 {
		fmt.Fprintf(stderr, "david show: expected exactly one REF, got %d\nfix: run david show R14\n", len(positional))
		return exitUsage
	}
	if *maxChars < 0 {
		fmt.Fprintf(stderr, "david show: --max-chars %d is negative\nfix: pass a non-negative character count\n", *maxChars)
		return exitUsage
	}
	ref := positional[0]

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: run david show inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		fmt.Fprintf(stderr, "david show: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	opt := output.ShowOptions{Ref: ref, Body: *body, Section: *section, MaxChars: *maxChars}
	it, err := output.Resolve(ref, items)
	if err != nil {
		showFailure(stdout, *showJSON, "unresolved_ref", err.Error(), "run david list to see valid ids")
		return exitFindings
	}
	text, err := output.Show(it, opt)
	if err != nil {
		showFailure(stdout, *showJSON, "unresolved_section", err.Error(), "run david show REF --body to list the sections")
		return exitFindings
	}

	if *showJSON {
		env := showEnvelope{
			Schema:  1,
			Command: "show",
			OK:      true,
			Ref:     it.ID(),
			Item: &showJSONItem{
				Kind:  it.Kind,
				ID:    it.ID(),
				Title: it.Title(),
				State: it.State(),
			},
		}
		if *body || *section != "" {
			b := text
			env.Body = &b
		}
		b, err := json.Marshal(env)
		if err != nil {
			fmt.Fprintf(stderr, "david show: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, text)
	return exitOK
}

// showError is the A8 finding inside an error envelope.
type showError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// showJSONItem is the item summary in a success envelope.
type showJSONItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
}

// showEnvelope is the schema:1 shape show --json prints.
type showEnvelope struct {
	Schema  int           `json:"schema"`
	Command string        `json:"command"`
	OK      bool          `json:"ok"`
	Ref     string        `json:"ref,omitempty"`
	Item    *showJSONItem `json:"item,omitempty"`
	Body    *string       `json:"body,omitempty"`
	Error   *showError    `json:"error,omitempty"`
}

// showFailure writes one A8 finding: JSON to stdout for --json, compact text
// to stdout otherwise. "cannot run" diagnostics go to stderr, not here.
func showFailure(stdout io.Writer, showJSON bool, code, message, fix string) {
	if showJSON {
		b, err := json.Marshal(showEnvelope{
			Schema:  1,
			Command: "show",
			OK:      false,
			Error:   &showError{Code: code, Message: message, Fix: fix},
		})
		if err != nil {
			return
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return
	}
	fmt.Fprintf(stdout, "error  %s  %s  fix: %s\n", code, strings.TrimSpace(message), fix)
}
