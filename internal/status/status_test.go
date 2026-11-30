package status

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/next"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// indexOf builds the same minimum index input check's buildRefItems builds.
// It keeps these tests independent of the command layer while preserving the
// index's (kind, numeric id) order.
func indexOf(items output.Items) workspace.Index {
	var refs []workspace.RefItem
	for _, r := range items.Requirements {
		crit := make([]string, 0, len(r.Criteria))
		for _, c := range r.Criteria {
			crit = append(crit, c.ID)
		}
		refs = append(refs, workspace.RefItem{Ref: r.ID, Kind: "R", File: "docs/requirements/" + r.ID + ".yaml", Features: r.Features, Needs: r.Needs, Criteria: crit})
	}
	for _, f := range items.Features {
		refs = append(refs, workspace.RefItem{Ref: f.ID, Kind: "F", File: "docs/features/" + f.ID + ".md", Needs: f.Needs, Requirements: f.Requirements})
	}
	for _, s := range items.Specs {
		refs = append(refs, workspace.RefItem{Ref: s.ID, Kind: "S", File: "docs/specs/" + s.ID + ".md", Requirements: s.Requirements})
	}
	for _, v := range items.Reviews {
		refs = append(refs, workspace.RefItem{Ref: v.ID, Kind: "REV", File: "docs/reviews/" + v.ID + ".md"})
	}
	for _, d := range items.Documents {
		refs = append(refs, workspace.RefItem{Ref: d.ID, Kind: "DOC", File: "docs/supporting/" + d.ID + ".md"})
	}
	idx, _ := workspace.BuildIndex(refs)
	return idx
}

func req(id, phase string, state model.ReqState, priority model.Priority, criteria ...model.CriterionState) model.Requirement {
	out := model.Requirement{ID: id, Title: id + " title", Phase: phase, State: state, Priority: priority}
	for i, cs := range criteria {
		out.Criteria = append(out.Criteria, model.Criterion{ID: id + "." + string(rune('1'+i)), State: cs})
	}
	return out
}

func knownInput(items output.Items, cfg model.Config) Input {
	return Input{
		Root:             ".",
		Items:            items,
		Index:            indexOf(items),
		Config:           cfg,
		ValidateKnown:    true,
		ValidateProblems: 1,
		CheckKnown:       true,
		CheckErrors:      2,
		CheckWarnings:    0,
	}
}

func findCounts(rows []KindCounts, kind string) KindCounts {
	for _, row := range rows {
		if row.Kind == kind {
			return row
		}
	}
	return KindCounts{}
}

func findState(row KindCounts, state string) int {
	for _, sc := range row.States {
		if sc.State == state {
			return sc.Count
		}
	}
	return 0
}

func TestBuildCountsProgressReviews(t *testing.T) {
	items := output.Items{
		Requirements: []model.Requirement{
			req("R20", "v0.1", model.ReqDone, model.PriorityCould, model.CritPassed, model.CritNotRun),
			req("R14", "v0.1", model.ReqDraft, model.PriorityMust, model.CritNotRun),
			req("R30", "v0.2", model.ReqDone, model.PriorityShould, model.CritWaived),
			req("R40", "v0.2", model.ReqDropped, model.PriorityCould),
		},
		Features: []model.Feature{
			{ID: "F8", State: model.FeatPlanned, Requirements: []string{"R14", "R20", "R30", "R20"}},
			{ID: "F9", State: model.FeatCut, Requirements: []string{"R30"}},
		},
		Specs: []model.Spec{{ID: "S4", State: model.SpecDraft, Requirements: []string{"R14"}}},
		Reviews: []model.ReviewItem{
			{ID: "REV3", State: model.RevPending, Severity: model.SevHigh, Blocks: []string{"R14"}},
			{ID: "REV1", State: model.RevPending, Severity: model.SevLow},
			{ID: "REV5", State: model.RevApproved, Severity: model.SevHigh, Decision: "yes"},
		},
		Documents: []model.Document{{ID: "DOC5", State: model.DocCurrent}},
	}
	cfg := model.Config{Phases: []string{"v0.1", "v0.3"}}
	in := knownInput(items, cfg)
	rep, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if got := findState(findCounts(rep.Counts, "R"), "done"); got != 2 {
		t.Errorf("R done count = %d, want 2", got)
	}
	if got := findState(findCounts(rep.Counts, "R"), "draft"); got != 1 {
		t.Errorf("R draft count = %d, want 1", got)
	}
	if got := findCounts(rep.Counts, "R").Total; got != 4 {
		t.Errorf("R total = %d, want 4", got)
	}
	crit := findCounts(rep.Counts, "C")
	if findState(crit, "passed") != 1 || findState(crit, "waived") != 1 || findState(crit, "not_run") != 2 || crit.Total != 4 {
		t.Errorf("C counts = %+v, want passed=1 waived=1 not_run=2 total=4", crit)
	}
	revRow := findCounts(rep.Counts, "REV")
	if revRow.Total != 3 || findState(revRow, "pending") != 2 {
		t.Errorf("REV counts = %+v, want 3 total with 2 pending", revRow)
	}

	wantReq := []RequirementProgress{{Ref: "R14", Passed: 0, Total: 1}, {Ref: "R20", Passed: 1, Total: 2}, {Ref: "R30", Passed: 1, Total: 1}, {Ref: "R40", Passed: 0, Total: 0}}
	if !reflect.DeepEqual(rep.Requirements, wantReq) {
		t.Errorf("requirement progress = %+v, want %+v", rep.Requirements, wantReq)
	}
	wantFeat := []GroupProgress{{Ref: "F8", Done: 2, Total: 3}, {Ref: "F9", Done: 1, Total: 1}}
	if !reflect.DeepEqual(rep.Features, wantFeat) {
		t.Errorf("feature progress = %+v, want %+v (duplicate link must not inflate the denominator)", rep.Features, wantFeat)
	}
	wantPhases := []PhaseProgress{{Phase: "v0.1", Done: 1, Total: 2}, {Phase: "v0.3", Done: 0, Total: 0}, {Phase: "v0.2", Done: 1, Total: 2}}
	if !reflect.DeepEqual(rep.Phases, wantPhases) {
		t.Errorf("phase progress = %+v, want %+v (config order, then undeclared phases sorted)", rep.Phases, wantPhases)
	}
	wantSev := []SeverityCount{{Severity: "high", Count: 1}, {Severity: "medium", Count: 0}, {Severity: "low", Count: 1}}
	if !reflect.DeepEqual(rep.Severity, wantSev) {
		t.Errorf("pending severities = %+v, want %+v", rep.Severity, wantSev)
	}
	wantPending := []PendingReview{{ID: "REV3", Severity: model.SevHigh, Blocks: []string{"R14"}}, {ID: "REV1", Severity: model.SevLow, Blocks: []string{}}}
	if !reflect.DeepEqual(rep.Pending, wantPending) {
		t.Errorf("pending reviews = %+v, want %+v", rep.Pending, wantPending)
	}
	if *rep.Problems.Validate != 1 || *rep.Problems.CheckErrors != 2 || *rep.Problems.CheckWarnings != 0 {
		t.Errorf("problem counts = %+v, want 1 validate, 2 errors, 0 warnings", rep.Problems)
	}
}

func nextInput(items output.Items, cfg model.Config) next.Input {
	return next.Input{
		Requirements: items.Requirements, Features: items.Features, Specs: items.Specs,
		Reviews: items.Reviews, Paths: []string{"docs/requirements/R1-x.yaml"}, DocsRoot: cfg.DocsRoot,
	}
}

// TestBuildNextCallsInternalNext is the anchor for the "summary ignores
// internal/next" mutant: the expected action is not the lowest id and not the
// first requirement in the file, but the result of next.Decide.
func TestBuildNextCallsInternalNext(t *testing.T) {
	cases := []struct {
		name   string
		items  output.Items
		action string
	}{
		{
			name: "priority beats lowest id",
			items: output.Items{Requirements: []model.Requirement{
				req("R1", "v0.1", model.ReqDraft, model.PriorityCould),
				req("R20", "v0.1", model.ReqDraft, model.PriorityMust),
			}},
			action: next.ActionDefine,
		},
		{
			name: "pending approval review beats eligible draft",
			items: output.Items{
				Requirements: []model.Requirement{
					req("R1", "v0.1", model.ReqDraft, model.PriorityCould),
					req("R20", "v0.1", model.ReqDraft, model.PriorityMust),
				},
				Reviews: []model.ReviewItem{{ID: "REV3", State: model.RevPending, Severity: model.SevHigh, RequiresUserApproval: true, Title: "Scope change", Blocks: []string{"R20"}}},
			},
			action: next.ActionUserReview,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := model.Config{DocsRoot: "docs"}
			rep, err := Build(knownInput(tc.items, cfg))
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			want, err := next.Decide(nextInput(tc.items, cfg), next.Options{Limit: 1})
			if err != nil {
				t.Fatalf("next.Decide: %v", err)
			}
			if !reflect.DeepEqual(rep.Next, want[0]) {
				t.Errorf("next = %+v, want internal/next result %+v", rep.Next, want[0])
			}
			if rep.Next.Action != tc.action {
				t.Errorf("next action = %q, want %q", rep.Next.Action, tc.action)
			}
			if rep.Next.Steps == "" {
				t.Error("next summary has no fixed steps: internal/next was not called")
			}
		})
	}
}

// TestBuildDenominators pins the three progress rules directly.
func TestBuildDenominators(t *testing.T) {
	items := output.Items{
		Requirements: []model.Requirement{
			req("R1", "p", model.ReqDone, model.PriorityMust, model.CritPassed, model.CritWaived, model.CritFailed, model.CritNotRun),
			req("R2", "p", model.ReqDropped, model.PriorityCould),
			req("R3", "q", model.ReqApproved, model.PriorityCould),
		},
		Features: []model.Feature{{ID: "F1", State: model.FeatPlanned, Requirements: []string{"R1", "R2", "R3"}}},
	}
	rep, err := Build(knownInput(items, model.Config{}))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := rep.Requirements[0]; got.Passed != 2 || got.Total != 4 {
		t.Errorf("R1 progress = %+v, want 2/4 (passed and waived only)", got)
	}
	if got := rep.Features[0]; got.Done != 1 || got.Total != 3 {
		t.Errorf("F1 progress = %+v, want 1/3 (dropped stays in the denominator)", got)
	}
	if got := rep.Phases[0]; got.Phase != "p" || got.Done != 1 || got.Total != 2 {
		t.Errorf("phase p progress = %+v, want 1/2", got)
	}
	if got := rep.Phases[1]; got.Phase != "q" || got.Done != 0 || got.Total != 1 {
		t.Errorf("phase q progress = %+v, want 0/1", got)
	}
}

func TestBuildUnknownCounts(t *testing.T) {
	in := knownInput(output.Items{}, model.Config{})
	in.ValidateKnown = false
	in.CheckKnown = false
	rep, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if rep.Problems.Validate != nil || rep.Problems.CheckErrors != nil || rep.Problems.CheckWarnings != nil {
		t.Errorf("unknown counts became numbers: %+v", rep.Problems)
	}
	if !reflect.DeepEqual(rep.Problems.Unknown, []string{"validate", "check"}) {
		t.Errorf("unknown list = %+v", rep.Problems.Unknown)
	}
	text := Text(rep)
	if !strings.Contains(text, "validate: unknown") || !strings.Contains(text, "check: unknown") || !strings.Contains(text, "unknown: validate,check") {
		t.Errorf("text does not say the counts are unknown:\n%s", text)
	}
	b, err := JSON(rep)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	var env map[string]any
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	problems := env["problems"].(map[string]any)
	if problems["validate"] != nil || problems["check_errors"] != nil {
		t.Errorf("JSON problem counts = %+v, want null", problems)
	}
}

func TestEmptyReportIsDeterministic(t *testing.T) {
	in := knownInput(output.Items{}, model.Config{Phases: []string{"v0.1"}})
	rep, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if rep.Next.Action != next.ActionDone {
		t.Errorf("empty next action = %q, want done", rep.Next.Action)
	}
	first := Text(rep)
	for i := 0; i < 20; i++ {
		again, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := Text(again); got != first {
			t.Fatalf("text changed between builds:\n%s\n---\n%s", first, got)
		}
	}
	b, err := JSON(rep)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	if env.Schema != 1 || env.Command != "status" || !env.OK {
		t.Errorf("envelope = %+v, want schema 1 command status ok true", env)
	}
}
