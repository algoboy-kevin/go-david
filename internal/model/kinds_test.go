package model

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
)

// checkValid is the shared body of TestStateValidity: every value in the
// kind's States() slice is Valid, and every supplied out-of-enum value is not.
func checkValid[T interface{ Valid() bool }](t *testing.T, name string, states []T, bad []T) {
	t.Helper()
	if len(states) == 0 {
		t.Errorf("%s() returned no values", name)
	}
	for _, s := range states {
		if !s.Valid() {
			t.Errorf("%s contains %v whose Valid() is false", name, s)
		}
	}
	for _, s := range bad {
		if s.Valid() {
			t.Errorf("%s value %v: Valid() = true, want false", name, s)
		}
	}
}

func TestStateValidity(t *testing.T) {
	checkValid(t, "ReqStates", ReqStates(), []ReqState{"Done", "done ", "", "passed"})
	checkValid(t, "CriterionStates", CriterionStates(), []CriterionState{"Passed", "passed ", "", "done"})
	checkValid(t, "FeatureStates", FeatureStates(), []FeatureState{"Shipped", "shipped ", "", "done"})
	checkValid(t, "SpecStates", SpecStates(), []SpecState{"Approved", "approved ", "", "done"})
	checkValid(t, "ReviewTypes", ReviewTypes(), []ReviewType{"Question", "question ", "", "decision "})
	checkValid(t, "Severities", Severities(), []Severity{"High", "high ", "", "urgent"})
	checkValid(t, "ReviewStates", ReviewStates(), []ReviewState{"Pending", "pending ", "", "done"})
	checkValid(t, "DocStates", DocStates(), []DocState{"Current", "current ", "", "draft"})
	checkValid(t, "EvidenceLevels", EvidenceLevels(), []EvidenceLevel{"None", "none ", "", "unit "})
	checkValid(t, "Priorities", Priorities(), []Priority{"MUST", "must ", "", "would"})
}

// checkOrder is the shared body of TestStatesOrder.
func checkOrder[T comparable](t *testing.T, name string, got, want []T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s() = %v, want %v", name, got, want)
	}
}

func TestStatesOrder(t *testing.T) {
	checkOrder(t, "ReqStates", ReqStates(), []ReqState{ReqDraft, ReqApproved, ReqInProgress, ReqDone, ReqDropped})
	checkOrder(t, "CriterionStates", CriterionStates(), []CriterionState{CritNotRun, CritPassed, CritFailed, CritWaived})
	checkOrder(t, "FeatureStates", FeatureStates(), []FeatureState{FeatPlanned, FeatInProgress, FeatShipped, FeatCut})
	checkOrder(t, "SpecStates", SpecStates(), []SpecState{SpecDraft, SpecApproved, SpecImplemented, SpecVerified, SpecSuperseded})
	checkOrder(t, "ReviewTypes", ReviewTypes(), []ReviewType{RevQuestion, RevAssumption, RevDecision, RevScopeChange, RevConflict, RevRisk})
	checkOrder(t, "Severities", Severities(), []Severity{SevHigh, SevMedium, SevLow})
	checkOrder(t, "ReviewStates", ReviewStates(), []ReviewState{RevPending, RevApproved, RevRejected, RevDeferred})
	checkOrder(t, "DocStates", DocStates(), []DocState{DocCurrent, DocSuperseded})
	checkOrder(t, "EvidenceLevels", EvidenceLevels(), []EvidenceLevel{EvNone, EvUnit, EvIntegration, EvStaging, EvProduction})
	checkOrder(t, "Priorities", Priorities(), []Priority{PriorityMust, PriorityShould, PriorityCould})
}

func TestProblemsStableOrder(t *testing.T) {
	// Four findings added out of order: two on the same path with different
	// fields, one on an earlier path and one on a later path. A fifth shares
	// path+field with one of them to exercise the message tie-break.
	var p Problems
	p.Add("b.yaml", "state", "beta message", "fix-beta")
	p.Add("a.yaml", "state", "alpha message", "fix-alpha")
	p.Add("b.yaml", "title", "gamma message", "fix-gamma")
	p.Add("c.yaml", "state", "delta message", "fix-delta")
	p.Add("b.yaml", "state", "aaa message", "fix-aaa")

	sort.Stable(p)

	type key struct{ path, field, message string }
	want := []key{
		{"a.yaml", "state", "alpha message"},
		{"b.yaml", "state", "aaa message"},
		{"b.yaml", "state", "beta message"},
		{"b.yaml", "title", "gamma message"},
		{"c.yaml", "state", "delta message"},
	}
	if len(p) != len(want) {
		t.Fatalf("len(Problems) = %d, want %d", len(p), len(want))
	}
	for i, w := range want {
		got := key{p[i].Path, p[i].Field, p[i].Message}
		if got != w {
			t.Errorf("Problems[%d] = %v, want %v", i, got, w)
		}
	}

	// Fix is never a comparison key: two findings differing only in Fix
	// compare equal in both directions.
	x := Problems{
		{Path: "p", Field: "f", Message: "m", Fix: "aaa"},
		{Path: "p", Field: "f", Message: "m", Fix: "zzz"},
	}
	if x.Less(0, 1) || x.Less(1, 0) {
		t.Errorf("Less compared Fix: Less(0,1)=%v Less(1,0)=%v", x.Less(0, 1), x.Less(1, 0))
	}

	// Add three fields twice with different fixes; stable sorting must keep
	// the first-added copy of each (path, field, message) ahead of the second.
	var dup Problems
	dup.Add("x.yaml", "field-b", "msg-b", "fix-b-1")
	dup.Add("x.yaml", "field-c", "msg-c", "fix-c-1")
	dup.Add("x.yaml", "field-a", "msg-a", "fix-a-1")
	dup.Add("x.yaml", "field-b", "msg-b", "fix-b-2")
	dup.Add("x.yaml", "field-c", "msg-c", "fix-c-2")
	dup.Add("x.yaml", "field-a", "msg-a", "fix-a-2")

	sort.Stable(dup)

	wantFixes := []string{"fix-a-1", "fix-a-2", "fix-b-1", "fix-b-2", "fix-c-1", "fix-c-2"}
	if len(dup) != len(wantFixes) {
		t.Fatalf("len(dup) = %d, want %d", len(dup), len(wantFixes))
	}
	for i, w := range wantFixes {
		if dup[i].Fix != w {
			t.Errorf("dup[%d].Fix = %q, want %q", i, dup[i].Fix, w)
		}
	}
}

// TestEnumWireValues pins the literal string each constant carries. The order
// tests compare constants with constants, so a renamed value would pass them;
// these values are the public file format and must not drift.
func TestEnumWireValues(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"PriorityMust", string(PriorityMust), "must"},
		{"PriorityShould", string(PriorityShould), "should"},
		{"PriorityCould", string(PriorityCould), "could"},
		{"ReqDraft", string(ReqDraft), "draft"},
		{"ReqApproved", string(ReqApproved), "approved"},
		{"ReqInProgress", string(ReqInProgress), "in_progress"},
		{"ReqDone", string(ReqDone), "done"},
		{"ReqDropped", string(ReqDropped), "dropped"},
		{"CritNotRun", string(CritNotRun), "not_run"},
		{"CritPassed", string(CritPassed), "passed"},
		{"CritFailed", string(CritFailed), "failed"},
		{"CritWaived", string(CritWaived), "waived"},
		{"FeatPlanned", string(FeatPlanned), "planned"},
		{"FeatInProgress", string(FeatInProgress), "in_progress"},
		{"FeatShipped", string(FeatShipped), "shipped"},
		{"FeatCut", string(FeatCut), "cut"},
		{"SpecDraft", string(SpecDraft), "draft"},
		{"SpecApproved", string(SpecApproved), "approved"},
		{"SpecImplemented", string(SpecImplemented), "implemented"},
		{"SpecVerified", string(SpecVerified), "verified"},
		{"SpecSuperseded", string(SpecSuperseded), "superseded"},
		{"RevQuestion", string(RevQuestion), "question"},
		{"RevAssumption", string(RevAssumption), "assumption"},
		{"RevDecision", string(RevDecision), "decision"},
		{"RevScopeChange", string(RevScopeChange), "scope_change"},
		{"RevConflict", string(RevConflict), "conflict"},
		{"RevRisk", string(RevRisk), "risk"},
		{"SevHigh", string(SevHigh), "high"},
		{"SevMedium", string(SevMedium), "medium"},
		{"SevLow", string(SevLow), "low"},
		{"RevPending", string(RevPending), "pending"},
		{"RevApproved", string(RevApproved), "approved"},
		{"RevRejected", string(RevRejected), "rejected"},
		{"RevDeferred", string(RevDeferred), "deferred"},
		{"DocCurrent", string(DocCurrent), "current"},
		{"DocSuperseded", string(DocSuperseded), "superseded"},
		{"EvNone", string(EvNone), "none"},
		{"EvUnit", string(EvUnit), "unit"},
		{"EvIntegration", string(EvIntegration), "integration"},
		{"EvStaging", string(EvStaging), "staging"},
		{"EvProduction", string(EvProduction), "production"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

// TestJSONFieldNames pins the key each struct field marshals to. A round trip
// cannot catch a renamed key, because both directions use the same tag.
func TestJSONFieldNames(t *testing.T) {
	keys := func(v any) []string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	want := func(v any, w ...string) {
		sort.Strings(w)
		got := keys(v)
		if !reflect.DeepEqual(got, w) {
			t.Errorf("%T keys = %v, want %v", v, got, w)
		}
	}

	want(Requirement{}, "id", "title", "statement", "rationale", "priority", "phase",
		"state", "features", "needs", "blocked", "criteria", "body")
	want(Criterion{}, "id", "text", "state", "evidence_level")
	want(Feature{}, "id", "title", "layer", "state", "needs", "optional_needs",
		"specs", "requirements", "paths", "blocked", "body")
	want(Spec{}, "id", "title", "summary", "state", "requirements", "needs", "paths",
		"blocked", "body")
	want(ReviewItem{}, "id", "title", "type", "severity", "state",
		"requires_user_approval", "options", "recommendation", "blocks", "related",
		"summary", "body")
	want(Document{}, "id", "title", "kind", "summary", "state", "links", "body")
	want(Config{}, "schema_version", "slug", "name", "docs_root", "release_branch",
		"active_card_statuses", "approval_gates", "phases", "agents_md")
}

// TestProblemsFieldBeforeMessage pins the tie-break order with data where the
// two orders disagree: field-major puts state/zzz ahead of title/aaa.
func TestProblemsFieldBeforeMessage(t *testing.T) {
	var p Problems
	p.Add("x.yaml", "title", "aaa message", "fix-1")
	p.Add("x.yaml", "state", "zzz message", "fix-2")
	sort.Stable(p)
	if p[0].Field != "state" || p[1].Field != "title" {
		t.Errorf("order = %s/%s, want state then title (field is compared before message)",
			p[0].Field, p[1].Field)
	}
}

// roundTrip checks that a value survives json.Marshal followed by
// json.Unmarshal unchanged.
func roundTrip[T any](t *testing.T, name string, v T) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s: json.Marshal: %v", name, err)
	}
	var got T
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%s: json.Unmarshal: %v", name, err)
	}
	if !reflect.DeepEqual(got, v) {
		t.Errorf("%s: JSON round trip = %+v, want %+v", name, got, v)
	}
}

func TestOneValidValuePerKind(t *testing.T) {
	crit := Criterion{
		ID:            "R14.1",
		Text:          "Reconnect within 5s",
		State:         CritPassed,
		Evidence:      "\"line\" -- docs/specs/S4.md:3",
		EvidenceLevel: EvUnit,
	}
	req := Requirement{
		ID:            "R14",
		Title:         "Reconnect on feed drop",
		Statement:     "The client must reconnect after a dropped feed.",
		Rationale:     "Feeds drop in production.",
		Priority:      PriorityMust,
		Phase:         "v0.2",
		State:         ReqApproved,
		StateReason:   "owner approved",
		SupersededBy:  "",
		Features:      []string{"F8"},
		Needs:         []string{"F3"},
		Blocked:       false,
		BlockedReason: "",
		Criteria:      []Criterion{crit},
		Body:          "Free prose about the requirement.",
	}
	feat := Feature{
		ID:            "F8",
		Title:         "Feed reconnect",
		Layer:         "core",
		State:         FeatPlanned,
		StateReason:   "",
		Needs:         []string{"F3"},
		OptionalNeeds: []string{"F5"},
		Specs:         []string{"S4"},
		Requirements:  []string{"R14"},
		Paths:         []string{"internal/feed"},
		Blocked:       false,
		BlockedReason: "",
		Body:          "Free prose about the feature.",
	}
	spec := Spec{
		ID:            "S4",
		Title:         "Reconnect contract",
		Summary:       "How the client reconnects.",
		State:         SpecApproved,
		SupersededBy:  "",
		Requirements:  []string{"R14"},
		Needs:         []string{"F3"},
		Paths:         []string{"internal/feed"},
		Blocked:       false,
		BlockedReason: "",
		Body:          "Free prose about the contract.",
	}
	rev := ReviewItem{
		ID:                   "REV3",
		Title:                "Scope change",
		Type:                 RevScopeChange,
		Severity:             SevHigh,
		State:                RevPending,
		RequiresUserApproval: true,
		Options: []Option{
			{Label: "accept", Summary: "Take the new scope."},
			{Label: "defer", Summary: "Leave it for later."},
		},
		Recommendation: "accept",
		Blocks:         []string{"R20"},
		Related:        []string{"R14"},
		Decision:       "",
		Reason:         "",
		Revisit:        "",
		SupersededBy:   "",
		Summary:        "The owner must choose.",
		Body:           "Free prose about the scope change.",
	}
	doc := Document{
		ID:           "DOC5",
		Title:        "Feed incident report",
		Kind:         "design",
		Summary:      "What happened and why.",
		State:        DocCurrent,
		Links:        []string{"R14", "F8"},
		SupersededBy: "",
		Body:         "Free prose in the document.",
	}
	cfg := Config{
		SchemaVersion:      1,
		Slug:               "go-david",
		Name:               "david",
		DocsRoot:           "docs",
		ReleaseBranch:      "main",
		ActiveCardStatuses: map[string]string{"running": "active"},
		ApprovalGates:      []string{"spec-approved"},
		Phases:             []string{"v0.1", "v0.2"},
		AgentsMD:           "managed block text",
	}

	// Every enum-typed field on every struct carries a valid value.
	valid := []struct {
		name  string
		valid bool
	}{
		{"Requirement.State", req.State.Valid()},
		{"Requirement.Priority", req.Priority.Valid()},
		{"Criterion.State", crit.State.Valid()},
		{"Criterion.EvidenceLevel", crit.EvidenceLevel.Valid()},
		{"Feature.State", feat.State.Valid()},
		{"Spec.State", spec.State.Valid()},
		{"ReviewItem.Type", rev.Type.Valid()},
		{"ReviewItem.Severity", rev.Severity.Valid()},
		{"ReviewItem.State", rev.State.Valid()},
		{"Document.State", doc.State.Valid()},
	}
	for _, tc := range valid {
		if !tc.valid {
			t.Errorf("%s is not Valid()", tc.name)
		}
	}

	// All seven structs round-trip through JSON unchanged.
	roundTrip(t, "Requirement", req)
	roundTrip(t, "Criterion", crit)
	roundTrip(t, "Feature", feat)
	roundTrip(t, "Spec", spec)
	roundTrip(t, "ReviewItem", rev)
	roundTrip(t, "Document", doc)
	roundTrip(t, "Config", cfg)
}
