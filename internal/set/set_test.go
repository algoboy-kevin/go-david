package set

import (
	"errors"
	"testing"
)

// TestApply is table-driven: every case states the exact bytes expected. A
// line other than the edited one must survive byte for byte.
func TestApply(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		edits   []Edit
		want    string
		wantErr string // substring of Error.Message, "" for success
	}{
		{
			name:  "replace keeps spacing and trailing comment",
			in:    "id: R1\nstate: draft   # review\nbody: x\n",
			edits: []Edit{{Field: "state", Value: "approved"}},
			want:  "id: R1\nstate: approved   # review\nbody: x\n",
		},
		{
			name:  "CRLF line endings are kept",
			in:    "id: R1\r\nstate: draft\r\nbody: x\r\n",
			edits: []Edit{{Field: "state", Value: "done"}},
			want:  "id: R1\r\nstate: done\r\nbody: x\r\n",
		},
		{
			name:  "nested state is never touched",
			in:    "id: R1\nstate: draft\ncriteria:\n  - id: R1.1\n    state: not_run\n",
			edits: []Edit{{Field: "state", Value: "approved"}},
			want:  "id: R1\nstate: approved\ncriteria:\n  - id: R1.1\n    state: not_run\n",
		},
		{
			name:  "body text that looks like a key is untouched",
			in:    "---\nid: F1\nstate: planned\n---\nstate: shipped in the prose\n",
			edits: []Edit{{Field: "state", Value: "shipped"}},
			want:  "---\nid: F1\nstate: shipped\n---\nstate: shipped in the prose\n",
		},
		{
			name:  "absent key is inserted after state",
			in:    "id: R1\nstate: draft\nbody: x\n",
			edits: []Edit{{Field: "state_reason", Value: "no longer needed", Quote: true}},
			want:  "id: R1\nstate: draft\nstate_reason: \"no longer needed\"\nbody: x\n",
		},
		{
			name:  "absent key after a last line with no newline",
			in:    "id: R1\nstate: draft",
			edits: []Edit{{Field: "state_reason", Value: "r", Quote: true}},
			want:  "id: R1\nstate: draft\nstate_reason: \"r\"",
		},
		{
			name:  "quoted reason escapes quote and backslash",
			in:    "id: R1\nstate: draft\n",
			edits: []Edit{{Field: "state_reason", Value: `a "b" \c`, Quote: true}},
			want:  "id: R1\nstate: draft\nstate_reason: \"a \\\"b\\\" \\\\c\"\n",
		},
		{
			name:    "block scalar is refused",
			in:      "id: R1\nstate: |\n  draft\n",
			edits:   []Edit{{Field: "state", Value: "approved"}},
			wantErr: "block or nested node",
		},
		{
			name:    "duplicate key is refused",
			in:      "id: R1\nstate: draft\nstate: done\n",
			edits:   []Edit{{Field: "state", Value: "approved"}},
			wantErr: "appears more than once",
		},
		{
			name:    "missing state line with no insert anchor is refused",
			in:      "id: R1\nbody: x\n",
			edits:   []Edit{{Field: "state_reason", Value: "r", Quote: true}},
			wantErr: "no state line",
		},
		{
			name:    "unclosed front matter is refused",
			in:      "---\nid: F1\nstate: planned\n",
			edits:   []Edit{{Field: "state", Value: "shipped"}},
			wantErr: "no closing",
		},
		{
			name:    "multi-line value is refused",
			in:      "id: R1\nstate: draft\n",
			edits:   []Edit{{Field: "state_reason", Value: "a\nb", Quote: true}},
			wantErr: "more than one line",
		},
		{
			name:    "unquoted value with a space is refused",
			in:      "id: R1\nstate: draft\n",
			edits:   []Edit{{Field: "state", Value: "in progress"}},
			wantErr: "not a plain scalar",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := Apply([]byte(tt.in), tt.edits)
			if tt.wantErr != "" {
				var se *Error
				if !errors.As(err, &se) {
					t.Fatalf("Apply err = %v, want *Error containing %q", err, tt.wantErr)
				}
				if !contains(se.Message, tt.wantErr) {
					t.Fatalf("Apply message = %q, want it to contain %q", se.Message, tt.wantErr)
				}
				if se.Fix == "" {
					t.Errorf("refusal has no fix line: %+v", se)
				}
				return
			}
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("Apply:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestApplyCriterion is table-driven and byte-exact: only the three criterion
// keys may move, and a sibling criterion or the body must survive untouched.
func TestApplyCriterion(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		edit    CriterionEdit
		want    string
		wantErr string // substring of Error.Message, "" for success
	}{
		{
			name: "rewrites the three keys and keeps every other byte",
			in: "id: R14\nstate: draft\ncriteria:\n" +
				"  - id: R14.1\n    text: Reconnects.\n    state: not_run\n    evidence_level: none\n" +
				"  - id: R14.2\n    text: Emits.\n    state: not_run\n    evidence_level: none\n" +
				"body: |\n  prose\n",
			edit: CriterionEdit{ID: "R14.1", State: "passed", Evidence: `"ok" -- internal/x_test.go:42`, EvidenceLevel: "unit"},
			want: "id: R14\nstate: draft\ncriteria:\n" +
				"  - id: R14.1\n    text: Reconnects.\n    state: passed\n    evidence: '\"ok\" -- internal/x_test.go:42'\n    evidence_level: unit\n" +
				"  - id: R14.2\n    text: Emits.\n    state: not_run\n    evidence_level: none\n" +
				"body: |\n  prose\n",
		},
		{
			name: "CRLF line endings are kept",
			in:   "id: R1\r\ncriteria:\r\n  - id: R1.1\r\n    state: not_run\r\n    evidence_level: none\r\nbody: x\r\n",
			edit: CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			want: "id: R1\r\ncriteria:\r\n  - id: R1.1\r\n    state: passed\r\n    evidence: '\"ok\" -- a.go:1'\r\n    evidence_level: unit\r\nbody: x\r\n",
		},
		{
			name: "a trailing comment on the state line survives",
			in:   "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run   # reviewed by hand\n    evidence_level: none\n",
			edit: CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			want: "id: R1\ncriteria:\n  - id: R1.1\n    state: passed   # reviewed by hand\n    evidence: '\"ok\" -- a.go:1'\n    evidence_level: unit\n",
		},
		{
			name: "missing keys are inserted in canonical order",
			in:   "id: R1\ncriteria:\n  - id: R1.1\n    text: T.\nbody: x\n",
			edit: CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"x" -- a/b.go:3`, EvidenceLevel: "unit"},
			want: "id: R1\ncriteria:\n  - id: R1.1\n    state: passed\n    evidence: '\"x\" -- a/b.go:3'\n    evidence_level: unit\n    text: T.\nbody: x\n",
		},
		{
			name: "a single quote in the line is doubled for YAML",
			in:   "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n",
			edit: CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"it's fine" -- a.go:1`, EvidenceLevel: "unit"},
			want: "id: R1\ncriteria:\n  - id: R1.1\n    state: passed\n    evidence: '\"it''s fine\" -- a.go:1'\n    evidence_level: unit\n",
		},
		{
			name: "a file with front matter is scoped to the front matter",
			in:   "---\nid: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n---\nbody text\n",
			edit: CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			want: "---\nid: R1\ncriteria:\n  - id: R1.1\n    state: passed\n    evidence: '\"ok\" -- a.go:1'\n    evidence_level: unit\n---\nbody text\n",
		},
		{
			name:    "an unknown criterion is refused",
			in:      "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n",
			edit:    CriterionEdit{ID: "R1.9", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			wantErr: "no criterion R1.9",
		},
		{
			name:    "a duplicate criterion id is refused",
			in:      "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n",
			edit:    CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			wantErr: "appears more than once",
		},
		{
			name:    "an inline empty criteria list is refused",
			in:      "id: R1\ncriteria: []\nbody: x\n",
			edit:    CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			wantErr: "empty or inline",
		},
		{
			name:    "a file with no criteria list is refused",
			in:      "id: R1\nstate: draft\nbody: x\n",
			edit:    CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			wantErr: "no criteria list",
		},
		{
			name:    "a block evidence value is refused",
			in:      "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence: |\n      free text\n    evidence_level: none\n",
			edit:    CriterionEdit{ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit"},
			wantErr: "block or nested node",
		},
		{
			name:    "a multi-line evidence value is refused",
			in:      "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n",
			edit:    CriterionEdit{ID: "R1.1", State: "passed", Evidence: "a\nb", EvidenceLevel: "unit"},
			wantErr: "more than one line",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := ApplyCriterion([]byte(tt.in), tt.edit)
			if tt.wantErr != "" {
				var se *Error
				if !errors.As(err, &se) {
					t.Fatalf("ApplyCriterion err = %v, want *Error containing %q", err, tt.wantErr)
				}
				if !contains(se.Message, tt.wantErr) {
					t.Fatalf("ApplyCriterion message = %q, want it to contain %q", se.Message, tt.wantErr)
				}
				if se.Fix == "" {
					t.Errorf("refusal has no fix line: %+v", se)
				}
				return
			}
			if err != nil {
				t.Fatalf("ApplyCriterion: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("ApplyCriterion:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

// TestApplyCriterionChanges reports the three keys in canonical order with the
// old values, including an absent one.
func TestApplyCriterionChanges(t *testing.T) {
	in := "id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n"
	_, changes, err := ApplyCriterion([]byte(in), CriterionEdit{
		ID: "R1.1", State: "passed", Evidence: `"ok" -- a.go:1`, EvidenceLevel: "unit",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Field: "state", From: "not_run", To: "passed"},
		{Field: "evidence", To: `"ok" -- a.go:1`, Absent: true},
		{Field: "evidence_level", From: "none", To: "unit"},
	}
	if len(changes) != len(want) {
		t.Fatalf("changes = %+v, want %+v", changes, want)
	}
	for i := range want {
		if changes[i] != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, changes[i], want[i])
		}
	}
}

// TestFindCriterion distinguishes an unknown criterion from a file it cannot
// read: the command maps the first to a refusal and the second to a layout
// error.
func TestFindCriterion(t *testing.T) {
	data := []byte("id: R1\ncriteria:\n  - id: R1.1\n    state: not_run\n    evidence_level: none\n")
	if ok, err := FindCriterion(data, "R1.1"); err != nil || !ok {
		t.Fatalf("FindCriterion(R1.1) = %v, %v, want true, nil", ok, err)
	}
	ok, err := FindCriterion(data, "R1.9")
	if err != nil || ok {
		t.Fatalf("FindCriterion(R1.9) = %v, %v, want false, nil", ok, err)
	}
	if !errors.Is(err, ErrNoCriterion) && err != nil {
		t.Fatalf("unknown criterion err = %v, want ErrNoCriterion or nil", err)
	}
	if _, err := FindCriterion([]byte("id: R1\nstate: draft\n"), "R1.1"); err == nil {
		t.Fatal("FindCriterion with no criteria list = nil error, want a refusal")
	}
}
