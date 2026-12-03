package main

import (
	"errors"
	"fmt"
	"sort"

	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// validateFlags is the single set of options validate parses from pflag.
type validateFlags struct {
	showJSON *bool
	format   *string
}

// bindValidateFlags binds `david validate [paths...] [--json] [--format github]`
// (A8) to pflag.
func bindValidateFlags(fs *pflag.FlagSet) *validateFlags {
	return &validateFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
		format:   bindString(fs, "format", "text", "output format: text or github"),
	}
}

func newValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "validate",
		Short:         "check item files against their schema",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("validate", ""))
	fl := bindValidateFlags(cmd.Flags())
	cmd.RunE = verbRunErr("validate", func(c *cobra.Command, positional []string) error {
		return runValidateBody(fl, env{Stdout: c.OutOrStdout(), Stderr: c.ErrOrStderr()}, positional)
	})
	return cmd
}

func runValidate(e env, args []string) error {
	code := executeCommand(newValidateCmd(), args, e.Stdout, e.Stderr)
	if code == exitOK {
		return nil
	}
	return &exitStatus{code: code}
}

// runValidateBody is the I/O half of the validate verb: it finds the files, reads
// them and prints the pure result. With no paths it validates every item file
// in the workspace; with paths it validates exactly those.
func runValidateBody(fl *validateFlags, e env, positional []string) error {
	showJSON, format := fl.showJSON, fl.format
	switch *format {
	case "text":
	case "github":
		// Render through the renderer check shares; text and JSON paths below
		// are unchanged, so their goldens stay byte-identical.
	default:
		return &cliError{Code: exitUsage, Msg: fmt.Sprintf("unknown --format %q", *format), Fix: "use --format text or --format github"}
	}

	src, err := NewSource(".")
	if err != nil {
		return &cliError{Code: exitUsage, Msg: err.Error(), Fix: "run david validate inside a git repository"}
	}
	files, err := validateFiles(src, positional)
	if err != nil {
		return err
	}

	results, failed := validate.ValidateAll(files)
	if *showJSON {
		b, err := validate.JSON(results)
		if err != nil {
			return fmt.Errorf("render validate json: %w", err)
		}
		fmt.Fprintf(e.Stdout, "%s\n", b)
	} else if *format == "github" {
		// Every validation problem is an error annotation on its file; the
		// code is internal only because workflow commands do not print it.
		findings := make([]workspace.Finding, 0)
		for _, r := range results {
			for _, p := range r.Problems {
				message := p.Message
				if p.Field != "" {
					message = p.Field + ": " + message
				}
				message += " | fix: " + p.Fix
				findings = append(findings, workspace.Finding{
					Code: "schema_validation", Severity: workspace.SevError,
					File: p.Path, Field: p.Field, Message: message, Fix: p.Fix,
				})
			}
		}
		fmt.Fprint(e.Stdout, output.Annotations(findings))
	} else {
		fmt.Fprint(e.Stdout, validate.Text(results))
	}

	if failed > 0 {
		// In github format the annotations are the whole output: check's
		// contract is that workflow commands are the only lines on stdout.
		if *format == "github" && !*showJSON {
			return &exitStatus{exitFindings}
		}
		return &cliError{
			Code: exitFindings,
			Msg:  fmt.Sprintf("%d of %d files failed validation", failed, len(results)),
			Fix:  "fix each listed problem and run david validate again",
		}
	}
	return nil
}

// validateFiles turns the command's arguments into the bytes the pure
// validator takes. Paths stay repo-relative, sorted, and every read error is a
// "cannot run" (exit 2) rather than a finding.
func validateFiles(src source.Source, paths []string) ([]validate.File, error) {
	var names []string
	if len(paths) == 0 {
		if _, err := workspace.Find(src, "."); err != nil {
			var ce *workspace.ConfigError
			if errors.As(err, &ce) {
				return nil, &cliError{Code: exitUsage, Msg: ce.Error(), Fix: "fix .david/config.yaml and run david validate again"}
			}
			return nil, &cliError{
				Code: exitUsage,
				Msg:  err.Error(),
				Fix:  "run david init in this repository, or pass the files to validate",
			}
		}
		all, err := src.List()
		if err != nil {
			return nil, &cliError{Code: exitUsage, Msg: fmt.Sprintf("list workspace: %v", err), Fix: "check the workspace is readable"}
		}
		for _, p := range all {
			if _, ok := validate.KindFor(p); ok {
				names = append(names, p)
			}
		}
	} else {
		for _, p := range paths {
			clean, err := source.Clean(p)
			if err != nil {
				return nil, &cliError{Code: exitUsage, Msg: fmt.Sprintf("invalid path %q: %v", p, err), Fix: "pass a path inside the workspace, relative to its root"}
			}
			names = append(names, clean)
		}
	}

	sort.Strings(names)
	files := make([]validate.File, 0, len(names))
	for _, p := range names {
		data, err := src.Read(p)
		if err != nil {
			return nil, &cliError{Code: exitUsage, Msg: fmt.Sprintf("cannot read %s: %v", p, err), Fix: "pass a path that exists inside the workspace"}
		}
		files = append(files, validate.File{Path: p, Data: data})
	}
	return files, nil
}
