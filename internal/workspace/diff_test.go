package workspace

import (
	"reflect"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

func diffReq(state model.CriterionState, text, evidence string) model.Requirement {
	return model.Requirement{
		ID: "R14",
		Criteria: []model.Criterion{{
			ID: "R14.1", Text: text, State: state, Evidence: evidence,
		}},
	}
}

func TestDiffCriteriaTextChange(t *testing.T) {
	before := diffReq(model.CritNotRun, "old text", "")
	after := diffReq(model.CritNotRun, "new text", "")
	got := DiffCriteria(before, after)
	want := []CriterionChange{{Requirement: "R14", Criterion: "R14.1", Field: "text", Before: "old text", After: "new text"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("text change = %#v, want %#v", got, want)
	}
	// A text edit on a criterion that is still not passed is not the A7 flag.
	if findings := DiffFindings(got); len(findings) != 0 {
		t.Fatalf("not_run text change produced findings: %#v", findings)
	}
}

func TestDiffCriteriaStateNotRunToPassed(t *testing.T) {
	before := diffReq(model.CritNotRun, "same", "")
	after := diffReq(model.CritPassed, "same", `"proof" -- docs/proof.txt:1`)
	got := DiffCriteria(before, after)
	want := []CriterionChange{
		{Requirement: "R14", Criterion: "R14.1", Field: "state", Before: "not_run", After: "passed", PassedAfter: true},
		{Requirement: "R14", Criterion: "R14.1", Field: "evidence", Before: "", After: `"proof" -- docs/proof.txt:1`, PassedAfter: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("state change = %#v, want %#v", got, want)
	}
	findings := DiffFindings(got)
	if len(findings) != 1 {
		t.Fatalf("findings = %#v, want exactly one", findings)
	}
	f := findings[0]
	if f.Code != "criterion_edited_to_pass" || f.Severity != SevError || f.Ref != "R14.1" || f.Field != "state,evidence" {
		t.Errorf("finding = %#v, want one error on state,evidence", f)
	}
	if f.Message != `criterion R14.1 state changed from not_run to passed` {
		t.Errorf("message = %q", f.Message)
	}
}

func TestDiffCriteriaEvidenceChangedWhilePassed(t *testing.T) {
	before := diffReq(model.CritPassed, "same", `"old proof" -- docs/proof.txt:1`)
	after := diffReq(model.CritPassed, "same", `"new proof" -- docs/proof.txt:2`)
	got := DiffCriteria(before, after)
	want := []CriterionChange{
		{Requirement: "R14", Criterion: "R14.1", Field: "evidence",
			Before: `"old proof" -- docs/proof.txt:1`, After: `"new proof" -- docs/proof.txt:2`,
			PassedBefore: true, PassedAfter: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence change = %#v, want %#v", got, want)
	}
	findings := DiffFindings(got)
	if len(findings) != 1 || findings[0].Code != "criterion_edited_to_pass" || findings[0].Severity != SevError || findings[0].Field != "evidence" {
		t.Fatalf("evidence-while-passed findings = %#v", findings)
	}
}

func TestDiffCriteriaAddedIsNotAChange(t *testing.T) {
	before := diffReq(model.CritNotRun, "same", "")
	after := before
	after.Criteria = append(after.Criteria, model.Criterion{ID: "R14.2", Text: "new", State: model.CritNotRun})
	if got := DiffCriteria(before, after); len(got) != 0 {
		t.Fatalf("added criterion = %#v, want nothing", got)
	}
}

func TestDiffCriteriaRemovedReportsEmptyAfter(t *testing.T) {
	before := diffReq(model.CritPassed, "old text", `"proof" -- docs/proof.txt:1`)
	after := model.Requirement{ID: "R14"}
	got := DiffCriteria(before, after)
	// Choice for a removed criterion: one text change with an empty After, and
	// PassedBefore tells DiffFindings it was proof, not a draft.
	want := []CriterionChange{
		{Requirement: "R14", Criterion: "R14.1", Field: "text", Before: "old text", After: "", PassedBefore: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("removed criterion = %#v, want %#v", got, want)
	}
	findings := DiffFindings(got)
	if len(findings) != 1 || findings[0].Code != "criterion_edited_to_pass" {
		t.Fatalf("removed passed criterion findings = %#v", findings)
	}
}

func TestDiffCriteriaOrdering(t *testing.T) {
	before := model.Requirement{ID: "R14", Criteria: []model.Criterion{
		{ID: "R14.10", Text: "old", State: model.CritNotRun},
		{ID: "R14.2", Text: "old", State: model.CritNotRun},
		{ID: "R14.1", Text: "old", State: model.CritNotRun},
	}}
	after := model.Requirement{ID: "R14", Criteria: []model.Criterion{
		{ID: "R14.2", Text: "new", State: model.CritPassed},
		{ID: "R14.1", Text: "new", State: model.CritNotRun},
		{ID: "R14.10", Text: "new", State: model.CritNotRun},
	}}
	got := DiffCriteria(before, after)
	var order []string
	for _, c := range got {
		order = append(order, c.Criterion+":"+c.Field)
	}
	want := []string{
		"R14.1:text", "R14.2:text", "R14.2:state",
		"R14.10:text",
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestDiffCriteriaUnchangedYieldsNothing(t *testing.T) {
	req := diffReq(model.CritPassed, "same", `"proof" -- docs/proof.txt:1`)
	if got := DiffCriteria(req, req); len(got) != 0 {
		t.Fatalf("unchanged requirement = %#v, want nothing", got)
	}
	if got := DiffFindings(nil); len(got) != 0 {
		t.Fatalf("no changes = %#v, want nothing", got)
	}
}

func TestDiffFindingsOneFindingPerCriterion(t *testing.T) {
	changes := []CriterionChange{
		{Requirement: "R14", Criterion: "R14.1", Field: "text", Before: "a", After: "b", PassedBefore: true, PassedAfter: true},
		{Requirement: "R14", Criterion: "R14.1", Field: "evidence", Before: "x", After: "y", PassedBefore: true, PassedAfter: true},
	}
	got := DiffFindings(changes)
	if len(got) != 1 {
		t.Fatalf("findings = %#v, want one per criterion", got)
	}
	if got[0].Field != "text,evidence" {
		t.Errorf("field = %q, want text,evidence", got[0].Field)
	}
}
