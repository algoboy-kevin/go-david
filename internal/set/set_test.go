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
