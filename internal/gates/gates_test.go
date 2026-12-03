package gates

import (
	"os"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const goodEvidence = `"checked" -- a.go:1`

func criterion(id string, state model.CriterionState, evidence string) model.Criterion {
	return model.Criterion{ID: id, Text: "check", State: state, Evidence: evidence}
}

func review(id string, state model.ReviewState, approval bool, blocks ...string) model.ReviewItem {
	return model.ReviewItem{ID: id, State: state, RequiresUserApproval: approval, Blocks: blocks}
}

// baseItems is a clean workspace: R14 is draft with one criterion, F8 planned,
// S4 draft, DOC5 current. Every state is below the gate it must satisfy.
func baseItems() output.Items {
	return output.Items{
		Requirements: []model.Requirement{{
			ID: "R14", State: model.ReqDraft, Rationale: "A dropped feed goes unnoticed.",
			Features: []string{"F8"}, Criteria: []model.Criterion{criterion("R14.1", model.CritNotRun, "")},
		}},
		Features:  []model.Feature{{ID: "F8", State: model.FeatPlanned, Requirements: []string{"R14"}, Specs: []string{"S4"}}},
		Specs:     []model.Spec{{ID: "S4", State: model.SpecDraft, Requirements: []string{"R14"}}},
		Documents: []model.Document{{ID: "DOC5", State: model.DocCurrent}},
	}
}

type wantFinding struct {
	code     string
	severity workspace.Severity
	ref      string
	field    string
}

func assertFindings(t *testing.T, got []workspace.Finding, want []wantFinding) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("findings = %d, want %d:\n got %+v\nwant %+v", len(got), len(want), got, want)
	}
	verbs := strings.Fields("add link set pass rewrite record name wait")
	for i, f := range got {
		w := want[i]
		if f.Code != w.code || f.Severity != w.severity || f.Ref != w.ref || f.Field != w.field {
			t.Errorf("finding[%d] = %+v, want code=%s severity=%s ref=%s field=%s", i, f, w.code, w.severity, w.ref, w.field)
		}
		if f.File != "" {
			t.Errorf("finding[%d] File = %q, want empty (the loader carries no paths)", i, f.File)
		}
		if f.Message == "" || strings.ContainsAny(f.Message, "\n\r") || strings.HasSuffix(f.Message, ".") {
			t.Errorf("finding[%d] Message = %q, want one line without a trailing period", i, f.Message)
		}
		first := strings.Fields(f.Fix)
		if len(first) == 0 {
			t.Errorf("finding[%d] Fix = %q, want a verb", i, f.Fix)
			continue
		}
		ok := false
		for _, v := range verbs {
			if first[0] == v {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("finding[%d] Fix = %q, want a fix starting with a verb", i, f.Fix)
		}
	}
}

func st(ref, field string) wantFinding {
	return wantFinding{code: "state_gate_unmet", severity: workspace.SevError, ref: ref, field: field}
}

func rv(ref, field string) wantFinding {
	return wantFinding{code: "review_gate_unmet", severity: workspace.SevError, ref: ref, field: field}
}

func bw(ref, field string) wantFinding {
	return wantFinding{code: "blocked_work", severity: workspace.SevError, ref: ref, field: field}
}

func free(ref, field string) wantFinding {
	return wantFinding{code: "evidence_free_text", severity: workspace.SevWarning, ref: ref, field: field}
}

func TestCheckTable(t *testing.T) {
	tests := []struct {
		name  string
		build func() output.Items
		want  []wantFinding
	}{
		// R approved
		{"R approved satisfied", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqApproved
			return it
		}, nil},
		{"R approved missing rationale", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqApproved
			it.Requirements[0].Rationale = ""
			return it
		}, []wantFinding{st("R14", "rationale")}},
		{"R approved missing feature", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqApproved
			it.Requirements[0].Features = nil
			return it
		}, []wantFinding{st("R14", "features")}},
		// R in_progress
		{"R in_progress satisfied", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecImplemented
			return it
		}, nil},
		{"R in_progress no approved spec", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			return it
		}, []wantFinding{st("R14", "specs")}},
		{"R in_progress no criterion", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Requirements[0].Criteria = nil
			it.Specs[0].State = model.SpecImplemented
			return it
		}, []wantFinding{st("R14", "criteria")}},
		{"R in_progress with only a superseded spec", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecSuperseded
			it.Specs[0].SupersededBy = "S9"
			return it
		}, []wantFinding{st("R14", "specs")}},
		// R done
		{"R done satisfied passed", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, goodEvidence)
			return it
		}, nil},
		{"R done satisfied waived", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritWaived, goodEvidence)
			return it
		}, nil},
		{"R done not_run names criterion", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDone
			return it
		}, []wantFinding{st("R14", "R14.1")}},
		{"R done failed", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritFailed, "")
			return it
		}, []wantFinding{st("R14", "R14.1")}},
		// R dropped
		{"R dropped satisfied", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDropped
			it.Requirements[0].StateReason = "superseded by R20"
			return it
		}, nil},
		{"R dropped missing reason", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqDropped
			return it
		}, []wantFinding{st("R14", "state_reason")}},
		// C evidence form
		{"C passed evidence accepted", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, goodEvidence)
			return it
		}, nil},
		{"C waived evidence accepted", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritWaived, `"yes" -- sub/a.go:12`)
			return it
		}, nil},
		{"C passed no evidence", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, "")
			return it
		}, []wantFinding{st("R14.1", "evidence")}},
		{"C waived no evidence", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritWaived, "")
			return it
		}, []wantFinding{st("R14.1", "evidence")}},
		// Evidence form and resolution moved to CheckEvidence (GD-13); these
		// four cases are pinned against a map-backed reader in evidence_test.go.
		{"C passed evidence without quotes", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, "x -- a.go:1")
			return it
		}, nil},
		{"C passed evidence with single dash", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, `"x" - a.go:1`)
			return it
		}, nil},
		{"C passed evidence line zero", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, `"x" -- a.go:0`)
			return it
		}, nil},
		{"C free text evidence warns", func() output.Items {
			it := baseItems()
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritNotRun, "x -- a.go:1")
			return it
		}, nil},
		// F shipped / cut
		{"F shipped satisfied", func() output.Items {
			it := baseItems()
			it.Features[0].State = model.FeatShipped
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritWaived, goodEvidence)
			return it
		}, nil},
		{"F shipped requirement in_progress", func() output.Items {
			it := baseItems()
			it.Features[0].State = model.FeatShipped
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecImplemented
			return it
		}, []wantFinding{st("F8", "requirements")}},
		{"F cut satisfied", func() output.Items {
			it := baseItems()
			it.Features[0].State = model.FeatCut
			it.Features[0].StateReason = "folded into F9"
			return it
		}, nil},
		{"F cut missing reason", func() output.Items {
			it := baseItems()
			it.Features[0].State = model.FeatCut
			return it
		}, []wantFinding{st("F8", "state_reason")}},
		// S approved / verified / superseded
		{"S approved satisfied", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecApproved
			it.Requirements[0].State = model.ReqApproved
			return it
		}, nil},
		{"S approved no requirement", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecApproved
			it.Specs[0].Requirements = nil
			return it
		}, []wantFinding{st("S4", "requirements")}},
		{"S approved requirement draft", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecApproved
			return it
		}, []wantFinding{st("S4", "requirements")}},
		{"S approved requirement in_progress", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecApproved
			it.Requirements[0].State = model.ReqInProgress
			return it
		}, nil},
		{"S approved requirement done", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecApproved
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, goodEvidence)
			return it
		}, nil},
		{"S verified satisfied", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecVerified
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritPassed, goodEvidence)
			return it
		}, nil},
		{"S verified criterion not passed", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecVerified
			return it
		}, []wantFinding{st("S4", "R14.1")}},
		{"S superseded satisfied", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecSuperseded
			it.Specs[0].SupersededBy = "S9"
			return it
		}, nil},
		{"S superseded missing", func() output.Items {
			it := baseItems()
			it.Specs[0].State = model.SpecSuperseded
			return it
		}, []wantFinding{st("S4", "superseded_by")}},
		// REV gates
		{"REV approved satisfied", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevApproved, Decision: "accept"}}
			return it
		}, nil},
		{"REV approved missing decision", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevApproved}}
			return it
		}, []wantFinding{rv("REV3", "decision")}},
		{"REV rejected satisfied", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevRejected, Reason: "out of scope"}}
			return it
		}, nil},
		{"REV rejected missing reason", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevRejected}}
			return it
		}, []wantFinding{rv("REV3", "reason")}},
		{"REV deferred satisfied", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevDeferred, Revisit: "after v1"}}
			return it
		}, nil},
		{"REV deferred missing revisit", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevDeferred}}
			return it
		}, []wantFinding{rv("REV3", "revisit")}},
		// DOC superseded
		{"DOC superseded satisfied", func() output.Items {
			it := baseItems()
			it.Documents[0].State = model.DocSuperseded
			it.Documents[0].SupersededBy = "DOC9"
			return it
		}, nil},
		{"DOC superseded missing", func() output.Items {
			it := baseItems()
			it.Documents[0].State = model.DocSuperseded
			return it
		}, []wantFinding{st("DOC5", "superseded_by")}},
		// blocked: true
		{"R blocked satisfied", func() output.Items {
			it := baseItems()
			it.Requirements[0].Blocked = true
			it.Requirements[0].BlockedReason = "waiting on F3"
			return it
		}, nil},
		{"R blocked missing reason", func() output.Items {
			it := baseItems()
			it.Requirements[0].Blocked = true
			return it
		}, []wantFinding{st("R14", "blocked_reason")}},
		{"F blocked satisfied", func() output.Items {
			it := baseItems()
			it.Features[0].Blocked = true
			it.Features[0].BlockedReason = "waiting on S3"
			return it
		}, nil},
		{"F blocked missing reason", func() output.Items {
			it := baseItems()
			it.Features[0].Blocked = true
			return it
		}, []wantFinding{st("F8", "blocked_reason")}},
		{"S blocked satisfied", func() output.Items {
			it := baseItems()
			it.Specs[0].Blocked = true
			it.Specs[0].BlockedReason = "waiting on R3"
			return it
		}, nil},
		{"S blocked missing reason", func() output.Items {
			it := baseItems()
			it.Specs[0].Blocked = true
			return it
		}, []wantFinding{st("S4", "blocked_reason")}},
		// blocked_work
		{"pending approval review blocks in_progress requirement", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecImplemented
			it.Reviews = []model.ReviewItem{review("REV3", model.RevPending, true, "R14")}
			return it
		}, []wantFinding{bw("R14", "state")}},
		{"pending approval review does not block draft", func() output.Items {
			it := baseItems()
			it.Reviews = []model.ReviewItem{review("REV3", model.RevPending, true, "R14")}
			return it
		}, nil},
		{"review without user approval does not block", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecImplemented
			it.Reviews = []model.ReviewItem{review("REV3", model.RevPending, false, "R14")}
			return it
		}, nil},
		{"approved review does not block", func() output.Items {
			it := baseItems()
			it.Requirements[0].State = model.ReqInProgress
			it.Specs[0].State = model.SpecImplemented
			it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevApproved, Decision: "accept", RequiresUserApproval: true, Blocks: []string{"R14"}}}
			return it
		}, nil},
		{"pending approval review blocks shipped feature", func() output.Items {
			it := baseItems()
			it.Features[0].State = model.FeatShipped
			it.Requirements[0].State = model.ReqDone
			it.Requirements[0].Criteria[0] = criterion("R14.1", model.CritWaived, goodEvidence)
			it.Reviews = []model.ReviewItem{review("REV3", model.RevPending, true, "F8")}
			return it
		}, []wantFinding{bw("F8", "state")}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertFindings(t, Check(tc.build(), model.Config{}), tc.want)
		})
	}
}

func TestRDoneNamesCriterion(t *testing.T) {
	items := baseItems()
	items.Requirements[0].State = model.ReqDone
	got := Check(items, model.Config{})
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want one", got)
	}
	if !strings.Contains(got[0].Message, "R14.1") || !strings.Contains(got[0].Fix, "R14.1") {
		t.Errorf("finding = %+v, want the NotRun criterion named in the message and the fix", got[0])
	}
	if !strings.Contains(got[0].Message, "not_run") {
		t.Errorf("finding = %+v, want the offending criterion state", got[0])
	}
}

func TestEvidenceForm(t *testing.T) {
	tests := []struct {
		evidence string
		wantOK   bool
	}{
		{`"x" -- a.go:1`, true},
		{`"checked line" -- sub/a.go:12`, true},
		{`x -- a.go:1`, false},
		{`"x" - a.go:1`, false},
		{`"x" -- a.go:0`, false},
		{`"x" -- a.go:01`, false},
		{`"" -- a.go:1`, false},
		{`"x" -- :1`, false},
		{`"x" -- a.go:1:2`, false},
	}
	for _, tc := range tests {
		if got := evidenceFormOK(tc.evidence); got != tc.wantOK {
			t.Errorf("evidenceFormOK(%q) = %v, want %v", tc.evidence, got, tc.wantOK)
		}
	}
}

func TestCheckSortOrderAndDeterminism(t *testing.T) {
	build := func() output.Items {
		it := baseItems()
		it.Requirements[0].State = model.ReqApproved // two R findings: features then rationale
		it.Requirements[0].Rationale = ""
		it.Requirements[0].Features = nil
		it.Features[0].State = model.FeatCut
		it.Specs[0].State = model.SpecSuperseded
		it.Reviews = []model.ReviewItem{{ID: "REV3", State: model.RevApproved}}
		it.Documents[0].State = model.DocSuperseded
		return it
	}
	first := Check(build(), model.Config{})
	want := []wantFinding{
		st("R14", "features"),
		st("R14", "rationale"),
		st("F8", "state_reason"),
		st("S4", "superseded_by"),
		rv("REV3", "decision"),
		st("DOC5", "superseded_by"),
	}
	assertFindings(t, first, want)

	it := build()
	reverse := output.Items{
		Documents:    it.Documents,
		Reviews:      it.Reviews,
		Specs:        it.Specs,
		Features:     it.Features,
		Requirements: it.Requirements,
	}
	second := Check(reverse, model.Config{})
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("input order leaked into output at %d:\nfirst  %+v\nsecond %+v", i, first[i], second[i])
		}
	}
}

// TestPureImports proves the production file stays free of I/O imports. The
// test file itself may read source; the gate table may not.
func TestPureImports(t *testing.T) {
	data, err := os.ReadFile("gates.go")
	if err != nil {
		t.Fatalf("read gates.go: %v", err)
	}
	src := string(data)
	start := strings.Index(src, "import (")
	end := strings.Index(src[start:], "\n)")
	if start < 0 || end < 0 {
		t.Fatal("gates.go has no parenthesised import block")
	}
	block := src[start : start+end]
	for _, forbidden := range []string{`"os"`, `"io"`, `"net"`, `"os/exec"`, `"time"`} {
		if strings.Contains(block, forbidden) {
			t.Errorf("internal/gates/gates.go imports forbidden package %s", forbidden)
		}
	}
}

// A workspace with requirements and no features is a shape david supports -
// its own repository is one - so approval cannot require a link that has no
// target. The criterion is what makes the requirement reviewable there.
func TestNoFeatureWorkspaceGatesOnCriteria(t *testing.T) {
	flat := func(state model.ReqState, withCriterion bool) output.Items {
		r := model.Requirement{
			ID: "R1", Statement: "The client reconnects within 5 s.", Rationale: "A silent drop freezes the view.",
			State: state, Features: []string{},
		}
		if withCriterion {
			r.Criteria = []model.Criterion{criterion("R1.1", model.CritPassed, goodEvidence)}
		}
		return output.Items{Requirements: []model.Requirement{r}}
	}

	t.Run("approved and in_progress pass on a criterion", func(t *testing.T) {
		assertFindings(t, Check(flat(model.ReqApproved, true), model.Config{}), nil)
		assertFindings(t, Check(flat(model.ReqInProgress, true), model.Config{}), nil)
	})

	t.Run("approved without a criterion is refused", func(t *testing.T) {
		assertFindings(t, Check(flat(model.ReqApproved, false), model.Config{}),
			[]wantFinding{st("R1", "criteria")})
	})

	t.Run("a workspace with any feature still demands the link", func(t *testing.T) {
		items := baseItems() // R14 linked to F8; unlink it and keep the feature
		items.Requirements[0].State = model.ReqApproved
		items.Requirements[0].Features = nil
		assertFindings(t, Check(items, model.Config{}), []wantFinding{st("R14", "features")})
	})
}
