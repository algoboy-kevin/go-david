package ids

import (
	"reflect"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{"case", "Reconnect On Feed Drop", "reconnect-on-feed-drop"},
		{"punctuation runs", "Hello!!!   World___", "hello-world"},
		{"leading and trailing", "---Leading and trailing---", "leading-and-trailing"},
		{"empty", "", "untitled"},
		{"only punctuation", "!!!", "untitled"},
		{"unicode letters kept", "Café Ωmega", "café-ωmega"},
		{"exactly 48", strings.Repeat("a", 48), strings.Repeat("a", 48)},
		{"hard cut at 48", strings.Repeat("a", 49), strings.Repeat("a", 48)},
		{
			"word boundary cut",
			"one two three four five six seven eight nine ten eleven twelve",
			"one-two-three-four-five-six-seven-eight-nine",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Slug(tc.title); got != tc.want {
				t.Errorf("Slug(%q) = %q, want %q", tc.title, got, tc.want)
			}
		})
	}
}

func TestNextFree(t *testing.T) {
	tests := []struct {
		name string
		kind string
		refs []string
		want string
		bad  bool
	}{
		{"empty set", "R", nil, "R1", false},
		{"gap stays reserved", "R", []string{"R1", "R3"}, "R4", false},
		{"one kind", "F", []string{"F1", "F2", "F9"}, "F10", false},
		{"per kind", "S", []string{"R5", "F9", "S2", "REV3", "DOC7"}, "S3", false},
		{"per kind review", "REV", []string{"R5", "F9", "S2", "REV3", "DOC7"}, "REV4", false},
		{"per kind document", "DOC", []string{"R5", "F9", "S2", "REV3", "DOC7"}, "DOC8", false},
		{"mixed kinds", "F", []string{"R1", "F10", "R3", "F2"}, "F11", false},
		{"criteria ignored", "R", []string{"R14.1", "R14.2"}, "R1", false},
		{"malformed ignored", "R", []string{"R", "R0", "r4", "junk", "R-3"}, "R1", false},
		{"unknown kind", "X", nil, "", true},
		{"empty kind", "", nil, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NextFree(tc.kind, tc.refs)
			if tc.bad {
				if err == nil {
					t.Fatalf("NextFree(%q, %v) = %q, want an error", tc.kind, tc.refs, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NextFree(%q, %v): %v", tc.kind, tc.refs, err)
			}
			if got != tc.want {
				t.Errorf("NextFree(%q, %v) = %q, want %q", tc.kind, tc.refs, got, tc.want)
			}
		})
	}
}

func TestFromBranches(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{
			"every kind",
			[]string{
				"docs/requirements/R14-reconnect.yaml",
				"docs/features/F8-feed.md",
				"docs/specs/S4-contract.md",
				"docs/reviews/REV3-scope.md",
				"docs/supporting/DOC5-report.md",
			},
			[]string{"R14", "F8", "S4", "REV3", "DOC5"},
		},
		{
			"without an ID prefix",
			[]string{"docs/PRD.md", "README.md", "docs/requirements/notes.md", ".david/config.yaml"},
			[]string{},
		},
		{
			"id without a slug still counts",
			[]string{"docs/requirements/R14.yaml"},
			[]string{"R14"},
		},
		{
			"malformed ids ignored",
			[]string{"docs/requirements/R0-x.yaml", "docs/requirements/r4-x.yaml", "docs/requirements/R-x.yaml"},
			[]string{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FromBranches(tc.paths)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FromBranches(%q) = %q, want %q", tc.paths, got, tc.want)
			}
		})
	}
}
