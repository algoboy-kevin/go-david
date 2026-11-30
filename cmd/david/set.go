package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/set"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// setFlags is the single set of options set parses from pflag.
type setFlags struct {
	showJSON *bool
}

// bindSetFlags binds `david set REF field=value... [--json]` (PRD D8) to pflag.
func bindSetFlags(fs *pflag.FlagSet) *setFlags {
	return &setFlags{
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object with the changes or the refusal"),
	}
}

func newSetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set",
		Short: "change one item's state in place, after the state gate passes",
		Long: "set edits the state line of one item file, and the reason line its new state needs: " +
			"state_reason for a dropped requirement or a cut feature; decision, reason or revisit for a review item. " +
			"It changes no other byte of the file. The would-be content is validated and run through the state gates " +
			"before anything is written; a refusal names the file, the field and the fix and leaves the file untouched. " +
			"Derived states, such as a spec's verified, are refused: david check decides them.",
		Example: "  david set R14 state=approved\n" +
			"  david set R14 state=dropped reason=\"superseded by R21\"\n" +
			"  david set REV3 state=approved reason=\"Option B\" --json",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("set", "pass --json, then REF and field=value such as state=approved"))
	fl := bindSetFlags(cmd.Flags())
	cmd.RunE = verbRun("set", func(_ *cobra.Command, positional []string) int {
		return runSetBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

func runSet(args []string, stdout, stderr io.Writer) int {
	return executeCommand(newSetCmd(), args, stdout, stderr)
}

// runSetExit is the adapter the parent registers in cli.go.
func runSetExit(e env, args []string) int { return runSet(args, e.Stdout, e.Stderr) }

// setAssign is one field=value argument.
type setAssign struct {
	field string
	value string
}

// setRefusal is one A8 refusal: exit 1, with the file, field and fix named.
type setRefusal struct {
	code    string
	file    string
	field   string
	message string
	fix     string
}

// setJSON is the schema:1 envelope set prints with --json.
type setJSON struct {
	Schema  int          `json:"schema"`
	Command string       `json:"command"`
	OK      bool         `json:"ok"`
	Ref     string       `json:"ref,omitempty"`
	File    string       `json:"file,omitempty"`
	Changes []setJSONChg `json:"changes"`
	Error   *setJSONErr  `json:"error,omitempty"`
}

type setJSONChg struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type setJSONErr struct {
	Code    string `json:"code"`
	File    string `json:"file"`
	Field   string `json:"field"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// runSetBody is the I/O half of set. Exit codes (A8): 0 written or already in
// that state, 1 refusal (unknown ref, value outside the kind's state set,
// derived value, validation or gate failure), 2 cannot run (bad usage, no
// workspace, write failure).
func runSetBody(fl *setFlags, positional []string, stdout, stderr io.Writer) int {
	if len(positional) < 2 {
		fmt.Fprintf(stderr, "david set: expected REF and at least one field=value, got %d argument(s)\nfix: run david set R14 state=approved\n", len(positional))
		return exitUsage
	}
	ref := positional[0]
	assigns, err := parseSetAssigns(positional[1:])
	if err != nil {
		fmt.Fprintf(stderr, "david set: %v\nfix: pass state=<value> and, when the state needs one, reason=<text>\n", err)
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david set: %v\nfix: run david set inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var ce *workspace.ConfigError
		if errors.As(err, &ce) {
			fmt.Fprintf(stderr, "david set: %v\nfix: correct .david/config.yaml, then run david set again\n", ce)
			return exitUsage
		}
		fmt.Fprintf(stderr, "david set: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david set: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}

	id, refusal := resolveSetRef(ref, paths)
	if refusal != nil {
		return reportSetRefusal(stdout, stderr, *fl.showJSON, ref, refusal)
	}
	path := itemFiles(paths)[ref][0]
	data, err := src.Read(path)
	if err != nil {
		fmt.Fprintf(stderr, "david set: %v\nfix: pass a path that exists inside the workspace\n", err)
		return exitUsage
	}

	edits, refusal := planSetEdits(id.Kind, ref, assigns)
	if refusal != nil {
		refusal.file = path
		return reportSetRefusal(stdout, stderr, *fl.showJSON, ref, refusal)
	}
	newData, changes, err := set.Apply(data, edits)
	if err != nil {
		var se *set.Error
		if errors.As(err, &se) {
			return reportSetRefusal(stdout, stderr, *fl.showJSON, ref, &setRefusal{
				code: "unsupported_layout", file: path, field: se.Field, message: se.Message, fix: se.Fix})
		}
		fmt.Fprintf(stderr, "david set: %v\n", err)
		return exitUsage
	}
	if bytes.Equal(newData, data) {
		return printSetOK(stdout, *fl.showJSON, ref, path, changes, true)
	}

	// Validate the would-be file alone: it must be a valid item on its own.
	// Known defect (not fixed here, reported): the schema lists body as
	// required, but a Markdown item keeps its body outside the front matter, so
	// validate reports a body artifact on every valid Markdown item. set ignores
	// only that exact artifact for Markdown kinds; every other problem refuses.
	res := validate.Validate(validate.File{Path: path, Data: newData})
	for _, p := range res.Problems {
		if markdownBodyArtifact(id.Kind, p) {
			continue
		}
		return reportSetRefusal(stdout, stderr, *fl.showJSON, ref, &setRefusal{
			code: "validation_failed", file: p.Path, field: p.Field, message: p.Message, fix: p.Fix})
	}

	// Run the state gate on the workspace before and after the change. Only the
	// findings the change introduces are refused, so an unrelated problem
	// elsewhere in the workspace cannot block a correct edit.
	before := gateFindings(src, ws.Config, "", nil)
	after := gateFindings(src, ws.Config, path, newData)
	known := make(map[string]bool, len(before.findings))
	for _, f := range before.findings {
		known[findingKey(f)] = true
	}
	for _, f := range after.findings {
		if f.Severity != workspace.SevError || known[findingKey(f)] {
			continue
		}
		file := path
		if f.Ref != ref {
			if list := itemFiles(paths)[f.Ref]; len(list) > 0 {
				file = list[0]
			}
		}
		return reportSetRefusal(stdout, stderr, *fl.showJSON, ref, &setRefusal{
			code: "state_gate_unmet", file: file, field: f.Field, message: f.Message, fix: f.Fix})
	}

	root := "."
	if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
		root = fsrc.root
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Stat(full)
	if err != nil {
		fmt.Fprintf(stderr, "david set: stat %s: %v\nfix: pass a path that exists inside the workspace\n", path, err)
		return exitUsage
	}
	if err := writeFileAtomic(full, newData, info.Mode().Perm()); err != nil {
		fmt.Fprintf(stderr, "david set: write %s: %v\nfix: check the directory is writable, then run david set again\n", path, err)
		return exitUsage
	}
	return printSetOK(stdout, *fl.showJSON, ref, path, changes, false)
}

// parseSetAssigns accepts exactly the strict state fields: state and reason.
// Any other key is refused as a usage error before the workspace is touched.
func parseSetAssigns(args []string) ([]setAssign, error) {
	var out []setAssign
	seen := map[string]bool{}
	for _, a := range args {
		eq := strings.IndexByte(a, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("argument %q is not field=value", a)
		}
		field, value := a[:eq], a[eq+1:]
		if field != "state" && field != "reason" {
			return nil, fmt.Errorf("field %q is not settable with set; only state and reason are", field)
		}
		if seen[field] {
			return nil, fmt.Errorf("field %q is given more than once", field)
		}
		seen[field] = true
		out = append(out, setAssign{field: field, value: value})
	}
	if !seen["state"] {
		return nil, errors.New("state=<value> is required")
	}
	return out, nil
}

// resolveSetRef maps a REF to its one item file. Criteria are edited in their
// requirement's file by the author, not here.
func resolveSetRef(ref string, paths []string) (model.ID, *setRefusal) {
	id, err := model.ParseID(ref)
	if err != nil {
		return model.ID{}, &setRefusal{code: "unresolved_ref", field: "ref", message: fmt.Sprintf("%q is not an item id", ref), fix: "run david list to see valid ids"}
	}
	if id.Kind == model.KindCriterion {
		return model.ID{}, &setRefusal{code: "unsupported_field", field: "ref", message: fmt.Sprintf("%s is a criterion; set edits item states only", ref), fix: "set its requirement, such as david set " + fmt.Sprintf("R%d", id.N) + " state=<value>"}
	}
	files := itemFiles(paths)[ref]
	switch len(files) {
	case 0:
		return model.ID{}, &setRefusal{code: "unresolved_ref", field: "ref", message: fmt.Sprintf("no item file has id %s", ref), fix: "run david list to see valid ids"}
	case 1:
		return id, nil
	}
	return model.ID{}, &setRefusal{code: "ambiguous_ref", field: "ref", message: fmt.Sprintf("%s is in %d files", ref, len(files)), fix: "keep one file per id, then run david set again"}
}

// stateSets is the PRD section 7 enumeration per kind, in the order the refusal
// lists them.
var stateSets = map[model.Kind][]string{
	model.KindRequirement: {"draft", "approved", "in_progress", "done", "dropped"},
	model.KindFeature:     {"planned", "in_progress", "shipped", "cut"},
	model.KindSpec:        {"draft", "approved", "implemented", "verified", "superseded"},
	model.KindReview:      {"pending", "approved", "rejected", "deferred"},
	model.KindDocument:    {"current", "superseded"},
}

// planSetEdits turns the assignments into edits on the strict fields, refusing
// any value outside the kind's set, any derived or unsupported value, and any
// reason the new state does not use.
func planSetEdits(kind model.Kind, ref string, assigns []setAssign) ([]set.Edit, *setRefusal) {
	var state, reason string
	hasReason := false
	for _, a := range assigns {
		if a.field == "state" {
			state = a.value
		} else {
			reason, hasReason = a.value, true
		}
	}
	allowed := stateSets[kind]
	if !slices.Contains(allowed, state) {
		return nil, &setRefusal{code: "value_not_in_state_set", field: "state",
			message: fmt.Sprintf("%s is not a %s state for %s", state, kind, ref),
			fix:     "use one of " + strings.Join(allowed, ", ")}
	}
	switch {
	case kind == model.KindSpec && state == "verified":
		return nil, &setRefusal{code: "derived_value", field: "state",
			message: "verified is derived: it needs every linked criterion passed or waived",
			fix:     "pass or waive the criteria of the linked requirements, then run david check; set does not write verified"}
	case state == "superseded":
		return nil, &setRefusal{code: "unsupported_value", field: "state",
			message: "superseded needs superseded_by, which set does not write",
			fix:     "edit state and superseded_by in the file, then run david check"}
	}

	edits := []set.Edit{{Field: "state", Value: state}}
	field, usesReason := reasonField(kind, state)
	switch {
	case hasReason && !usesReason:
		return nil, &setRefusal{code: "unsupported_field", field: "reason",
			message: fmt.Sprintf("%s state %s does not take a reason", kind, state),
			fix:     "drop reason=, or pass it only with a state that takes one"}
	case hasReason:
		edits = append(edits, set.Edit{Field: field, Value: reason, Quote: true})
	}
	return edits, nil
}

// reasonField names the strict field a state's reason is written to.
func reasonField(kind model.Kind, state string) (string, bool) {
	switch kind {
	case model.KindRequirement:
		if state == "dropped" {
			return "state_reason", true
		}
	case model.KindFeature:
		if state == "cut" {
			return "state_reason", true
		}
	case model.KindReview:
		switch state {
		case "approved":
			return "decision", true
		case "rejected":
			return "reason", true
		case "deferred":
			return "revisit", true
		}
	}
	return "", false
}

type gateResult struct {
	findings []workspace.Finding
}

// gateFindings runs the state and approval gates over the workspace, with the
// file at override replaced by data when override is set.
func gateFindings(src source.Source, cfg model.Config, override string, data []byte) gateResult {
	items, _ := loadItems(overlaySource{base: src, path: override, data: data})
	var fs []workspace.Finding
	fs = append(fs, gates.Check(items, cfg)...)
	fs = append(fs, gates.CheckApproval(items, cfg)...)
	return gateResult{findings: fs}
}

// overlaySource serves one replaced file and every other file from base.
type overlaySource struct {
	base source.Source
	path string
	data []byte
}

func (o overlaySource) List() ([]string, error) { return o.base.List() }

func (o overlaySource) Read(p string) ([]byte, error) {
	if o.path != "" && p == o.path {
		return o.data, nil
	}
	return o.base.Read(p)
}

func findingKey(f workspace.Finding) string {
	return f.Code + "\x00" + f.Ref + "\x00" + f.Field + "\x00" + f.Message
}

// writeFileAtomic writes data to a temporary file in the same directory, syncs
// it, sets its mode and renames it over path. A failure leaves path untouched.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".set-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename has succeeded
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// markdownBodyArtifact reports the one validator finding that a valid Markdown
// item always gets: its body is not in the front matter, so the required-body
// check fires. Requirements keep their body in YAML and are not exempt.
func markdownBodyArtifact(kind model.Kind, p model.Problem) bool {
	return kind != model.KindRequirement && p.Field == "body" && p.Message == "required field is missing"
}

func reportSetRefusal(stdout, stderr io.Writer, asJSON bool, ref string, r *setRefusal) int {
	if asJSON {
		b, err := json.Marshal(setJSON{
			Schema: 1, Command: "set", OK: false, Ref: ref, Changes: []setJSONChg{},
			Error: &setJSONErr{Code: r.code, File: r.file, Field: r.field, Message: r.message, Fix: r.fix},
		})
		if err == nil {
			fmt.Fprintf(stdout, "%s\n", b)
		}
		return exitFindings
	}
	where := r.field
	if r.file != "" {
		where = r.file + ": " + r.field
	}
	fmt.Fprintf(stderr, "david set: %s: %s\nfix: %s\n", where, r.message, r.fix)
	return exitFindings
}

func printSetOK(stdout io.Writer, asJSON bool, ref, path string, changes []set.Change, noChange bool) int {
	out := make([]setJSONChg, 0, len(changes))
	for _, c := range changes {
		out = append(out, setJSONChg{Field: c.Field, From: c.From, To: c.To})
	}
	if asJSON {
		b, err := json.Marshal(setJSON{Schema: 1, Command: "set", OK: true, Ref: ref, File: path, Changes: out})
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
	return exitOK
}
