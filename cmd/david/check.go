package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/template"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// checkFlags is the single set of options check parses from pflag.
type checkFlags struct {
	showJSON *bool
	strict   *bool
	rev      *string
	diff     *string
	format   *string
}

// bindCheckFlags binds `david check [--json] [--strict] [--rev REF] [--diff BASE]
// [--format F]` (A8) to pflag.
func bindCheckFlags(fs *pflag.FlagSet) *checkFlags {
	return &checkFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object"),
		strict:   bindBool(fs, "strict", false, "exit 1 on any warning as well as any error"),
		rev:      bindString(fs, "rev", "", "resolve evidence at this git revision"),
		diff:     bindString(fs, "diff", "", "compare criteria against the merge-base of this ref and HEAD"),
		format:   bindString(fs, "format", "text", "output format: text or github"),
	}
}

const checkFlagFix = "pass --json, --strict, --rev, --diff or --format"

func newCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "check",
		// lint and verify are the historical spellings PRD D5 keeps through 1.x.
		// As cobra aliases they cannot drift from the command they name; a second
		// command per spelling would be a second implementation of check.
		Aliases:       []string{"lint", "verify"},
		Short:         "check references, duplicate IDs and dependency cycles",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("check", checkFlagFix))
	fl := bindCheckFlags(cmd.Flags())
	cmd.RunE = verbRun("check", func(_ *cobra.Command, positional []string) int {
		return runCheckBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newCheckCmd(), args, stdout, stderr)
}

// runCheckBody is the I/O half of the check verb: it is the only place in this
// card that reads the workspace or writes to stdout/stderr. It returns the A8
// exit code: 0 clean, 1 findings or a loader refusal, 2 cannot run.
func runCheckBody(fl *checkFlags, positional []string, stdout, stderr io.Writer) int {
	showJSON, strict, rev, diff, format := fl.showJSON, fl.strict, fl.rev, fl.diff, fl.format
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david check: takes no arguments, got %d\nfix: run david check with flags only\n", len(positional))
		return exitUsage
	}
	switch *format {
	case "text", "github":
	default:
		fmt.Fprintf(stderr, "david check: unknown --format %q\nfix: use --format text or --format github\n", *format)
		return exitUsage
	}

	// Build the revision sources before touching the workspace: an unknown rev
	// or base, or a missing git, is exit 2, never a silent working-tree
	// fallback (A6).
	var gitSrc *gitSource
	var err error
	if *rev != "" {
		gitSrc, err = newGitSource(".", *rev)
		if err != nil {
			fmt.Fprintf(stderr, "david check --rev %s: %v\nfix: install git or omit --rev\n", *rev, err)
			return exitUsage
		}
	}
	var baseSHA string
	if *diff != "" {
		baseSHA, err = diffBase(".", *diff)
		if err != nil {
			fmt.Fprintf(stderr, "david check --diff %s: %v\nfix: install git or omit --diff\n", *diff, err)
			return exitUsage
		}
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david check: %v\nfix: run david check inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		// A config that exists but breaks an invariant is the lint target, not a
		// missing setup: print every problem and its own fix, and do not tell the
		// reader to run init over a config they already have.
		var cfgErr *workspace.ConfigError
		if errors.As(err, &cfgErr) {
			for _, p := range cfgErr.Problems {
				fmt.Fprintln(stderr, p.String())
			}
			fmt.Fprintln(stderr, "fix: correct .david/config.yaml, then run david check again")
			return exitUsage
		}
		fmt.Fprintf(stderr, "david check: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		// Data problems are findings, as in show and trace: they go to stderr
		// and nothing at all is printed to stdout.
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}
	// workspace.Find decodes the whole config, required_sections included, so
	// the section warnings below use the same config every other verb sees.
	cfg := ws.Config

	// The evidence resolver and the block check read the same source: the
	// working tree, or one revision through a single git batch (A6).
	var reader gates.LineReader = func(path string) ([]byte, bool) {
		body, err := src.Read(path)
		if err != nil {
			return nil, false
		}
		return body, true
	}
	if gitSrc != nil {
		reader = gitSrc.Read
	}

	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david check: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}
	refItems := buildRefItems(items, itemFiles(paths))
	idx, findings := workspace.BuildIndex(refItems)
	findings = append(findings, workspace.CheckRefs(idx)...)
	findings = append(findings, workspace.CheckCycles(idx)...)
	findings = append(findings, gates.Check(items, cfg)...)
	// A7's approval gate reads the same config. Blocked flags and blocked_work
	// are already part of gates.Check (verified, not duplicated here).
	findings = append(findings, gates.CheckApproval(items, cfg)...)
	findings = append(findings, checkMissingSections(items, cfg)...)
	findings = append(findings, checkGuideDrift(src)...)

	findings = append(findings, gates.CheckEvidence(items, reader)...)
	// A11's four block states are findings on the configured AgentsMD file.
	findings = append(findings, checkAgentsBlock(reader, cfg)...)

	// --diff compares the merge-base side with the current working tree, so
	// an uncommitted edit is seen exactly like a committed one. criterion_edited_to_pass
	// is an error under A7 and joins the same sorted finding stream.
	if *diff != "" {
		added, err := diffFindings(".", baseSHA, cfg.DocsRoot, items, itemFiles(paths))
		if err != nil {
			fmt.Fprintf(stderr, "david check --diff %s: %v\nfix: install git or omit --diff\n", *diff, err)
			return exitUsage
		}
		findings = append(findings, added...)
	}
	findings = workspace.SortFindings(findings)

	errors, warnings := countFindings(findings)
	if *showJSON {
		b, err := renderCheckJSON(findings, *strict)
		if err != nil {
			fmt.Fprintf(stderr, "david check: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
	} else if *format == "github" {
		// No footer in github format: workflow commands must be the only
		// lines on stdout. --json above wins over --format.
		fmt.Fprint(stdout, output.Annotations(findings))
	} else {
		fmt.Fprint(stdout, renderCheckText(findings))
	}
	return checkExitCode(errors, warnings, *strict)
}

// runCheckExit adapts check to the dispatcher's env. The parent registers the
// verb in cli.go; this worktree may not edit that file.
func runCheckExit(e env, args []string) int { return runCheck(args, e.Stdout, e.Stderr) }

// itemFiles maps each item ID to its repo-relative paths, in sorted order.
// A slice is required: duplicate IDs are exactly what this pass looks for, and
// the loader appends items in the same path order.
func itemFiles(paths []string) map[string][]string {
	files := make(map[string][]string, len(paths))
	for _, p := range paths {
		base := filepath.Base(p)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		id := strings.SplitN(stem, "-", 2)[0]
		if _, err := model.ParseID(id); err != nil {
			continue
		}
		files[id] = append(files[id], p)
	}
	return files
}

// buildRefItems is the adapter from the shared loader's values to the pure
// index's minimum input. No field outside the six the ref pass checks is
// copied.
func buildRefItems(items output.Items, files map[string][]string) []workspace.RefItem {
	cursor := make(map[string]int, len(files))
	next := func(id string) string {
		list := files[id]
		i := cursor[id]
		if i >= len(list) {
			return ""
		}
		cursor[id] = i + 1
		return list[i]
	}
	out := make([]workspace.RefItem, 0, len(items.Requirements)+len(items.Features)+len(items.Specs)+len(items.Reviews)+len(items.Documents))
	for _, r := range items.Requirements {
		criteria := make([]string, 0, len(r.Criteria))
		for _, c := range r.Criteria {
			criteria = append(criteria, c.ID)
		}
		out = append(out, workspace.RefItem{
			Ref: r.ID, Kind: "R", File: next(r.ID), Features: r.Features,
			Needs: r.Needs, SupersededBy: r.SupersededBy, Criteria: criteria,
		})
	}
	for _, f := range items.Features {
		out = append(out, workspace.RefItem{
			Ref: f.ID, Kind: "F", File: next(f.ID), Needs: f.Needs,
			Specs: f.Specs, Requirements: f.Requirements,
		})
	}
	for _, s := range items.Specs {
		out = append(out, workspace.RefItem{
			Ref: s.ID, Kind: "S", File: next(s.ID), Needs: s.Needs,
			Requirements: s.Requirements, SupersededBy: s.SupersededBy,
		})
	}
	for _, v := range items.Reviews {
		out = append(out, workspace.RefItem{
			Ref: v.ID, Kind: "REV", File: next(v.ID), SupersededBy: v.SupersededBy,
		})
	}
	for _, d := range items.Documents {
		out = append(out, workspace.RefItem{
			Ref: d.ID, Kind: "DOC", File: next(d.ID), Links: d.Links,
			SupersededBy: d.SupersededBy,
		})
	}
	return out
}

// checkMissingSections applies the config-driven required-section rule to each
// written item body. It calls the template package's pure rule instead of
// reimplementing it. A missing section is always a warning, never an error.
func checkMissingSections(items output.Items, cfg model.Config) []workspace.Finding {
	var out []workspace.Finding
	add := func(ref, section string) {
		out = append(out, workspace.Finding{
			Code: "missing_section", Severity: workspace.SevWarning,
			Ref: ref, File: "", Field: section,
			Message: fmt.Sprintf("body has no %q section", section),
			Fix:     fmt.Sprintf("add the %q section", section),
		})
	}
	for _, r := range items.Requirements {
		for _, section := range template.MissingSections("R", []byte(r.Body), cfg.RequiredSections["R"]) {
			add(r.ID, section)
		}
	}
	for _, f := range items.Features {
		for _, section := range template.MissingSections("F", []byte(f.Body), cfg.RequiredSections["F"]) {
			add(f.ID, section)
		}
	}
	for _, s := range items.Specs {
		for _, section := range template.MissingSections("S", []byte(s.Body), cfg.RequiredSections["S"]) {
			add(s.ID, section)
		}
	}
	for _, v := range items.Reviews {
		for _, section := range template.MissingSections("REV", []byte(v.Body), cfg.RequiredSections["REV"]) {
			add(v.ID, section)
		}
	}
	for _, d := range items.Documents {
		for _, section := range template.MissingSections("DOC", []byte(d.Body), cfg.RequiredSections["DOC"]) {
			add(d.ID, section)
		}
	}
	return out
}

// maxAgentDiffLines bounds the edited-block diff that travels in the finding's
// message: the compact output stays one line and a long template edit cannot
// flood a check run.
const maxAgentDiffLines = 10

// checkAgentsBlock maps the pure block state machine to A11's four codes. The
// reader is check's source (working tree or one revision), so this function
// does no I/O. An absent file and a file with no marker pair are both `absent`
// to block.Locate and both report the missing warning.
func checkAgentsBlock(read gates.LineReader, cfg model.Config) []workspace.Finding {
	name := cfg.AgentsMD
	if name == "" {
		name = defaultAgentsName
	}
	file := name
	if cleaned, err := source.Clean(name); err == nil {
		file = cleaned
	}
	body, ok := read(file)
	if !ok {
		body = nil
	}
	state, b := block.Locate(body)
	finding := func(code string, severity workspace.Severity, message, fix string) []workspace.Finding {
		return []workspace.Finding{{
			Code: code, Severity: severity, Ref: file, File: file,
			Message: message, Fix: fix,
		}}
	}
	switch state {
	case block.StateAbsent:
		return finding("agents_block_missing", workspace.SevWarning,
			"no managed david block found", "run david init to add the managed block to "+file)
	case block.StateOutdated:
		return finding("agents_block_outdated", workspace.SevWarning,
			fmt.Sprintf("managed block is template %d, current template is %d", b.Template, block.CurrentTemplate),
			"run david init to refresh "+file)
	case block.StateEdited:
		want := block.Preview(body, template.AgentsBlock(), block.CurrentTemplate)
		diff := compactDiff(block.Diff(body, want, file))
		message := "managed block was edited"
		if diff != "" {
			message += "; " + diff
		}
		return finding("agents_block_edited", workspace.SevError, message,
			"restore the managed block in "+file+" or run david init --force-agents-md")
	case block.StateDamaged:
		return finding("agents_block_damaged", workspace.SevError,
			"managed block markers are damaged: expected exactly one begin and one end marker in order",
			"restore the david markers in "+file+" or run david init --force-agents-md")
	default:
		return nil
	}
}

// compactDiff folds block.Diff's lines into one finding-message line, bounded
// to the first maxAgentDiffLines lines with an explicit truncation marker.
func compactDiff(diff string) string {
	if diff == "" {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	if len(lines) > maxAgentDiffLines {
		lines = append(lines[:maxAgentDiffLines],
			fmt.Sprintf("... %d more diff lines", len(lines)-maxAgentDiffLines))
	}
	return strings.Join(lines, " / ")
}

func countFindings(findings []workspace.Finding) (errors, warnings int) {
	for _, f := range findings {
		if f.Severity == workspace.SevError {
			errors++
		} else {
			warnings++
		}
	}
	return errors, warnings
}

// checkExitCode is the A8 contract in one place: 1 on any error, or on any
// finding at all under --strict; 0 otherwise.
func checkExitCode(errors, warnings int, strict bool) int {
	if errors > 0 || (strict && warnings > 0) {
		return exitFindings
	}
	return exitOK
}

// checkLine renders one finding. The four columns after the code are the id,
// the one-line message, and the fix; when a finding has no message the path
// (or, failing that, the field) takes its place, and when it has neither the
// column is omitted. This keeps the compact line free of empty padding.
func checkLine(f workspace.Finding) string {
	parts := []string{string(f.Severity), f.Code, f.Ref}
	detail := f.Message
	if detail == "" {
		detail = f.File
		if detail == "" {
			detail = f.Field
		}
	}
	if detail != "" {
		parts = append(parts, detail)
	}
	if f.Fix != "" {
		parts = append(parts, f.Fix)
	}
	return strings.Join(parts, "  ")
}

// renderCheckText is the compact form: one line per finding, then the footer.
// The footer is always the last line, including for a zero finding check.
func renderCheckText(findings []workspace.Finding) string {
	var b strings.Builder
	for _, f := range findings {
		b.WriteString(checkLine(f))
		b.WriteByte('\n')
	}
	errors, warnings := countFindings(findings)
	fmt.Fprintf(&b, "check: %d errors, %d warnings\n", errors, warnings)
	return b.String()
}

// checkFinding is the JSON shape of one finding (A8 envelope).
type checkFinding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Ref      string `json:"ref"`
	File     string `json:"file"`
	Field    string `json:"field"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

type checkEnvelope struct {
	Schema   int            `json:"schema"`
	Command  string         `json:"command"`
	OK       bool           `json:"ok"`
	Errors   int            `json:"errors"`
	Warnings int            `json:"warnings"`
	Findings []checkFinding `json:"findings"`
}

func renderCheckJSON(findings []workspace.Finding, strict bool) ([]byte, error) {
	errors, warnings := countFindings(findings)
	list := make([]checkFinding, 0, len(findings))
	for _, f := range findings {
		list = append(list, checkFinding{
			Code: f.Code, Severity: string(f.Severity), Ref: f.Ref, File: f.File,
			Field: f.Field, Message: f.Message, Fix: f.Fix,
		})
	}
	env := checkEnvelope{
		Schema: 1, Command: "check",
		OK:     errors == 0 && (!strict || warnings == 0),
		Errors: errors, Warnings: warnings, Findings: list,
	}
	return json.Marshal(env)
}
