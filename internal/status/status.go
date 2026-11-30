// Package status is the pure dashboard behind `david status`. It takes decoded
// items, the workspace index, and the problem counts already computed by the
// command layer from validate's and check's pure rule packages. It calls
// internal/next for the next action instead of deriving that rule again, reads
// no file, writes no file and holds no package-level state.
package status

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/next"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// Input is everything the dashboard needs. The command layer owns the I/O that
// produces Items, Index, Paths and the two problem counts.
type Input struct {
	Root             string
	Items            output.Items
	Index            workspace.Index
	Config           model.Config
	Paths            []string
	ValidateKnown    bool
	ValidateProblems int
	CheckKnown       bool
	CheckErrors      int
	CheckWarnings    int
}

// StateCount is one state's count for one kind.
type StateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

// KindCounts is the fixed-order count row for one item kind.
type KindCounts struct {
	Kind   string       `json:"kind"`
	Total  int          `json:"total"`
	States []StateCount `json:"states"`
}

// RequirementProgress is a requirement's criteria ratio: passed or waived over
// every criterion nested in it (PRD section 7's "A:n/m" rule).
type RequirementProgress struct {
	Ref    string `json:"ref"`
	Passed int    `json:"passed"`
	Total  int    `json:"total"`
}

// GroupProgress is a feature's requirement ratio: requirements in state done
// over every requirement the feature links.
type GroupProgress struct {
	Ref   string `json:"ref"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// PhaseProgress is a phase's requirement ratio, computed from the phase field
// stored on each requirement.
type PhaseProgress struct {
	Phase string `json:"phase"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// SeverityCount is the number of pending reviews at one severity.
type SeverityCount struct {
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

// PendingReview is one pending review in owner order (severity, then id).
type PendingReview struct {
	ID       string         `json:"id"`
	Severity model.Severity `json:"severity"`
	Blocks   []string       `json:"blocks"`
}

// Problems carries the validate and check counts. A nil pointer means the
// count could not be computed without I/O the command did not do; Unknown
// names those counts so the reader is never shown a guessed number.
type Problems struct {
	Validate      *int     `json:"validate"`
	CheckErrors   *int     `json:"check_errors"`
	CheckWarnings *int     `json:"check_warnings"`
	Unknown       []string `json:"unknown"`
}

// Report is the whole dashboard.
type Report struct {
	Root         string
	Counts       []KindCounts
	Requirements []RequirementProgress
	Features     []GroupProgress
	Phases       []PhaseProgress
	Severity     []SeverityCount
	Pending      []PendingReview
	Next         next.Result
	Problems     Problems
}

func intp(n int) *int { return &n }

// statesFor returns the fixed PRD section 7 enumeration for a RefItem kind.
func statesFor(kind string) []string {
	switch kind {
	case "R":
		return stringStates(model.ReqStates())
	case "F":
		return stringStates(model.FeatureStates())
	case "S":
		return stringStates(model.SpecStates())
	case "REV":
		return stringStates(model.ReviewStates())
	case "DOC":
		return stringStates(model.DocStates())
	}
	return nil
}

func stringStates[T ~string](in []T) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, string(s))
	}
	return out
}

// Build computes every dashboard field. Counts walk the workspace index, so
// their order comes from BuildIndex (kind, numeric id, file), never from a map.
func Build(in Input) (Report, error) {
	rep := Report{
		Root:         in.Root,
		Counts:       []KindCounts{},
		Requirements: []RequirementProgress{},
		Features:     []GroupProgress{},
		Phases:       []PhaseProgress{},
		Severity:     []SeverityCount{},
		Pending:      []PendingReview{},
		Problems: Problems{
			Unknown: []string{},
		},
	}
	if in.ValidateKnown {
		rep.Problems.Validate = intp(in.ValidateProblems)
	} else {
		rep.Problems.Unknown = append(rep.Problems.Unknown, "validate")
	}
	if in.CheckKnown {
		rep.Problems.CheckErrors = intp(in.CheckErrors)
		rep.Problems.CheckWarnings = intp(in.CheckWarnings)
	} else {
		rep.Problems.Unknown = append(rep.Problems.Unknown, "check")
	}

	reqByID := make(map[string]*model.Requirement, len(in.Items.Requirements))
	featByID := make(map[string]*model.Feature, len(in.Items.Features))
	specByID := make(map[string]*model.Spec, len(in.Items.Specs))
	revByID := make(map[string]*model.ReviewItem, len(in.Items.Reviews))
	docByID := make(map[string]*model.Document, len(in.Items.Documents))
	for i := range in.Items.Requirements {
		v := &in.Items.Requirements[i]
		if _, ok := reqByID[v.ID]; !ok {
			reqByID[v.ID] = v
		}
	}
	for i := range in.Items.Features {
		v := &in.Items.Features[i]
		if _, ok := featByID[v.ID]; !ok {
			featByID[v.ID] = v
		}
	}
	for i := range in.Items.Specs {
		v := &in.Items.Specs[i]
		if _, ok := specByID[v.ID]; !ok {
			specByID[v.ID] = v
		}
	}
	for i := range in.Items.Reviews {
		v := &in.Items.Reviews[i]
		if _, ok := revByID[v.ID]; !ok {
			revByID[v.ID] = v
		}
	}
	for i := range in.Items.Documents {
		v := &in.Items.Documents[i]
		if _, ok := docByID[v.ID]; !ok {
			docByID[v.ID] = v
		}
	}

	stateOf := func(kind, ref string) string {
		switch kind {
		case "R":
			if v := reqByID[ref]; v != nil {
				return string(v.State)
			}
		case "F":
			if v := featByID[ref]; v != nil {
				return string(v.State)
			}
		case "S":
			if v := specByID[ref]; v != nil {
				return string(v.State)
			}
		case "REV":
			if v := revByID[ref]; v != nil {
				return string(v.State)
			}
		case "DOC":
			if v := docByID[ref]; v != nil {
				return string(v.State)
			}
		}
		return ""
	}

	counts := make(map[string]map[string]int, 6)
	for _, kind := range []string{"R", "F", "S", "REV", "DOC", "C"} {
		counts[kind] = make(map[string]int)
	}
	for _, it := range in.Index.Items {
		states := statesFor(it.Kind)
		if states == nil {
			continue
		}
		if state := stateOf(it.Kind, it.Ref); state != "" {
			counts[it.Kind][state]++
		}
	}
	// Criteria are nested, but the index claims their ids; counting them in
	// index order keeps this pass independent of the order of requirement files.
	for _, it := range in.Index.Items {
		if it.Kind != "R" {
			continue
		}
		r := reqByID[it.Ref]
		if r == nil {
			continue
		}
		for _, c := range r.Criteria {
			counts["C"][string(c.State)]++
		}
	}
	for _, kind := range []string{"R", "F", "S", "REV", "DOC", "C"} {
		row := KindCounts{Kind: kind, States: []StateCount{}}
		fixed := statesFor(kind)
		if kind == "C" {
			fixed = stringStates(model.CriterionStates())
		}
		seen := make(map[string]bool, len(counts[kind]))
		for _, state := range fixed {
			seen[state] = true
			row.States = append(row.States, StateCount{State: state, Count: counts[kind][state]})
			row.Total += counts[kind][state]
		}
		extra := make([]string, 0)
		for state := range counts[kind] {
			if !seen[state] {
				extra = append(extra, state)
			}
		}
		sort.Strings(extra)
		for _, state := range extra {
			row.States = append(row.States, StateCount{State: state, Count: counts[kind][state]})
			row.Total += counts[kind][state]
		}
		rep.Counts = append(rep.Counts, row)
	}

	// Progress: a criterion counts as passed when it is passed or waived (PRD
	// section 7); a requirement counts as done only in state done. Dropped
	// requirements stay in the denominator: a progress ratio reports the work
	// the index holds, and check owns the rule about whether a state is valid.
	for _, it := range in.Index.Items {
		if it.Kind != "R" {
			continue
		}
		r := reqByID[it.Ref]
		if r == nil {
			continue
		}
		passed := 0
		for _, c := range r.Criteria {
			if c.State == model.CritPassed || c.State == model.CritWaived {
				passed++
			}
		}
		rep.Requirements = append(rep.Requirements, RequirementProgress{
			Ref: r.ID, Passed: passed, Total: len(r.Criteria),
		})
	}
	for _, it := range in.Index.Items {
		if it.Kind != "F" {
			continue
		}
		f := featByID[it.Ref]
		if f == nil {
			continue
		}
		seen := make(map[string]bool, len(f.Requirements))
		total := 0
		done := 0
		for _, ref := range f.Requirements {
			if seen[ref] {
				continue
			}
			seen[ref] = true
			total++
			if r := reqByID[ref]; r != nil && r.State == model.ReqDone {
				done++
			}
		}
		rep.Features = append(rep.Features, GroupProgress{Ref: f.ID, Done: done, Total: total})
	}

	phases := make([]string, 0, len(in.Config.Phases))
	phaseSeen := make(map[string]bool, len(in.Config.Phases))
	for _, p := range in.Config.Phases {
		if p == "" || phaseSeen[p] {
			continue
		}
		phaseSeen[p] = true
		phases = append(phases, p)
	}
	extras := make([]string, 0)
	for _, it := range in.Index.Items {
		if it.Kind != "R" {
			continue
		}
		if r := reqByID[it.Ref]; r != nil && r.Phase != "" && !phaseSeen[r.Phase] {
			phaseSeen[r.Phase] = true
			extras = append(extras, r.Phase)
		}
	}
	sort.Strings(extras)
	phases = append(phases, extras...)
	for _, phase := range phases {
		row := PhaseProgress{Phase: phase}
		for _, it := range in.Index.Items {
			if it.Kind != "R" {
				continue
			}
			r := reqByID[it.Ref]
			if r == nil || r.Phase != phase {
				continue
			}
			row.Total++
			if r.State == model.ReqDone {
				row.Done++
			}
		}
		rep.Phases = append(rep.Phases, row)
	}

	severityCounts := make(map[string]int)
	for _, v := range gates.SortReviews(in.Items.Reviews) {
		if v.State != model.RevPending {
			continue
		}
		severityCounts[string(v.Severity)]++
		blocks := append([]string{}, v.Blocks...)
		rep.Pending = append(rep.Pending, PendingReview{ID: v.ID, Severity: v.Severity, Blocks: blocks})
	}
	sevFixed := stringStates(model.Severities())
	for _, sev := range sevFixed {
		rep.Severity = append(rep.Severity, SeverityCount{Severity: sev, Count: severityCounts[sev]})
	}
	sevExtra := make([]string, 0)
	for sev := range severityCounts {
		known := false
		for _, fixed := range sevFixed {
			if sev == fixed {
				known = true
				break
			}
		}
		if !known {
			sevExtra = append(sevExtra, sev)
		}
	}
	sort.Strings(sevExtra)
	for _, sev := range sevExtra {
		rep.Severity = append(rep.Severity, SeverityCount{Severity: sev, Count: severityCounts[sev]})
	}

	actions, err := next.Decide(next.Input{
		Requirements: in.Items.Requirements,
		Features:     in.Items.Features,
		Specs:        in.Items.Specs,
		Reviews:      in.Items.Reviews,
		Paths:        in.Paths,
		DocsRoot:     in.Config.DocsRoot,
	}, next.Options{Limit: 1})
	if err != nil {
		return Report{}, fmt.Errorf("next action: %w", err)
	}
	if len(actions) == 0 {
		return Report{}, fmt.Errorf("next action: internal/next returned no result")
	}
	rep.Next = actions[0]
	return rep, nil
}

func countText(n *int) string {
	if n == nil {
		return "unknown"
	}
	return strconv.Itoa(*n)
}

// Text renders the compact dashboard. Every order is fixed by the renderer or
// by Build; no map is iterated here.
func Text(rep Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "workspace: %s\n", rep.Root)
	b.WriteString("counts:\n")
	for _, row := range rep.Counts {
		parts := []string{row.Kind}
		for _, sc := range row.States {
			parts = append(parts, sc.State+"="+strconv.Itoa(sc.Count))
		}
		parts = append(parts, "total="+strconv.Itoa(row.Total))
		b.WriteString("  " + strings.Join(parts, "  ") + "\n")
	}
	b.WriteString("progress:\n")
	if len(rep.Requirements)+len(rep.Features)+len(rep.Phases) == 0 {
		b.WriteString("  -\n")
	}
	for _, p := range rep.Requirements {
		fmt.Fprintf(&b, "  requirement %s  A:%d/%d\n", p.Ref, p.Passed, p.Total)
	}
	for _, p := range rep.Features {
		fmt.Fprintf(&b, "  feature %s  R:%d/%d\n", p.Ref, p.Done, p.Total)
	}
	for _, p := range rep.Phases {
		fmt.Fprintf(&b, "  phase %s  R:%d/%d\n", p.Phase, p.Done, p.Total)
	}
	b.WriteString("reviews:\n")
	parts := make([]string, 0, len(rep.Severity))
	for _, sc := range rep.Severity {
		parts = append(parts, sc.Severity+"="+strconv.Itoa(sc.Count))
	}
	if len(parts) == 0 {
		parts = append(parts, "none")
	}
	b.WriteString("  " + strings.Join(parts, "  ") + "\n")
	if len(rep.Pending) == 0 {
		b.WriteString("  -\n")
	}
	for _, v := range rep.Pending {
		blocks := "-"
		if len(v.Blocks) > 0 {
			blocks = strings.Join(v.Blocks, ",")
		}
		fmt.Fprintf(&b, "  %s  %s  blocks %s\n", v.ID, v.Severity, blocks)
	}
	fmt.Fprintf(&b, "next: %s  %s  %s\n", rep.Next.Action, rep.Next.Item, rep.Next.Why)
	if rep.Problems.Validate == nil {
		b.WriteString("validate: unknown  run david validate for details\n")
	} else {
		fmt.Fprintf(&b, "validate: %d problems\n", *rep.Problems.Validate)
	}
	if rep.Problems.CheckErrors == nil || rep.Problems.CheckWarnings == nil {
		b.WriteString("check: unknown  run david check for details\n")
	} else {
		fmt.Fprintf(&b, "check: %d errors, %d warnings\n", *rep.Problems.CheckErrors, *rep.Problems.CheckWarnings)
	}
	if len(rep.Problems.Unknown) > 0 {
		fmt.Fprintf(&b, "unknown: %s\n", strings.Join(rep.Problems.Unknown, ","))
	}
	return b.String()
}

// jsonReport fixes the A8 field order of the versioned --json envelope.
type jsonReport struct {
	Schema    int          `json:"schema"`
	Command   string       `json:"command"`
	OK        bool         `json:"ok"`
	Workspace string       `json:"workspace"`
	Counts    []KindCounts `json:"counts"`
	Progress  jsonProgress `json:"progress"`
	Reviews   jsonReviews  `json:"reviews"`
	Next      next.Result  `json:"next"`
	Problems  Problems     `json:"problems"`
}

type jsonProgress struct {
	Requirements []RequirementProgress `json:"requirements"`
	Features     []GroupProgress       `json:"features"`
	Phases       []PhaseProgress       `json:"phases"`
}

type jsonReviews struct {
	Pending []SeverityCount `json:"pending"`
	Items   []PendingReview `json:"items"`
}

// JSON renders one schema:1 envelope. The bytes carry no trailing newline; the
// command layer adds one, as the other verbs do.
func JSON(rep Report) ([]byte, error) {
	return json.Marshal(jsonReport{
		Schema:    1,
		Command:   "status",
		OK:        true,
		Workspace: rep.Root,
		Counts:    rep.Counts,
		Progress: jsonProgress{
			Requirements: rep.Requirements,
			Features:     rep.Features,
			Phases:       rep.Phases,
		},
		Reviews:  jsonReviews{Pending: rep.Severity, Items: rep.Pending},
		Next:     rep.Next,
		Problems: rep.Problems,
	})
}
