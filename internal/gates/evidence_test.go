package gates

import (
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// memReader is the pure stand-in for the command layer's Source/git reader.
func memReader(files map[string]string) LineReader {
	return func(path string) ([]byte, bool) {
		body, ok := files[path]
		return []byte(body), ok
	}
}

func evidenceItems(criteria ...model.Criterion) output.Items {
	return output.Items{Requirements: []model.Requirement{{ID: "R14", Criteria: criteria}}}
}

func TestParseEvidenceForm(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  EvidenceRef
		ok    bool
	}{
		{"accepted", `"exact line" -- internal/net/reconnect.go:41`, EvidenceRef{Quote: "exact line", Path: "internal/net/reconnect.go", Line: 41}, true},
		{"nested path and spaces", `"a b" -- sub/dir/file.go:1`, EvidenceRef{Quote: "a b", Path: "sub/dir/file.go", Line: 1}, true},
		{"dot path segment cleaned", `"x" -- ./a/b.go:7`, EvidenceRef{Quote: "x", Path: "a/b.go", Line: 7}, true},
		{"no quotes", `x -- a.go:1`, EvidenceRef{}, false},
		{"single dash", `"x" - a.go:1`, EvidenceRef{}, false},
		{"line zero", `"x" -- a.go:0`, EvidenceRef{}, false},
		{"leading zero line", `"x" -- a.go:007`, EvidenceRef{}, false},
		{"absolute path", `"x" -- /a.go:1`, EvidenceRef{}, false},
		{"dotdot segment", `"x" -- ../a.go:1`, EvidenceRef{}, false},
		{"nested dotdot segment", `"x" -- a/../b.go:1`, EvidenceRef{}, false},
		{"empty quote", `"" -- a.go:1`, EvidenceRef{}, false},
		{"empty path", `"x" -- :1`, EvidenceRef{}, false},
		{"extra colon", `"x" -- a.go:1:2`, EvidenceRef{}, false},
		{"empty", ``, EvidenceRef{}, false},
		{"no separator", `"x"`, EvidenceRef{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseEvidence(tc.input)
			if ok != tc.ok || got != tc.want {
				t.Errorf("ParseEvidence(%q) = (%+v, %v), want (%+v, %v)", tc.input, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestCheckEvidenceResolution(t *testing.T) {
	read := memReader(map[string]string{
		"internal/net/reconnect.go": "package net\n  exact line  \n",
	})
	tests := []struct {
		name  string
		state model.CriterionState
		ev    string
		want  []workspace.Finding
	}{
		{
			name:  "trimmed line matches case sensitively",
			state: model.CritPassed,
			ev:    `"exact line" -- internal/net/reconnect.go:2`,
		},
		{
			name:  "quoted text differs only in case",
			state: model.CritPassed,
			ev:    `"EXACT LINE" -- internal/net/reconnect.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
				Message: `R14.1 evidence does not resolve: "EXACT LINE" is not at internal/net/reconnect.go:2`,
			}},
		},
		{
			name:  "wrong line",
			state: model.CritWaived,
			ev:    `"exact line" -- internal/net/reconnect.go:1`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
				Message: `R14.1 evidence does not resolve: "exact line" is not at internal/net/reconnect.go:1`,
			}},
		},
		{
			name:  "missing file",
			state: model.CritPassed,
			ev:    `"exact line" -- missing.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
				Message: `R14.1 evidence does not resolve: "exact line" is not at missing.go:2`,
			}},
		},
		{
			name:  "line past end of file",
			state: model.CritPassed,
			ev:    `"exact line" -- internal/net/reconnect.go:99`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
				Message: `R14.1 evidence does not resolve: "exact line" is not at internal/net/reconnect.go:99`,
			}},
		},
		{
			name:  "bad form on passed criterion",
			state: model.CritPassed,
			ev:    `x -- internal/net/reconnect.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
			}},
		},
		{
			name:  "absolute path on passed criterion",
			state: model.CritPassed,
			ev:    `"exact line" -- /internal/net/reconnect.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
			}},
		},
		{
			name:  "dotdot path on passed criterion",
			state: model.CritPassed,
			ev:    `"exact line" -- ../internal/net/reconnect.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_unresolved", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence",
			}},
		},
		{
			name:  "free text on a not_run criterion warns",
			state: model.CritNotRun,
			ev:    `x -- internal/net/reconnect.go:2`,
			want: []workspace.Finding{{
				Code: "evidence_free_text", Severity: workspace.SevWarning, Ref: "R14.1", Field: "evidence",
			}},
		},
		{
			name:  "resolved free text on a not_run criterion is silent",
			state: model.CritNotRun,
			ev:    `"exact line" -- internal/net/reconnect.go:2`,
		},
		{
			name:  "empty evidence on a passed criterion is not this gate",
			state: model.CritPassed,
			ev:    "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := evidenceItems(model.Criterion{ID: "R14.1", State: tc.state, Evidence: tc.ev})
			got := CheckEvidence(items, read)
			if len(got) != len(tc.want) {
				t.Fatalf("findings = %+v, want %+v", got, tc.want)
			}
			for i, f := range got {
				w := tc.want[i]
				if f.Code != w.Code || f.Severity != w.Severity || f.Ref != w.Ref || f.Field != w.Field {
					t.Errorf("finding[%d] = %+v, want code=%s severity=%s ref=%s field=%s", i, f, w.Code, w.Severity, w.Ref, w.Field)
				}
				if w.Message != "" && f.Message != w.Message {
					t.Errorf("finding[%d] Message = %q, want %q", i, f.Message, w.Message)
				}
				if f.Fix == "" || f.Message == "" {
					t.Errorf("finding[%d] lacks a message or fix: %+v", i, f)
				}
			}
		})
	}
}

func TestCheckEvidenceOneFindingPerCriterion(t *testing.T) {
	items := evidenceItems(
		model.Criterion{ID: "R14.1", State: model.CritPassed, Evidence: `"missing" -- a.go:1`},
		model.Criterion{ID: "R14.2", State: model.CritPassed, Evidence: `"missing" -- a.go:1`},
	)
	got := CheckEvidence(items, memReader(nil))
	if len(got) != 2 || got[0].Ref != "R14.1" || got[1].Ref != "R14.2" {
		t.Fatalf("findings = %+v, want one per criterion", got)
	}
	wantFix := `rewrite R14.1 evidence as "exact line" -- path:line`
	if got[0].Fix != wantFix {
		t.Errorf("Fix = %q, want %q", got[0].Fix, wantFix)
	}
}
