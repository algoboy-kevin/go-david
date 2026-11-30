package model

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseIDValid(t *testing.T) {
	tests := []struct {
		in   string
		want ID
	}{
		{"R1", ID{Kind: KindRequirement, N: 1}},
		{"R14", ID{Kind: KindRequirement, N: 14}},
		{"R14.2", ID{Kind: KindCriterion, N: 14, M: 2}},
		{"F8", ID{Kind: KindFeature, N: 8}},
		{"S4", ID{Kind: KindSpec, N: 4}},
		{"REV3", ID{Kind: KindReview, N: 3}},
		{"DOC5", ID{Kind: KindDocument, N: 5}},
		{"R100.20", ID{Kind: KindCriterion, N: 100, M: 20}},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseID(tc.in)
			if err != nil {
				t.Fatalf("ParseID(%q) returned error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("ParseID(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
			s := got.String()
			rt, err := ParseID(s)
			if err != nil {
				t.Fatalf("ParseID(String(%q)) = ParseID(%q) returned error: %v", tc.in, s, err)
			}
			if rt != got {
				t.Fatalf("round trip %q: got %+v, want %+v", tc.in, rt, got)
			}
		})
	}
}

func TestParseIDInvalid(t *testing.T) {
	tests := []string{
		"",
		"R0",
		"R01",
		"r14",
		"R14.",
		"R14.0",
		"R14.02",
		"R.1",
		"F8.1",
		"REV",
		"REVX",
		"R14 ",
		" R14",
		"+R14",
		"R-1",
		"RR1",
		"DOC0",
		"S4.1",
		"R99999999999999999999",
	}
	for _, in := range tests {
		t.Run(fmt.Sprintf("%q", in), func(t *testing.T) {
			_, err := ParseID(in)
			if err == nil {
				t.Fatalf("ParseID(%q) returned no error", in)
			}
			quoted := fmt.Sprintf("%q", in)
			if !strings.Contains(err.Error(), quoted) {
				t.Fatalf("ParseID(%q) error %q does not name the input in quotes", in, err)
			}
			if !strings.Contains(err.Error(), "R<n>") || !strings.Contains(err.Error(), "REV<n>") || !strings.Contains(err.Error(), "DOC<n>") {
				t.Fatalf("ParseID(%q) error %q does not list the valid forms", in, err)
			}
		})
	}
}

func TestProblemString(t *testing.T) {
	tests := []struct {
		name string
		in   Problem
		want string
	}{
		{
			name: "with field",
			in:   Problem{Path: "docs/requirements/R14-a.yaml", Field: "criteria[0].state", Message: "must be draft", Fix: "set state to draft"},
			want: "docs/requirements/R14-a.yaml: criteria[0].state: must be draft | fix: set state to draft",
		},
		{
			name: "without field",
			in:   Problem{Path: "docs/requirements/R14-a.yaml", Message: "bad front matter", Fix: "add --- delimiters"},
			want: "docs/requirements/R14-a.yaml: bad front matter | fix: add --- delimiters",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.String(); got != tc.want {
				t.Fatalf("Problem.String() = %q, want %q", got, tc.want)
			}
		})
	}
}
