package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/set"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// passFlags is the single set of options pass parses from pflag.
type passFlags struct {
	evidence *string
	path     *string
	level    *string
	showJSON *bool
	dryRun   *bool
}

// bindPassFlags binds `david pass REF --evidence LINE --path FILE:LINE
// [--level LEVEL] [--json] [--dry-run]` to pflag.
func bindPassFlags(fs *pflag.FlagSet) *passFlags {
	return &passFlags{
		evidence: bindString(fs, "evidence", "", "the exact line the criterion's proof is (required)"),
		path:     bindString(fs, "path", "", "FILE:LINE where that line is in the working tree (required)"),
		level:    bindString(fs, "level", string(model.EvUnit), "evidence level: none, unit, integration, staging or production"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object with the changes or the refusal"),
		dryRun:   bindBool(fs, "dry-run", false, "print the change without writing the file"),
	}
}

func newPassCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pass REF",
		Short: "record a criterion's evidence and mark it passed",
		Long: "pass writes one criterion's state, evidence and evidence level in its requirement file, and no other byte. " +
			"The evidence is the exact line the proof is, quoted, followed by the file and line it lives at in the working tree; " +
			"pass refuses and writes nothing when that line is not there. Leading and trailing whitespace in --evidence is ignored, " +
			"the same trimmed comparison check uses. --level defaults to unit. " +
			"A requirement's own state is not a criterion state: pass takes a criterion such as R14.1, and set edits item states.",
		Example: "  david pass R14.1 --evidence \"if err := c.reconnect(ctx); err != nil {\" --path internal/net/reconnect_test.go:42\n" +
			"  david pass R14.1 --evidence \"ok\" --path internal/proof_test.go:7 --level integration --json\n" +
			"  david pass R14.1 --evidence \"ok\" --path internal/proof_test.go:7 --dry-run",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("pass", `pass R14.1 --evidence "exact line" --path file:line [--level unit]`))
	fl := bindPassFlags(cmd.Flags())
	cmd.RunE = verbRun("pass", func(_ *cobra.Command, positional []string) int {
		return runPassBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

// passRefusal is one A8 refusal: a stable code, what is wrong and the fix.
type passRefusal struct {
	code    string
	message string
	fix     string
}

// passChange is one rewritten criterion key, in the schema:1 changes array.
type passChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// runPassBody is the I/O half of pass. Exit codes (A8): 0 written (or already
// in that state), 1 refusal (unknown ref, unresolved evidence, invalid level,
// validation failure), 2 cannot run (bad usage, no workspace, write failure).
func runPassBody(fl *passFlags, positional []string, stdout, stderr io.Writer) int {
	if len(positional) != 1 {
		fmt.Fprintf(stderr, "david pass: expected exactly one criterion ref, got %d argument(s)\nfix: run david pass R14.1 --evidence \"exact line\" --path file:line\n", len(positional))
		return exitUsage
	}
	criterionRef := positional[0]
	report := func(r *passRefusal) int {
		return reportPassRefusal(stdout, stderr, *fl.showJSON, criterionRef, r)
	}

	quote := strings.TrimSpace(*fl.evidence)
	if quote == "" {
		fmt.Fprintf(stderr, "david pass: --evidence is required\nfix: pass the exact line the proof is, for example --evidence \"if got != want {\"\n")
		return exitUsage
	}
	where := *fl.path
	if strings.TrimSpace(where) == "" {
		fmt.Fprintf(stderr, "david pass: --path is required\nfix: pass FILE:LINE, for example --path internal/x_test.go:42\n")
		return exitUsage
	}

	level := model.EvidenceLevel(*fl.level)
	if !level.Valid() {
		return report(&passRefusal{code: "invalid_level",
			message: fmt.Sprintf("%q is not an evidence level", *fl.level),
			fix:     "use one of " + evidenceLevelList()})
	}

	id, err := model.ParseID(criterionRef)
	if err != nil || id.Kind != model.KindCriterion {
		return report(&passRefusal{code: "invalid_ref",
			message: fmt.Sprintf("%q is not a criterion ref", criterionRef),
			fix:     "pass a criterion such as R14.1; set edits item states"})
	}

	// The written scalar is the canonical '"<line>" -- FILE:LINE'. Parsing it
	// with the same parser check uses means pass cannot write a form the gate
	// then refuses: an absolute path, a ".." segment or a bad line is refused
	// here.
	evidence := `"` + quote + `" -- ` + where
	ref, ok := gates.ParseEvidence(evidence)
	if !ok {
		return report(&passRefusal{code: "invalid_evidence",
			message: fmt.Sprintf("--evidence and --path do not compose to a quoted line -- FILE:LINE: %q -- %s", quote, where),
			fix:     "quote one line and name a repo-relative file and a line such as internal/x_test.go:42"})
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david pass: %v\nfix: run david pass inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		var ce *workspace.ConfigError
		if errors.As(err, &ce) {
			fmt.Fprintf(stderr, "david pass: %v\nfix: correct .david/config.yaml, then run david pass again\n", ce)
			return exitUsage
		}
		fmt.Fprintf(stderr, "david pass: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david pass: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}
	parent := model.ID{Kind: model.KindRequirement, N: id.N}.String()
	files := itemFiles(paths)[parent]
	switch len(files) {
	case 0:
		return report(&passRefusal{code: "unresolved_ref",
			message: fmt.Sprintf("no requirement file has id %s", parent),
			fix:     "run david list to see valid ids"})
	case 1:
	default:
		return report(&passRefusal{code: "ambiguous_ref",
			message: fmt.Sprintf("%s is in %d files", parent, len(files)),
			fix:     "keep one file per id, then run david pass again"})
	}
	path := files[0]

	data, err := src.Read(path)
	if err != nil {
		fmt.Fprintf(stderr, "david pass: %v\nfix: pass a path that exists inside the workspace\n", err)
		return exitUsage
	}
	found, err := set.FindCriterion(data, criterionRef)
	if err != nil {
		var se *set.Error
		if errors.As(err, &se) {
			return report(&passRefusal{code: "unsupported_layout", message: se.Message, fix: se.Fix})
		}
		fmt.Fprintf(stderr, "david pass: %v\n", err)
		return exitUsage
	}
	if !found {
		return report(&passRefusal{code: "unresolved_ref",
			message: fmt.Sprintf("%s has no criterion %s", path, criterionRef),
			fix:     "run david show " + parent + " to see the criteria this requirement holds"})
	}

	// Resolve the quote against the working tree only: check --rev stays the
	// revision gate (card ruling).
	body, ok := treeReader(src)(ref.Path)
	if !ok {
		return report(&passRefusal{code: "evidence_unresolved",
			message: fmt.Sprintf("%s does not exist in the working tree", ref.Path),
			fix:     "pass a file that exists, or fix --path"})
	}
	lines := strings.Split(string(body), "\n")
	if ref.Line > len(lines) {
		return report(&passRefusal{code: "evidence_unresolved",
			message: fmt.Sprintf("%s has %d line(s); line %d is past the end", ref.Path, len(lines), ref.Line),
			fix:     "fix --path to a line the file has"})
	}
	if actual := strings.TrimSpace(lines[ref.Line-1]); actual != ref.Quote {
		return report(&passRefusal{code: "evidence_unresolved",
			message: fmt.Sprintf("%s:%d is %q, not %q", ref.Path, ref.Line, actual, ref.Quote),
			fix:     "quote the line exactly as it is in the working tree, or fix --path"})
	}

	newData, changes, err := set.ApplyCriterion(data, set.CriterionEdit{
		ID: criterionRef, State: string(model.CritPassed), Evidence: evidence, EvidenceLevel: string(level),
	})
	if err != nil {
		var se *set.Error
		if errors.As(err, &se) {
			return report(&passRefusal{code: "unsupported_layout", message: se.Message, fix: se.Fix})
		}
		fmt.Fprintf(stderr, "david pass: %v\n", err)
		return exitUsage
	}

	// The would-be file must be valid by exactly the rules validate and check
	// apply: pass writing a file the other verbs then refuse is the
	// inconsistency this gate exists to prevent.
	res := validate.Validate(validate.File{Path: path, Data: newData})
	for _, p := range res.Problems {
		return report(&passRefusal{code: "validation_failed", message: p.Message, fix: p.Fix})
	}

	if bytes.Equal(newData, data) {
		return printPassOK(stdout, *fl.showJSON, criterionRef, path, changes, false, true)
	}
	if *fl.dryRun {
		return printPassOK(stdout, *fl.showJSON, criterionRef, path, changes, true, false)
	}

	root := "."
	if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
		root = fsrc.root
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Stat(full)
	if err != nil {
		fmt.Fprintf(stderr, "david pass: stat %s: %v\nfix: pass a path that exists inside the workspace\n", path, err)
		return exitUsage
	}
	if err := writeFileAtomic(full, newData, info.Mode().Perm()); err != nil {
		fmt.Fprintf(stderr, "david pass: write %s: %v\nfix: check the directory is writable, then run david pass again\n", path, err)
		return exitUsage
	}
	return printPassOK(stdout, *fl.showJSON, criterionRef, path, changes, false, false)
}

func reportPassRefusal(stdout, stderr io.Writer, asJSON bool, ref string, r *passRefusal) int {
	finding := output.Finding{Code: r.code, Message: r.message, Fix: r.fix}
	if asJSON {
		b, err := output.BuildEnvelope("pass", false, finding,
			output.Field{Name: "ref", Value: ref},
			output.Field{Name: "changes", Value: []passChange{}})
		if err == nil {
			fmt.Fprintf(stdout, "%s\n", b)
		}
		return exitFindings
	}
	fmt.Fprintf(stderr, "david pass: %s: %s: %s\nfix: %s\n", r.code, ref, r.message, r.fix)
	return exitFindings
}

func printPassOK(stdout io.Writer, asJSON bool, ref, path string, changes []set.Change, dryRun, noChange bool) int {
	out := make([]passChange, 0, len(changes))
	for _, c := range changes {
		out = append(out, passChange{Field: c.Field, From: c.From, To: c.To})
	}
	if asJSON {
		b, err := output.BuildEnvelope("pass", true, nil,
			output.Field{Name: "ref", Value: ref},
			output.Field{Name: "changes", Value: out})
		if err == nil {
			fmt.Fprintf(stdout, "%s\n", b)
		}
		return exitOK
	}
	if noChange {
		fmt.Fprintf(stdout, "%s  no change  %s\n", ref, path)
		return exitOK
	}
	for _, c := range out {
		from := c.From
		if from == "" {
			from = "(absent)"
		}
		fmt.Fprintf(stdout, "%s  %s  %s -> %s  %s\n", ref, c.Field, from, c.To, path)
	}
	if dryRun {
		fmt.Fprintf(stdout, "dry run: %s not written\n", path)
	}
	return exitOK
}

// evidenceLevelList renders the model's evidence levels for a fix line.
func evidenceLevelList() string {
	levels := model.EvidenceLevels()
	names := make([]string, 0, len(levels))
	for _, l := range levels {
		names = append(names, string(l))
	}
	return strings.Join(names, ", ")
}
