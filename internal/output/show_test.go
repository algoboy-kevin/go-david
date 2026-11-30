package output

import (
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

func testItems() Items {
	r := model.Requirement{
		ID:        "R14",
		Title:     "Reconnect on feed drop",
		Statement: "The client reconnects when the socket drops.",
		Rationale: "A dropped feed silently stops updates.",
		Priority:  model.PriorityMust,
		Phase:     "v0.2",
		State:     model.ReqDraft,
		Features:  []string{"F8"},
		Criteria: []model.Criterion{
			{ID: "R14.1", Text: "Reconnects within five seconds.", State: model.CritNotRun, EvidenceLevel: model.EvNone},
			{ID: "R14.2", Text: "Emits one event.", State: model.CritPassed, EvidenceLevel: model.EvUnit},
			{ID: "R14.3", Text: "Logs the reason.", State: model.CritWaived, EvidenceLevel: model.EvNone},
		},
	}
	return Items{
		Requirements: []model.Requirement{r},
		Features:     []model.Feature{{ID: "F8", Title: "Feed reconnect", State: model.FeatPlanned}},
		Specs:        []model.Spec{{ID: "S4", Title: "Reconnect contract", State: model.SpecApproved}},
		Reviews:      []model.ReviewItem{{ID: "REV3", Title: "Scope change", State: model.RevPending}},
		Documents:    []model.Document{{ID: "DOC5", Title: "Feed incident report", State: model.DocCurrent}},
	}
}

func TestResolve(t *testing.T) {
	items := testItems()
	tests := []struct {
		ref       string
		wantID    string
		wantCrit  string
		wantError bool
	}{
		{ref: "R14", wantID: "R14"},
		{ref: "R14.1", wantID: "R14.1", wantCrit: "Reconnects within five seconds."},
		{ref: "R14.3", wantID: "R14.3", wantCrit: "Logs the reason."},
		{ref: "F8", wantID: "F8"},
		{ref: "S4", wantID: "S4"},
		{ref: "REV3", wantID: "REV3"},
		{ref: "DOC5", wantID: "DOC5"},
		{ref: "14", wantError: true},  // a bare number is never a ref
		{ref: "R99", wantError: true}, // unknown item
		{ref: "R14.9", wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			it, err := Resolve(tt.ref, items)
			if tt.wantError {
				if err == nil {
					t.Fatalf("Resolve(%q) = %q, want an error", tt.ref, it.ID())
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve(%q): %v", tt.ref, err)
			}
			if it.ID() != tt.wantID {
				t.Errorf("ID = %q, want %q", it.ID(), tt.wantID)
			}
			if tt.wantCrit == "" {
				if it.Criterion != nil {
					t.Errorf("Criterion = %+v, want nil", it.Criterion)
				}
				return
			}
			// A criterion must resolve to the criterion itself, nested in its
			// requirement, not to the requirement alone.
			if it.Criterion == nil || it.Requirement == nil {
				t.Fatalf("criterion ref did not resolve to a nested criterion: %+v", it)
			}
			if it.Criterion.Text != tt.wantCrit {
				t.Errorf("criterion text = %q, want %q", it.Criterion.Text, tt.wantCrit)
			}
			found := false
			for i := range it.Requirement.Criteria {
				if &it.Requirement.Criteria[i] == it.Criterion {
					found = true
				}
			}
			if !found {
				t.Error("Criterion is not one of the parent requirement's criteria")
			}
		})
	}
}

func sectionBody() string {
	return strings.Join([]string{
		"## Summary",
		"",
		"Short.",
		"",
		"## Design",
		"",
		"Code:",
		"",
		"```sh",
		"# Not a heading",
		"echo hi",
		"```",
		"",
		"~~~",
		"# Also not a heading",
		"~~~",
		"",
		"More.",
		"",
		"## Risks",
		"",
		"None.",
		"",
	}, "\n")
}

func TestSection(t *testing.T) {
	body := sectionBody()
	tests := []struct {
		name     string
		h        string
		want     bool
		contains []string
		absent   []string
	}{
		{
			name:     "heading text",
			h:        "Summary",
			want:     true,
			contains: []string{"## Summary\n", "Short."},
			absent:   []string{"## Design"},
		},
		{
			name:     "anchor",
			h:        "risks",
			want:     true,
			contains: []string{"## Risks\n", "None."},
		},
		{
			name:     "fenced headings do not slice",
			h:        "Design",
			want:     true,
			contains: []string{"## Design\n", "# Not a heading", "# Also not a heading", "More."},
			absent:   []string{"## Risks"},
		},
		{
			name:   "missing heading",
			h:      "Absent",
			want:   false,
			absent: []string{"##"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Section(body, tt.h)
			if ok != tt.want {
				t.Fatalf("Section(%q) found = %v, want %v; got %q", tt.h, ok, tt.want, got)
			}
			if !tt.want {
				return
			}
			for _, s := range tt.contains {
				if !strings.Contains(got, s) {
					t.Errorf("section %q missing %q: %q", tt.h, s, got)
				}
			}
			for _, s := range tt.absent {
				if strings.Contains(got, s) {
					t.Errorf("section %q unexpectedly contains %q: %q", tt.h, s, got)
				}
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name string
		s    string
		n    int
		want string
		cut  bool
	}{
		{name: "under bound", s: "hello", n: 10, want: "hello"},
		{name: "exact bound", s: "hello", n: 5, want: "hello"},
		{name: "zero is unbounded", s: "hello", n: 0, want: "hello"},
		{name: "over bound", s: "hello", n: 3, want: "hel\n… truncated: 3 of 5 chars\n", cut: true},
		{name: "runes not bytes", s: "héllo", n: 2, want: "hé\n… truncated: 2 of 5 chars\n", cut: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, cut := Truncate(tt.s, tt.n)
			if got != tt.want || cut != tt.cut {
				t.Errorf("Truncate(%q, %d) = (%q, %v), want (%q, %v)", tt.s, tt.n, got, cut, tt.want, tt.cut)
			}
		})
	}
}

// TestHeadingNeedsSpace pins the ATX rule: "## Design" is a heading, "#Hashtag"
// is not. Without the space rule, a line of prose that starts with # would slice
// the body.
func TestHeadingNeedsSpace(t *testing.T) {
	tests := []struct {
		line  string
		title string
		ok    bool
	}{
		{"## Design", "Design", true},
		{"# Summary", "Summary", true},
		{"###### Deep", "Deep", true},
		{"#Hashtag", "", false},
		{"#######seven", "", false},
		{"#", "", false},
		{"", "", false},
		{"plain text", "", false},
	}
	for _, tt := range tests {
		got, ok := headingText(tt.line)
		if ok != tt.ok || got != tt.title {
			t.Errorf("headingText(%q) = (%q, %v), want (%q, %v)", tt.line, got, ok, tt.title, tt.ok)
		}
	}

	body := "## Summary\n\nShort.\n\n#NotAHeading\n\nstill Summary.\n\n## Next\n\nx\n"
	s, found := Section(body, "Summary")
	if !found {
		t.Fatal(`Section(body, "Summary") not found`)
	}
	if !strings.Contains(s, "#NotAHeading") || strings.Contains(s, "## Next") {
		t.Fatalf("Section() = %q, want the section to run past the non-heading line and stop at ## Next", s)
	}
}

// TestEmptyFieldIsDashed pins that a labelled field with no value prints "-",
// so a reader can tell an empty field from a missing one.
func TestEmptyFieldIsDashed(t *testing.T) {
	if got, want := field("rationale", ""), "rationale: -"; got != want {
		t.Errorf("field(empty) = %q, want %q", got, want)
	}
	if got, want := field("rationale", "because"), "rationale: because"; got != want {
		t.Errorf("field(value) = %q, want %q", got, want)
	}
	items := Items{Specs: []model.Spec{{ID: "S4", Title: "Contract", State: model.SpecDraft}}}
	it, err := Resolve("S4", items)
	if err != nil {
		t.Fatalf("Resolve(S4): %v", err)
	}
	out, err := Show(it, ShowOptions{})
	if err != nil {
		t.Fatalf("Show(S4): %v", err)
	}
	for _, want := range []string{"summary: -\n", "needs: -\n", "paths: -\n", "blocked: false\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("show S4 is missing %q; got:\n%s", want, out)
		}
	}
}
