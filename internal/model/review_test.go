package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestReviewExitCondition(t *testing.T) {
	filled := ReviewItem{Decision: "accept", Reason: "out of scope", Revisit: "after v0.2"}
	cases := []struct {
		name string
		item ReviewItem
		want string
	}{
		{"pending needs nothing", ReviewItem{State: RevPending}, ""},
		{"approved without decision", ReviewItem{State: RevApproved}, "a decision"},
		{"approved with decision", ReviewItem{State: RevApproved, Decision: "accept"}, ""},
		{"approved with blank decision", ReviewItem{State: RevApproved, Decision: "  \t "}, "a decision"},
		{"rejected without reason", ReviewItem{State: RevRejected}, "a reason"},
		{"rejected with reason", ReviewItem{State: RevRejected, Reason: "duplicate"}, ""},
		{"rejected with blank reason", ReviewItem{State: RevRejected, Reason: "\n"}, "a reason"},
		{"deferred without revisit", ReviewItem{State: RevDeferred}, "a revisit"},
		{"deferred with revisit", ReviewItem{State: RevDeferred, Revisit: "next release"}, ""},
		{"deferred with blank revisit", ReviewItem{State: RevDeferred, Revisit: " "}, "a revisit"},
		// Every field is set once: the state, not the fields, decides.
		{"filled pending", func() ReviewItem { v := filled; v.State = RevPending; return v }(), ""},
		{"filled approved", func() ReviewItem { v := filled; v.State = RevApproved; return v }(), ""},
		{"filled rejected", func() ReviewItem { v := filled; v.State = RevRejected; return v }(), ""},
		{"filled deferred", func() ReviewItem { v := filled; v.State = RevDeferred; return v }(), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.item.ExitCondition(); got != tc.want {
				t.Errorf("ExitCondition() = %q, want %q (state %s)", got, tc.want, tc.item.State)
			}
		})
	}
}

func TestReviewBlocksWork(t *testing.T) {
	cases := []struct {
		name string
		item ReviewItem
		want bool
	}{
		{"pending approval", ReviewItem{State: RevPending, RequiresUserApproval: true}, true},
		{"pending without approval", ReviewItem{State: RevPending}, false},
		{"approved approval", ReviewItem{State: RevApproved, RequiresUserApproval: true}, false},
		{"rejected approval", ReviewItem{State: RevRejected, RequiresUserApproval: true}, false},
		{"deferred approval", ReviewItem{State: RevDeferred, RequiresUserApproval: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.item.BlocksWork(); got != tc.want {
				t.Errorf("BlocksWork() = %v, want %v (state %s approval %v)",
					got, tc.want, tc.item.State, tc.item.RequiresUserApproval)
			}
		})
	}
}

// TestReviewTypeDescriptions pins one distinct one-line description for each
// of the six PRD section 8 types, and no description for anything else.
func TestReviewTypeDescriptions(t *testing.T) {
	want := map[ReviewType]string{
		RevQuestion:    "A question that needs a person to answer.",
		RevAssumption:  "An assumption that needs to be confirmed.",
		RevDecision:    "A decision that needs a person to choose.",
		RevScopeChange: "A change to the agreed scope.",
		RevConflict:    "A conflict between requirements or contracts.",
		RevRisk:        "A risk that needs a judgement call.",
	}
	if got := ReviewTypes(); !reflect.DeepEqual(got, []ReviewType{
		RevQuestion, RevAssumption, RevDecision, RevScopeChange, RevConflict, RevRisk,
	}) {
		t.Fatalf("ReviewTypes() = %v, want the six PRD section 8 types", got)
	}
	seen := make(map[string]ReviewType)
	for typ, expected := range want {
		got := typ.Description()
		if got != expected {
			t.Errorf("%s.Description() = %q, want %q", typ, got, expected)
		}
		if strings.ContainsAny(got, "\n\r") {
			t.Errorf("%s.Description() = %q, want one line", typ, got)
		}
		if first, dup := seen[got]; dup {
			t.Errorf("%s and %s share the description %q", first, typ, got)
		}
		seen[got] = typ
	}
	for _, bad := range []ReviewType{"", "Question", "question ", "risky"} {
		if got := bad.Description(); got != "" {
			t.Errorf("%q.Description() = %q, want empty", bad, got)
		}
	}
}

func TestSeverityRank(t *testing.T) {
	cases := []struct {
		sev  Severity
		want int
	}{
		{SevHigh, 0},
		{SevMedium, 1},
		{SevLow, 2},
		{Severity("urgent"), 3},
		{Severity(""), 3},
	}
	for _, tc := range cases {
		if got := tc.sev.Rank(); got != tc.want {
			t.Errorf("%q.Rank() = %d, want %d", tc.sev, got, tc.want)
		}
	}
	if !(SevHigh.Rank() < SevMedium.Rank() && SevMedium.Rank() < SevLow.Rank()) {
		t.Fatal("severity ranks are not ordered high < medium < low")
	}
	// The PRD enumerator must stay in the same order the ranks imply.
	if got := Severities(); !reflect.DeepEqual(got, []Severity{SevHigh, SevMedium, SevLow}) {
		t.Errorf("Severities() = %v, want high, medium, low", got)
	}
}
