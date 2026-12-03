package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/cards"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// gateFlags is the single set of options gate parses from pflag.
type gateFlags struct {
	phase    *string
	mode     *string
	cards    *string
	strict   *bool
	noWaived *bool
	showJSON *bool
	format   *string
}

// bindGateFlags binds the S1 invocation to pflag.
func bindGateFlags(fs *pflag.FlagSet) *gateFlags {
	return &gateFlags{
		phase:    bindString(fs, "phase", "", "requirement phase to judge, matched exactly (required)"),
		mode:     bindString(fs, "mode", "merge", "verdict mode: merge (release) or dispatch (pre-work)"),
		cards:    bindString(fs, "cards", "", "candidate cards JSON from FILE, or from stdin when FILE is -"),
		strict:   bindBool(fs, "strict", false, "treat check warnings as errors too"),
		noWaived: bindBool(fs, "no-waived", false, "do not accept waived criteria"),
		showJSON: bindBool(fs, "json", false, "print one schema:1 verdict object"),
		format:   bindString(fs, "format", "text", "output format: text or github"),
	}
}

const gateFlagFix = "pass --phase <version>, optionally --mode, --cards, --strict, --no-waived, --json or --format"

func newGateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gate",
		Short: "print the acceptance verdict for a release phase (read-only)",
		Long: "gate answers one question with a process exit code: is this release\n" +
			"phase accepted? It composes the model, validate, check and card code\n" +
			"paths and writes nothing.\n\n" +
			"merge (the default) demands that every requirement whose phase matches\n" +
			"has criteria and that every criterion is passed or waived; validate\n" +
			"must report 0 problems and check 0 errors (0 warnings too under\n" +
			"--strict). --no-waived makes a waived criterion a finding.\n\n" +
			"dispatch is the pre-work verdict and requires --cards: the phase must\n" +
			"exist, validate and check must be clean, and every candidate card must\n" +
			"cite a known F#/R# that has criteria. Criterion state is not consulted\n" +
			"because the work has not started.\n\n" +
			"Candidate cards are the active cards by the same active_card_statuses\n" +
			"rule sync uses. --cards accepts the bare array `hermes kanban list\n" +
			"--json` emits or the schema:1 object.\n\n" +
			"Exit codes: 0 accepted, 1 findings, 2 cannot run.",
		Example: "  david gate --phase v1.2.0\n" +
			"  david gate --phase v1.2.0 --no-waived --json\n" +
			"  david gate --phase v1.2.0 --mode dispatch --cards -",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	cmd.SetFlagErrorFunc(flagErrorFunc("gate", gateFlagFix))
	fl := bindGateFlags(cmd.Flags())
	cmd.RunE = verbRun("gate", func(_ *cobra.Command, positional []string) int {
		return runGateBody(fl, positional, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
	})
	return cmd
}

// runGate is the injectable I/O entry point. It keeps the supplied reader:
// --cards - must consume the caller's stdin, never os.Stdin.
func runGate(args []string, stdout, stderr io.Writer, stdin io.Reader) int {
	cmd := newGateCmd()
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if stdin != nil {
		cmd.SetIn(stdin)
	}
	cmd.SetArgs(normalizeLegacyFlags(cmd, args))
	if err := cmd.Execute(); err != nil {
		return reportError(stderr, err)
	}
	return exitOK
}

// gateFinding is one failed assertion in S1's table. file is the item's own
// file for the GitHub annotation; it is deliberately not part of the JSON
// schema, which addresses a finding by ref.
type gateFinding struct {
	Code    string `json:"code"`
	Ref     string `json:"ref"`
	Message string `json:"message"`
	Fix     string `json:"fix"`

	file string
}

// gateCounts is the schema:1 counts object.
type gateCounts struct {
	Requirements      int `json:"requirements"`
	CriteriaTotal     int `json:"criteria_total"`
	CriteriaPassed    int `json:"criteria_passed"`
	CriteriaWaived    int `json:"criteria_waived"`
	CriteriaNotPassed int `json:"criteria_not_passed"`
	CardsTotal        int `json:"cards_total"`
	CardsCited        int `json:"cards_cited"`
}

// gateVerdict is the one schema:1 object S1 defines.
type gateVerdict struct {
	Schema   int           `json:"schema"`
	Phase    string        `json:"phase"`
	Mode     string        `json:"mode"`
	Accepted bool          `json:"accepted"`
	Counts   gateCounts    `json:"counts"`
	Findings []gateFinding `json:"findings"`
}

// runGateBody is the only I/O in the verb. It returns the A8 exit code: 0
// accepted, 1 findings, 2 cannot run.
func runGateBody(fl *gateFlags, positional []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(positional) != 0 {
		fmt.Fprintf(stderr, "david gate: takes no arguments, got %d\nfix: run david gate --phase <version>\n", len(positional))
		return exitUsage
	}
	switch *fl.format {
	case "text", "github":
	default:
		fmt.Fprintf(stderr, "david gate: unknown --format %q\nfix: use --format text or --format github\n", *fl.format)
		return exitUsage
	}
	mode := *fl.mode
	switch mode {
	case "merge", "dispatch":
	default:
		fmt.Fprintf(stderr, "david gate: unknown --mode %q\nfix: use --mode merge or --mode dispatch\n", mode)
		return exitUsage
	}
	phase := *fl.phase
	if phase == "" {
		fmt.Fprintf(stderr, "david gate: --phase is required\nfix: pass --phase <version>, for example --phase v1.2.0\n")
		return exitUsage
	}
	if mode == "dispatch" && *fl.cards == "" {
		fmt.Fprintf(stderr, "david gate --mode dispatch: --cards is required\nfix: pass --cards FILE or --cards -\n")
		return exitUsage
	}

	// The cards file is read before the workspace: an unreadable or malformed
	// input is exit 2, and no verdict can be built from it in either mode.
	var doc cards.Document
	if *fl.cards != "" {
		data, err := readGateCards(*fl.cards, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "david gate --cards %s: %v\nfix: pass a readable cards file, or --cards - on stdin\n", describeCards(*fl.cards), err)
			return exitUsage
		}
		doc, err = cards.Parse(data)
		if err != nil {
			fmt.Fprintf(stderr, "david gate --cards %s: %v\nfix: pass a cards array or one JSON object with schema 1\n", describeCards(*fl.cards), err)
			return exitUsage
		}
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david gate: %v\nfix: run david gate inside a git repository\n", err)
		return exitUsage
	}
	ws, err := workspace.Find(src, ".")
	if err != nil {
		var cfgErr *workspace.ConfigError
		if errors.As(err, &cfgErr) {
			for _, p := range cfgErr.Problems {
				fmt.Fprintln(stderr, p.String())
			}
			fmt.Fprintln(stderr, "fix: correct .david/config.yaml, then run david gate again")
			return exitUsage
		}
		fmt.Fprintf(stderr, "david gate: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}
	paths, err := src.List()
	if err != nil {
		fmt.Fprintf(stderr, "david gate: list workspace: %v\nfix: check the workspace is readable\n", err)
		return exitUsage
	}
	items, _ := loadItems(src)
	files := itemFiles(paths)
	fileFor := func(ref string) string {
		if ref == "" {
			return ""
		}
		if id, perr := model.ParseID(ref); perr == nil && id.Kind == model.KindCriterion {
			ref = model.ID{Kind: model.KindRequirement, N: id.N}.String()
		}
		if list := files[ref]; len(list) > 0 {
			return list[0]
		}
		return ""
	}

	// validate: one file at a time, every problem reported.
	vfiles := make([]validate.File, 0, len(paths))
	for _, p := range paths {
		if _, ok := validate.KindFor(p); !ok {
			continue
		}
		data, rerr := src.Read(p)
		if rerr != nil {
			fmt.Fprintf(stderr, "david gate: cannot read %s: %v\nfix: pass a workspace whose files are readable\n", p, rerr)
			return exitUsage
		}
		vfiles = append(vfiles, validate.File{Path: p, Data: data})
	}
	results, _ := validate.ValidateAll(vfiles)

	// check: the shared finding assembler, so gate counts exactly what check
	// counts (GD-46). The modes gate does not share (--rev, --diff) are absent.
	_, checkFindings := assembleFindings(items, ws.Config, paths, treeReader(src), src)

	modelFindings := make([]gateFinding, 0)
	var counts gateCounts

	var phaseReqs []model.Requirement
	reqByID := make(map[string]*model.Requirement, len(items.Requirements))
	for i := range items.Requirements {
		r := &items.Requirements[i]
		reqByID[r.ID] = r
		if r.Phase == phase {
			phaseReqs = append(phaseReqs, *r)
		}
	}
	counts.Requirements = len(phaseReqs)

	if len(phaseReqs) == 0 {
		modelFindings = append(modelFindings, gateFinding{
			Code: "gate_no_requirements", Ref: phase,
			Message: fmt.Sprintf("no requirement has phase %q", phase),
			Fix:     "register a requirement with this phase, or check the spelling of --phase",
		})
	}

	for _, r := range phaseReqs {
		for _, c := range r.Criteria {
			counts.CriteriaTotal++
			switch c.State {
			case model.CritPassed:
				counts.CriteriaPassed++
			case model.CritWaived:
				counts.CriteriaWaived++
				if mode == "merge" && *fl.noWaived {
					modelFindings = append(modelFindings, gateFinding{
						Code: "gate_waived", Ref: c.ID, file: fileFor(c.ID),
						Message: "criterion is waived and --no-waived was given",
						Fix:     fmt.Sprintf("prove %s, or drop --no-waived", c.ID),
					})
				}
			default:
				counts.CriteriaNotPassed++
				if mode == "merge" {
					modelFindings = append(modelFindings, gateFinding{
						Code: "gate_criterion_not_passed", Ref: c.ID, file: fileFor(c.ID),
						Message: fmt.Sprintf("criterion is %s", string(c.State)),
						Fix:     fmt.Sprintf("prove %s and run david pass %s with evidence", c.ID, c.ID),
					})
				}
			}
		}
		if mode == "merge" && len(r.Criteria) == 0 {
			modelFindings = append(modelFindings, gateFinding{
				Code: "gate_no_criteria", Ref: r.ID, file: fileFor(r.ID),
				Message: "requirement has no criteria",
				Fix:     fmt.Sprintf("add at least one criterion to %s", r.ID),
			})
		}
	}

	for _, r := range results {
		for _, p := range r.Problems {
			ref := p.Path
			if ref == "" {
				ref = r.Path
			}
			modelFindings = append(modelFindings, gateFinding{
				Code: "gate_validate_problem", Ref: ref, file: ref,
				Message: p.Message, Fix: p.Fix,
			})
		}
	}

	for _, f := range checkFindings {
		if f.Severity == workspace.SevWarning && !*fl.strict {
			continue
		}
		ref := f.Ref
		if ref == "" {
			ref = f.File
		}
		message := f.Message
		if message == "" {
			message = f.Code
		} else if f.Code != "" {
			message = f.Code + ": " + message
		}
		file := f.File
		if file == "" {
			file = fileFor(f.Ref)
		}
		modelFindings = append(modelFindings, gateFinding{
			Code: "gate_check_error", Ref: ref, file: file,
			Message: message, Fix: f.Fix,
		})
	}

	cardFindings := make([]gateFinding, 0)
	if *fl.cards != "" {
		known := make(map[string]bool)
		for _, r := range items.Requirements {
			known[r.ID] = true
			for _, c := range r.Criteria {
				known[c.ID] = true
			}
		}
		for _, f := range items.Features {
			known[f.ID] = true
		}
		for _, s := range items.Specs {
			known[s.ID] = true
		}
		for _, v := range items.Reviews {
			known[v.ID] = true
		}
		for _, d := range items.Documents {
			known[d.ID] = true
		}

		for _, card := range doc.Cards {
			if !cards.IsActive(card.Status, ws.Config.ActiveCardStatuses) {
				continue
			}
			counts.CardsTotal++
			if card.Cites {
				counts.CardsCited++
			}
			if mode != "dispatch" {
				continue
			}
			citesProduct := false
			for _, ref := range card.Refs {
				id, perr := model.ParseID(ref)
				if perr != nil {
					continue
				}
				if id.Kind == model.KindRequirement || id.Kind == model.KindCriterion || id.Kind == model.KindFeature {
					citesProduct = true
				}
				if !known[ref] {
					cardFindings = append(cardFindings, gateFinding{
						Code: "gate_card_unknown_ref", Ref: card.ID,
						Message: fmt.Sprintf("cites unknown item %s", ref),
						Fix:     fmt.Sprintf("add %s to the workspace or remove it from the card", ref),
					})
					continue
				}
				if id.Kind == model.KindRequirement && len(reqByID[ref].Criteria) == 0 {
					cardFindings = append(cardFindings, gateFinding{
						Code: "gate_card_ref_without_criteria", Ref: card.ID,
						Message: fmt.Sprintf("cites %s, which has no criteria", ref),
						Fix:     fmt.Sprintf("add at least one criterion to %s", ref),
					})
				}
			}
			if !citesProduct {
				message := "candidate card cites no product item"
				if card.Cites {
					message = "candidate card cites no F# or R#"
				}
				cardFindings = append(cardFindings, gateFinding{
					Code: "gate_card_uncited", Ref: card.ID,
					Message: message,
					Fix:     "add a product: line with at least one F# or R# to the card",
				})
			}
		}
	}

	sortByRef(modelFindings)
	sortByRef(cardFindings)
	findings := make([]gateFinding, 0, len(modelFindings)+len(cardFindings))
	findings = append(findings, modelFindings...)
	findings = append(findings, cardFindings...)

	verdict := gateVerdict{
		Schema: 1, Phase: phase, Mode: mode,
		Accepted: len(findings) == 0, Counts: counts, Findings: findings,
	}

	switch {
	case *fl.showJSON:
		b, jerr := json.Marshal(verdict)
		if jerr != nil {
			fmt.Fprintf(stderr, "david gate: render json: %v\n", jerr)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
	case *fl.format == "github":
		fmt.Fprint(stdout, renderGateAnnotations(verdict))
	default:
		fmt.Fprint(stdout, renderGateText(verdict))
	}

	if verdict.Accepted {
		return exitOK
	}
	return exitFindings
}

// sortByRef orders one finding group by ref, keeping generation order for
// findings that share one.
func sortByRef(findings []gateFinding) {
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Ref < findings[j].Ref })
}

// readGateCards reads the --cards source, keeping --cards - on the injected
// stdin so a caller can drive the verb in a test.
func readGateCards(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		if stdin == nil {
			return nil, fmt.Errorf("no input reader")
		}
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// renderGateText is the compact contract: "<ref>: <message>", a "fix:" line
// when there is one, then the verdict line.
func renderGateText(v gateVerdict) string {
	var b strings.Builder
	for _, f := range v.Findings {
		if f.Ref != "" {
			fmt.Fprintf(&b, "%s: %s\n", f.Ref, f.Message)
		} else {
			fmt.Fprintf(&b, "%s\n", f.Message)
		}
		if f.Fix != "" {
			fmt.Fprintf(&b, "fix: %s\n", f.Fix)
		}
	}
	if v.Accepted {
		b.WriteString("gate: accepted\n")
	} else {
		fmt.Fprintf(&b, "gate: not accepted (%d findings)\n", len(v.Findings))
	}
	return b.String()
}

// githubEscape implements GitHub's workflow-command escaping.
func githubEscape(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\r", "%0D")
	return strings.ReplaceAll(s, "\n", "%0A")
}

// renderGateAnnotations is one annotation per finding. The file is the item's
// own file and no line is emitted: the model does not track a criterion line.
func renderGateAnnotations(v gateVerdict) string {
	var b strings.Builder
	for _, f := range v.Findings {
		message := f.Message
		if f.Ref != "" {
			message = f.Ref + " " + message
		}
		if f.Fix != "" {
			message += "; fix: " + f.Fix
		}
		if f.file != "" {
			fmt.Fprintf(&b, "::error file=%s::%s\n", githubEscape(f.file), githubEscape(message))
		} else {
			fmt.Fprintf(&b, "::error::%s\n", githubEscape(message))
		}
	}
	return b.String()
}
