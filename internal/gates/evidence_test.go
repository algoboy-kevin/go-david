package gates

import (
	"strings"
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

// movedFile has the quote once, on line 3, and the citation below points at
// line 1: the shape a line inserted above a cited quote produces.
const movedFile = "package a\n\n	if err != nil {\n		return\n	}\n"

func TestCheckEvidenceNamesOneMovedLine(t *testing.T) {
	read := memReader(map[string]string{"a.go": movedFile})
	items := evidenceItems(model.Criterion{ID: "R14.1", State: model.CritPassed,
		Evidence: `"if err != nil {" -- a.go:1`})
	got := CheckEvidence(items, read)
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want one", got)
	}
	if got[0].Code != "evidence_unresolved" || got[0].Severity != workspace.SevError {
		t.Fatalf("finding = %+v, want an evidence_unresolved error", got[0])
	}
	want := `rewrite R14.1 evidence as "exact line" -- path:line; same quote is now at a.go:3`
	if got[0].Fix != want {
		t.Errorf("Fix = %q, want %q", got[0].Fix, want)
	}
	if !strings.Contains(got[0].Message, "is not at a.go:1") {
		t.Errorf("Message = %q, want it to keep naming the cited line", got[0].Message)
	}
	if want := "evidence"; got[0].Field != want {
		t.Errorf("Field = %q, want %q (the code and severity are unchanged)", got[0].Field, want)
	}
}

func TestCheckEvidenceStaysQuietWhenTheMoveIsNotUnique(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"two matches", "package a\n	if err != nil {\n	}\n	if err != nil {\n"},
		{"no match", "package a\n	if err == nil {\n"},
	}
	want := `rewrite R14.1 evidence as "exact line" -- path:line`
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := evidenceItems(model.Criterion{ID: "R14.1", State: model.CritPassed,
				Evidence: `"if err != nil {" -- a.go:1`})
			got := CheckEvidence(items, memReader(map[string]string{"a.go": tc.body}))
			if len(got) != 1 {
				t.Fatalf("findings = %+v, want one", got)
			}
			if got[0].Fix != want {
				t.Errorf("Fix = %q, want the unchanged %q", got[0].Fix, want)
			}
		})
	}
}

func TestQuoteLines(t *testing.T) {
	body := []byte("a\n  quote  \nquote\nb\n")
	got := QuoteLines(body, "quote")
	if len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("QuoteLines = %v, want [2 3] (trimmed, case-sensitive)", got)
	}
	if n := QuoteLines(body, "QUOTE"); len(n) != 0 {
		t.Errorf("QuoteLines(QUOTE) = %v, want none", n)
	}
}

func TestUniqueQuoteLine(t *testing.T) {
	read := memReader(map[string]string{
		"one.go": "a\nquote\nb\n",
		"two.go": "quote\nquote\n",
	})
	tests := []struct {
		name  string
		ref   EvidenceRef
		line  int
		count int
	}{
		{"unique", EvidenceRef{Quote: "quote", Path: "one.go", Line: 1}, 2, 1},
		{"several", EvidenceRef{Quote: "quote", Path: "two.go", Line: 1}, 0, 2},
		{"absent", EvidenceRef{Quote: "quote", Path: "one.go", Line: 5}, 2, 1},
		{"missing file", EvidenceRef{Quote: "quote", Path: "gone.go", Line: 1}, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			line, count := UniqueQuoteLine(tc.ref, read)
			if line != tc.line || count != tc.count {
				t.Errorf("UniqueQuoteLine = (%d, %d), want (%d, %d)", line, count, tc.line, tc.count)
			}
		})
	}
	// A nil reader is a refusal, never a panic.
	if line, count := UniqueQuoteLine(EvidenceRef{Quote: "quote", Path: "one.go"}, nil); line != 0 || count != 0 {
		t.Errorf("UniqueQuoteLine(nil reader) = (%d, %d), want (0, 0)", line, count)
	}
}

func TestCheckEvidenceLevel(t *testing.T) {
	read := memReader(map[string]string{"a.go": "package a\nproven line\n"})
	valid := `"proven line" -- a.go:2`
	tests := []struct {
		name  string
		state model.CriterionState
		level model.EvidenceLevel
		text  string
		ev    string
		want  []workspace.Finding
	}{
		{
			name:  "none on a passed criterion is an error",
			state: model.CritPassed,
			level: model.EvNone,
			text:  "returns the parsed value",
			ev:    valid,
			want: []workspace.Finding{{
				Code: "evidence_level_none", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence_level",
				Message: "R14.1 is passed but declares evidence_level none",
				Fix:     "set evidence_level to the level the proof actually has",
			}},
		},
		{
			name:  "none on a waived criterion is an error",
			state: model.CritWaived,
			level: model.EvNone,
			text:  "returns the parsed value",
			ev:    valid,
			want: []workspace.Finding{{
				Code: "evidence_level_none", Severity: workspace.SevError, Ref: "R14.1", Field: "evidence_level",
				Message: "R14.1 is waived but declares evidence_level none",
				Fix:     "set evidence_level to the level the proof actually has",
			}},
		},
		{
			name:  "none on a not_run criterion is silent",
			state: model.CritNotRun,
			level: model.EvNone,
			text:  "returns the parsed value",
		},
		{
			name:  "none on a failed criterion is silent",
			state: model.CritFailed,
			level: model.EvNone,
			text:  "returns the parsed value",
		},
		{
			name:  "unit with verb text warns",
			state: model.CritPassed,
			level: model.EvUnit,
			text:  "the binary runs the migration",
			ev:    valid,
			want: []workspace.Finding{{
				Code: "evidence_level_low", Severity: workspace.SevWarning, Ref: "R14.1", Field: "evidence_level",
				Message: `R14.1 declares evidence_level unit but its text names the verb action "runs"`,
				Fix:     "prove the verb through the built binary or declare unit honestly",
			}},
		},
		{
			name:  "verb match is case-insensitive and whole word",
			state: model.CritPassed,
			level: model.EvUnit,
			text:  "PRINTS the report and exits cleanly",
			ev:    valid,
			want: []workspace.Finding{{
				Code: "evidence_level_low", Severity: workspace.SevWarning, Ref: "R14.1", Field: "evidence_level",
				Message: `R14.1 declares evidence_level unit but its text names the verb action "PRINTS"`,
				Fix:     "prove the verb through the built binary or declare unit honestly",
			}},
		},
		{
			name:  "unit without a verb declares honestly",
			state: model.CritPassed,
			level: model.EvUnit,
			text:  "reconnects within five seconds",
			ev:    valid,
		},
		{
			name:  "a verb inside a longer word is not a verb action",
			state: model.CritPassed,
			level: model.EvUnit,
			text:  "reinstalls nothing",
			ev:    valid,
		},
		{
			name:  "integration with verb text is silent",
			state: model.CritPassed,
			level: model.EvIntegration,
			text:  "the binary runs the migration",
			ev:    valid,
		},
		{
			name:  "unit on an unproven criterion still warns",
			state: model.CritNotRun,
			level: model.EvUnit,
			text:  "the binary launches the daemon",
			want: []workspace.Finding{{
				Code: "evidence_level_low", Severity: workspace.SevWarning, Ref: "R14.1", Field: "evidence_level",
				Message: `R14.1 declares evidence_level unit but its text names the verb action "launches"`,
				Fix:     "prove the verb through the built binary or declare unit honestly",
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := evidenceItems(model.Criterion{ID: "R14.1", Text: tc.text, State: tc.state,
				EvidenceLevel: tc.level, Evidence: tc.ev})
			got := CheckEvidence(items, read)
			if len(got) != len(tc.want) {
				t.Fatalf("findings = %+v, want %+v", got, tc.want)
			}
			for i, f := range got {
				w := tc.want[i]
				if f.Code != w.Code || f.Severity != w.Severity || f.Ref != w.Ref || f.Field != w.Field {
					t.Errorf("finding[%d] = %+v, want code=%s severity=%s ref=%s field=%s", i, f, w.Code, w.Severity, w.Ref, w.Field)
				}
				if f.Message != w.Message || f.Fix != w.Fix {
					t.Errorf("finding[%d] = %q / %q, want %q / %q", i, f.Message, f.Fix, w.Message, w.Fix)
				}
			}
		})
	}
}

func TestCheckEvidenceLevelReadsNoFile(t *testing.T) {
	// A level finding must not depend on the reader: an unreadable citation
	// still reports the declared-level problem (and resolution separately).
	items := evidenceItems(model.Criterion{ID: "R14.1", Text: "runs", State: model.CritPassed,
		EvidenceLevel: model.EvNone, Evidence: `"gone" -- missing.go:1`})
	got := CheckEvidence(items, memReader(nil))
	codes := make([]string, 0, len(got))
	for _, f := range got {
		codes = append(codes, f.Code)
	}
	if len(got) != 2 || codes[0] != "evidence_unresolved" || codes[1] != "evidence_level_none" {
		t.Fatalf("findings = %+v, want the unresolved error and the level error", got)
	}
}
