package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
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

// evidenceFlags is the single set of options `evidence rebase` parses.
type evidenceFlags struct {
	to       *string
	all      *bool
	dryRun   *bool
	showJSON *bool
}

// bindEvidenceFlags binds `david evidence rebase REF [--to FILE:LINE] [--all]
// [--dry-run] [--json]` to pflag.
func bindEvidenceFlags(fs *pflag.FlagSet) *evidenceFlags {
	return &evidenceFlags{
		to:       bindString(fs, "to", "", "move the citation to this FILE:LINE instead of the unique moved line"),
		all:      bindBool(fs, "all", false, "rebase every passed or waived criterion whose quote occurs exactly once"),
		dryRun:   bindBool(fs, "dry-run", false, "report the moves without writing any file"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 JSON object with the moves or the refusals"),
	}
}

// newEvidenceCmd is the `evidence` parent. It owns the citation verbs and
// writes nothing itself: check proposes a moved line, and rebase is the one
// verb that moves a citation, only when asked.
func newEvidenceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "evidence",
		Short: "manage evidence citations (rebase a moved quote)",
		Long: "evidence groups the verbs that edit quoted evidence citations. " +
			"check stays read-only and names the line a moved quote now occupies; " +
			"evidence rebase is the explicit write that moves the citation there.",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.AddCommand(newEvidenceRebaseCmd())
	return cmd
}

func newEvidenceRebaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rebase REF",
		Short: "move a citation to the line its quote now occupies",
		Long: "rebase rewrites one criterion's evidence so the path:line points at the line the quote now sits on, keeping the quote exactly. " +
			"With --to FILE:LINE it moves to that line and refuses when the quote is not there. Without --to it uses the one line in the cited file whose trimmed text equals the quote, " +
			"and refuses zero or several matches with the count. --all applies the same unique-match rule to every passed or waived criterion. " +
			"A refused criterion is left byte-identical; --dry-run reports every move and writes nothing.",
		Example: "  david evidence rebase R14.1 --to internal/x_test.go:43\n" +
			"  david evidence rebase R14.1 --dry-run --json\n" +
			"  david evidence rebase --all --dry-run",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("evidence", "evidence rebase R14.1 [--to FILE:LINE] [--all] [--dry-run] [--json]"))
	fl := bindEvidenceFlags(cmd.Flags())
	cmd.RunE = verbRun("evidence", func(_ *cobra.Command, positional []string) int {
		return runEvidenceRebaseBody(fl, positional, cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

// evidenceRefusal is one A8 refusal: a stable code, the criterion it is about,
// what is wrong and the fix.
type evidenceRefusal struct {
	code    string
	ref     string
	message string
	fix     string
}

func (r evidenceRefusal) finding() output.Finding {
	message := r.message
	if r.ref != "" {
		message = r.ref + ": " + message
	}
	return output.Finding{Code: r.code, Message: message, Fix: r.fix}
}

// rebaseMove is one citation that moved, in the schema:1 moves array. Path is
// the criterion's requirement file; From and To are the two evidence scalars.
type rebaseMove struct {
	Ref  string `json:"ref"`
	File string `json:"file"`
	From string `json:"from"`
	To   string `json:"to"`
}

// rebaseJSONRefusal is one refused criterion in the schema:1 refusals array.
type rebaseJSONRefusal struct {
	Code    string `json:"code"`
	Ref     string `json:"ref"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// rebaseCandidate is one criterion whose citation is up for moving: the value
// the store holds now and the requirement file it lives in.
type rebaseCandidate struct {
	path string
	crit model.Criterion
}

// fileEdit accumulates the edits of one requirement file, so several criteria
// in the same file cost one read, one validation and one write.
type fileEdit struct {
	path  string
	orig  []byte
	data  []byte
	moves []rebaseMove
}

// runEvidenceRebaseBody is the I/O half of `evidence rebase`. Exit codes (A8):
// 0 every move written (or already there), 1 a refusal (unknown ref, no unique
// line, invalid target, validation failure), 2 cannot run (bad usage, no
// workspace, write failure).
func runEvidenceRebaseBody(fl *evidenceFlags, positional []string, stdout, stderr io.Writer) int {
	// Usage first, before any workspace read: these are the flag combinations
	// the verb has no meaning for.
	if *fl.all {
		if len(positional) != 0 {
			fmt.Fprintf(stderr, "david evidence: --all takes no criterion ref, got %d argument(s)\nfix: run david evidence rebase --all, or name one criterion without --all\n", len(positional))
			return exitUsage
		}
		if strings.TrimSpace(*fl.to) != "" {
			fmt.Fprintf(stderr, "david evidence: --all and --to name different targets\nfix: use --to FILE:LINE for one criterion, or --all for the unique line of each\n")
			return exitUsage
		}
	} else if len(positional) != 1 {
		fmt.Fprintf(stderr, "david evidence: expected exactly one criterion ref, got %d argument(s)\nfix: run david evidence rebase R14.1 --to FILE:LINE, or --all\n", len(positional))
		return exitUsage
	}
	where := strings.TrimSpace(*fl.to)
	if !*fl.all && strings.TrimSpace(positional[0]) == "" {
		fmt.Fprintf(stderr, "david evidence: a criterion ref is required\nfix: run david evidence rebase R14.1 --to FILE:LINE\n")
		return exitUsage
	}
	var to gates.EvidenceRef
	if where != "" {
		// The target is parsed by the same parser check uses, with the quote's
		// own contents, so an absolute path, a ".." segment or a bad line is
		// refused here rather than written.
		parsed, ok := gates.ParseEvidence("\"target\" -- " + where)
		if !ok {
			return reportRebaseRefusal(stdout, stderr, *fl.showJSON, *fl.dryRun, *fl.all, criterionRef(positional),
				evidenceRefusal{code: "invalid_to",
					message: fmt.Sprintf("%q is not FILE:LINE", where),
					fix:     "pass a repo-relative file and a line such as internal/x_test.go:42"})
		}
		to = parsed
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david evidence: %v\nfix: run david evidence rebase inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		var ce *workspace.ConfigError
		if errors.As(err, &ce) {
			fmt.Fprintf(stderr, "david evidence: %v\nfix: correct .david/config.yaml, then run david evidence rebase again\n", ce)
			return exitUsage
		}
		fmt.Fprintf(stderr, "david evidence: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david evidence: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}
	files := itemFiles(paths)
	read := treeReader(src)

	candidates, refusal := rebaseCandidates(items, files, positional, *fl.all)
	if refusal != nil {
		return reportRebaseRefusal(stdout, stderr, *fl.showJSON, *fl.dryRun, *fl.all, criterionRef(positional), *refusal)
	}
	if len(candidates) == 0 {
		return printRebaseOK(stdout, stderr, *fl.showJSON, *fl.dryRun, *fl.all, criterionRef(positional), nil, nil)
	}

	var (
		refusals []evidenceRefusal
		edits    []*fileEdit
		byPath   = map[string]*fileEdit{}
	)
	for _, cand := range candidates {
		edit := byPath[cand.path]
		if edit == nil {
			body, err := src.Read(cand.path)
			if err != nil {
				fmt.Fprintf(stderr, "david evidence: %v\nfix: pass a path that exists inside the workspace\n", err)
				return exitUsage
			}
			edit = &fileEdit{path: cand.path, orig: body, data: body}
			byPath[cand.path] = edit
			edits = append(edits, edit)
		}
		move, r := resolveRebase(cand, to, read)
		if r != nil {
			refusals = append(refusals, *r)
			continue
		}
		if move == nil {
			continue // already at that line and a no-op for this criterion
		}
		newData, _, err := set.ApplyCriterion(edit.data, set.CriterionEdit{
			ID:            cand.crit.ID,
			State:         string(cand.crit.State),
			Evidence:      move.To,
			EvidenceLevel: string(evidenceLevelOrNone(cand.crit.EvidenceLevel)),
		})
		if err != nil {
			var se *set.Error
			if errors.As(err, &se) {
				refusals = append(refusals, evidenceRefusal{code: "unsupported_layout", ref: cand.crit.ID, message: se.Message, fix: se.Fix})
				continue
			}
			fmt.Fprintf(stderr, "david evidence: %v\n", err)
			return exitUsage
		}
		edit.data = newData
		edit.moves = append(edit.moves, *move)
	}

	// Validation is check's own rule: a rebase that writes a file check then
	// refuses would be the inconsistency this gate exists to prevent. A file
	// that fails validation keeps its old bytes and every one of its moves is
	// reported as refused.
	var moves []rebaseMove
	for _, edit := range edits {
		if len(edit.moves) == 0 {
			continue
		}
		res := validate.Validate(validate.File{Path: edit.path, Data: edit.data})
		if len(res.Problems) > 0 {
			for _, m := range edit.moves {
				refusals = append(refusals, evidenceRefusal{code: "validation_failed", ref: m.Ref,
					message: res.Problems[0].Message, fix: res.Problems[0].Fix})
			}
			continue
		}
		moves = append(moves, edit.moves...)
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].Ref < moves[j].Ref })
	sort.SliceStable(refusals, func(i, j int) bool { return refusals[i].ref < refusals[j].ref })

	if !*fl.dryRun {
		for _, edit := range edits {
			if len(edit.moves) == 0 || bytes.Equal(edit.data, edit.orig) {
				continue
			}
			root := "."
			if fsrc, ok := src.(*fsSource); ok && fsrc.root != "" {
				root = fsrc.root
			}
			full := filepath.Join(root, filepath.FromSlash(edit.path))
			info, err := os.Stat(full)
			if err != nil {
				fmt.Fprintf(stderr, "david evidence: stat %s: %v\nfix: pass a path that exists inside the workspace\n", edit.path, err)
				return exitUsage
			}
			if err := writeFileAtomic(full, edit.data, info.Mode().Perm()); err != nil {
				fmt.Fprintf(stderr, "david evidence: write %s: %v\nfix: check the directory is writable, then run david evidence rebase again\n", edit.path, err)
				return exitUsage
			}
		}
	}
	return printRebaseOK(stdout, stderr, *fl.showJSON, *fl.dryRun, *fl.all, criterionRef(positional), moves, refusals)
}

// rebaseCandidates picks the criteria the verb may move. A named ref must be a
// passed or waived criterion with a citation; --all walks every requirement in
// load order and takes the same set.
func rebaseCandidates(items output.Items, files map[string][]string, positional []string, all bool) ([]rebaseCandidate, *evidenceRefusal) {
	if all {
		var out []rebaseCandidate
		for _, r := range items.Requirements {
			parent := r.ID
			list := files[parent]
			if len(list) != 1 {
				continue // an ambiguous or missing file is check's finding, not a rebase
			}
			for _, c := range r.Criteria {
				if !criterionCited(c) {
					continue
				}
				out = append(out, rebaseCandidate{path: list[0], crit: c})
			}
		}
		return out, nil
	}

	ref := criterionRef(positional)
	id, err := model.ParseID(ref)
	if err != nil || id.Kind != model.KindCriterion {
		return nil, &evidenceRefusal{code: "invalid_ref", ref: ref,
			message: fmt.Sprintf("%q is not a criterion ref", ref),
			fix:     "pass a criterion such as R14.1; set edits item states"}
	}
	for _, r := range items.Requirements {
		for _, c := range r.Criteria {
			if c.ID != ref {
				continue
			}
			parent := model.ID{Kind: model.KindRequirement, N: id.N}.String()
			list := files[parent]
			switch len(list) {
			case 0:
				return nil, &evidenceRefusal{code: "unresolved_ref", ref: ref,
					message: fmt.Sprintf("no requirement file has id %s", parent),
					fix:     "run david list to see valid ids"}
			case 1:
			default:
				return nil, &evidenceRefusal{code: "ambiguous_ref", ref: ref,
					message: fmt.Sprintf("%s is in %d files", parent, len(list)),
					fix:     "keep one file per id, then run david evidence rebase again"}
			}
			if !criterionCited(c) {
				return nil, &evidenceRefusal{code: "no_citation", ref: ref,
					message: "the criterion is not passed or waived with a quoted citation, so there is nothing to move",
					fix:     "run david pass " + ref + " to cite the line, or edit the file by hand"}
			}
			return []rebaseCandidate{{path: list[0], crit: c}}, nil
		}
	}
	return nil, &evidenceRefusal{code: "unresolved_ref", ref: ref,
		message: fmt.Sprintf("no requirement holds a criterion %s", ref),
		fix:     "run david show R" + fmt.Sprint(id.N) + " to see the criteria that requirement holds"}
}

// criterionCited reports whether a criterion is in the state that carries a
// quoted citation: passed or waived, with evidence that parses.
func criterionCited(c model.Criterion) bool {
	if c.State != model.CritPassed && c.State != model.CritWaived {
		return false
	}
	_, ok := gates.ParseEvidence(c.Evidence)
	return ok
}

// resolveRebase decides where one criterion's citation goes: the explicit --to
// line, or the single line in the cited file that holds the quote. A nil move
// with a nil refusal means there is nothing to write (the citation already
// points at the quote).
func resolveRebase(cand rebaseCandidate, to gates.EvidenceRef, read gates.LineReader) (*rebaseMove, *evidenceRefusal) {
	from, ok := gates.ParseEvidence(cand.crit.Evidence)
	if !ok {
		return nil, &evidenceRefusal{code: "no_citation", ref: cand.crit.ID,
			message: "the evidence is not a quoted citation",
			fix:     "run david pass " + cand.crit.ID + " to write the canonical form"}
	}
	target := from
	if to.Path != "" {
		target.Path, target.Line = to.Path, to.Line
		body, ok := read(target.Path)
		if !ok {
			return nil, &evidenceRefusal{code: "evidence_unresolved", ref: cand.crit.ID,
				message: fmt.Sprintf("%s does not exist in the working tree", target.Path),
				fix:     "pass a file that exists, or fix --to"}
		}
		lines := strings.Split(string(body), "\n")
		if target.Line > len(lines) {
			return nil, &evidenceRefusal{code: "evidence_unresolved", ref: cand.crit.ID,
				message: fmt.Sprintf("%s has %d line(s); line %d is past the end", target.Path, len(lines), target.Line),
				fix:     "pass a line the file has"}
		}
		if actual := strings.TrimSpace(lines[target.Line-1]); actual != from.Quote {
			return nil, &evidenceRefusal{code: "evidence_unresolved", ref: cand.crit.ID,
				message: fmt.Sprintf("%s:%d is %q, not %q", target.Path, target.Line, actual, from.Quote),
				fix:     "pass the line the quote is on, or fix the quote"}
		}
	} else {
		line, count := gates.UniqueQuoteLine(from, read)
		if count != 1 {
			return nil, &evidenceRefusal{code: "quote_not_unique", ref: cand.crit.ID,
				message: fmt.Sprintf("the quote %q occurs %d time(s) in %s; a rebase needs exactly one", from.Quote, count, from.Path),
				fix:     "pass --to FILE:LINE to choose the target line explicitly"}
		}
		target.Line = line
	}
	if target == from {
		return nil, nil
	}
	evidence := `"` + from.Quote + `" -- ` + target.Path + ":" + fmt.Sprint(target.Line)
	// Parse what will be written: a target the parser rejects never reaches a
	// file, exactly as pass guards its own scalar.
	if _, ok := gates.ParseEvidence(evidence); !ok {
		return nil, &evidenceRefusal{code: "invalid_to", ref: cand.crit.ID,
			message: fmt.Sprintf("%q does not compose to a cited line", evidence),
			fix:     "pass a repo-relative file and a line such as internal/x_test.go:42"}
	}
	return &rebaseMove{Ref: cand.crit.ID, File: cand.path, From: cand.crit.Evidence, To: evidence}, nil
}

// evidenceLevelOrNone keeps a criterion's declared level, defaulting an empty
// one to the model's own default so the pass-through write cannot introduce a
// blank scalar.
func evidenceLevelOrNone(l model.EvidenceLevel) model.EvidenceLevel {
	if l == "" {
		return model.EvNone
	}
	return l
}

// reportRebaseRefusal prints one whole-command refusal, in text or schema:1.
func reportRebaseRefusal(stdout, stderr io.Writer, asJSON, dryRun, all bool, ref string, r evidenceRefusal) int {
	if asJSON {
		payload := []output.Field{
			{Name: "ref", Value: ref},
			{Name: "dry_run", Value: dryRun},
			{Name: "all", Value: all},
			{Name: "moves", Value: []rebaseMove{}},
			{Name: "refusals", Value: []rebaseJSONRefusal{{Code: r.code, Ref: r.ref, Message: r.message, Fix: r.fix}}},
		}
		if b, err := output.BuildEnvelope("evidence", false, r.finding(), payload...); err == nil {
			fmt.Fprintf(stdout, "%s\n", b)
		}
		return exitFindings
	}
	fmt.Fprintf(stderr, "david evidence: %s: %s\nfix: %s\n", r.code, r.message, r.fix)
	return exitFindings
}

// printRebaseOK prints the moves, the refusals and the dry-run footer, then
// returns A8's code: 1 when any criterion was refused, 0 otherwise.
func printRebaseOK(stdout, stderr io.Writer, asJSON, dryRun, all bool, ref string, moves []rebaseMove, refusals []evidenceRefusal) int {
	if asJSON {
		jsonRefusals := make([]rebaseJSONRefusal, 0, len(refusals))
		for _, r := range refusals {
			jsonRefusals = append(jsonRefusals, rebaseJSONRefusal{Code: r.code, Ref: r.ref, Message: r.message, Fix: r.fix})
		}
		if moves == nil {
			moves = []rebaseMove{}
		}
		var finding any
		if len(refusals) > 0 {
			first := refusals[0].finding()
			finding = first
		}
		payload := []output.Field{
			{Name: "ref", Value: ref},
			{Name: "dry_run", Value: dryRun},
			{Name: "all", Value: all},
			{Name: "moves", Value: moves},
			{Name: "refusals", Value: jsonRefusals},
		}
		if b, err := output.BuildEnvelope("evidence", len(refusals) == 0, finding, payload...); err == nil {
			fmt.Fprintf(stdout, "%s\n", b)
		}
	} else {
		for _, m := range moves {
			fmt.Fprintf(stdout, "%s  %s -> %s  %s\n", m.Ref, m.From, m.To, m.File)
		}
		for _, r := range refusals {
			// A refusal is a diagnostic, not a result: it goes to stderr the
			// way pass and set print theirs, while the moves stay on stdout.
			fmt.Fprintf(stderr, "david evidence: %s: %s: %s\nfix: %s\n", r.code, r.ref, r.message, r.fix)
		}
		switch {
		case len(moves) == 0 && len(refusals) == 0:
			fmt.Fprintf(stdout, "no citation needs rebasing\n")
		case dryRun:
			fmt.Fprintf(stdout, "dry run: %d move(s) not written\n", len(moves))
		}
	}
	if len(refusals) > 0 {
		return exitFindings
	}
	return exitOK
}

// criterionRef is the single positional argument, or "" when the form does not
// carry one (--all).
func criterionRef(positional []string) string {
	if len(positional) == 1 {
		return positional[0]
	}
	return ""
}
