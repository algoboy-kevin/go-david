package workspace

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func refItem(ref, kind, file string) RefItem {
	return RefItem{Ref: ref, Kind: kind, File: file}
}

func oneFinding(t *testing.T, findings []Finding) Finding {
	t.Helper()
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want 1: %#v", len(findings), findings)
	}
	return findings[0]
}

func TestBuildIndexDuplicateAcrossFiles(t *testing.T) {
	items := []RefItem{
		refItem("R14", "R", "docs/requirements/R14-a.yaml"),
		refItem("R14", "R", "docs/requirements/R14-b.yaml"),
	}
	idx, findings := BuildIndex(items)
	if len(idx.Items) != 2 || len(idx.ByRef["R14"]) != 2 {
		t.Fatalf("index did not keep both claims: %#v", idx)
	}
	f := oneFinding(t, findings)
	if f.Code != "duplicate_id" || f.Severity != SevError || f.Ref != "R14" {
		t.Errorf("finding = %+v, want error duplicate_id about R14", f)
	}
	if f.Message != "docs/requirements/R14-a.yaml, docs/requirements/R14-b.yaml" {
		t.Errorf("message = %q, want the two paths comma-space joined", f.Message)
	}
	if f.Fix != "delete or renumber the second item" {
		t.Errorf("fix = %q", f.Fix)
	}
}

func TestBuildIndexDuplicateCriterionInOneRequirement(t *testing.T) {
	it := refItem("R14", "R", "docs/requirements/R14.yaml")
	it.Criteria = []string{"R14.1", "R14.1"}
	_, findings := BuildIndex([]RefItem{it})
	f := oneFinding(t, findings)
	if f.Code != "duplicate_id" || f.Ref != "R14.1" {
		t.Errorf("finding = %+v, want error duplicate_id about R14.1", f)
	}
	if f.Message != "docs/requirements/R14.yaml" {
		t.Errorf("message = %q, want the requirement's path", f.Message)
	}
}

func TestBuildIndexNoDuplicate(t *testing.T) {
	items := []RefItem{
		refItem("R14", "R", "docs/requirements/R14.yaml"),
		refItem("F8", "F", "docs/features/F8.md"),
	}
	_, findings := BuildIndex(items)
	if len(findings) != 0 {
		t.Fatalf("clean index produced findings: %#v", findings)
	}
}

func TestCheckRefsUnresolvedInEveryField(t *testing.T) {
	tests := []struct {
		name  string
		field string
		item  RefItem
		ref   string
	}{
		{"features", "features", RefItem{Ref: "R14", Kind: "R", File: "docs/requirements/R14.yaml", Features: []string{"F9"}}, "F9"},
		{"needs", "needs", RefItem{Ref: "F8", Kind: "F", File: "docs/features/F8.md", Needs: []string{"F9"}}, "F9"},
		{"specs", "specs", RefItem{Ref: "F8", Kind: "F", File: "docs/features/F8.md", Specs: []string{"S9"}}, "S9"},
		{"requirements", "requirements", RefItem{Ref: "S4", Kind: "S", File: "docs/specs/S4.md", Requirements: []string{"R9"}}, "R9"},
		{"links", "links", RefItem{Ref: "DOC5", Kind: "DOC", File: "docs/supporting/DOC5.md", Links: []string{"DOC9"}}, "DOC9"},
		{"superseded_by", "superseded_by", RefItem{Ref: "S4", Kind: "S", File: "docs/specs/S4.md", SupersededBy: "S9"}, "S9"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			idx, dup := BuildIndex([]RefItem{tc.item})
			if len(dup) != 0 {
				t.Fatalf("unexpected duplicate findings: %#v", dup)
			}
			f := oneFinding(t, CheckRefs(idx))
			if f.Code != "unresolved_ref" || f.Severity != SevError || f.Ref != tc.ref {
				t.Errorf("finding = %+v, want error unresolved_ref about %s", f, tc.ref)
			}
			if f.Field != tc.field || f.File != tc.item.File {
				t.Errorf("field/file = %q/%q, want %q/%q", f.Field, f.File, tc.field, tc.item.File)
			}
			want := fmt.Sprintf("%s names %s, which does not exist", tc.field, tc.ref)
			if f.Message != want {
				t.Errorf("message = %q, want %q", f.Message, want)
			}
			if f.Fix != "add the missing item or remove the reference" {
				t.Errorf("fix = %q", f.Fix)
			}
		})
	}
}

func TestCheckRefsOtherKindIsUnresolved(t *testing.T) {
	// F8 exists, but a feature's specs field needs S IDs: an F ref there is
	// unresolved even though the ID itself is known.
	items := []RefItem{
		{Ref: "F7", Kind: "F", File: "docs/features/F7.md", Specs: []string{"F8"}},
		refItem("F8", "F", "docs/features/F8.md"),
	}
	idx, _ := BuildIndex(items)
	f := oneFinding(t, CheckRefs(idx))
	if f.Ref != "F8" || f.Field != "specs" || f.Code != "unresolved_ref" {
		t.Errorf("finding = %+v, want unresolved F8 in the feature's specs", f)
	}
}

func TestCheckRefsResolvesCriteriaAndSupersededBy(t *testing.T) {
	requirement := refItem("R14", "R", "docs/requirements/R14.yaml")
	requirement.Criteria = []string{"R14.1"}
	items := []RefItem{
		requirement,
		refItem("S5", "S", "docs/specs/S5-old.md"),
		{Ref: "S4", Kind: "S", File: "docs/specs/S4-new.md", SupersededBy: "S5",
			Requirements: []string{"R14"}},
		{Ref: "DOC5", Kind: "DOC", File: "docs/supporting/DOC5.md", Links: []string{"R14.1"}},
	}
	idx, _ := BuildIndex(items)
	if findings := CheckRefs(idx); len(findings) != 0 {
		t.Fatalf("known criterion and superseded-by IDs must resolve: %#v", findings)
	}
}

func TestCheckRefsOneFindingPerMissingRefPerField(t *testing.T) {
	it := refItem("R14", "R", "docs/requirements/R14.yaml")
	it.Features = []string{"F9", "F9"}
	idx, _ := BuildIndex([]RefItem{it})
	if findings := CheckRefs(idx); len(findings) != 1 {
		t.Fatalf("got %d findings for a repeated missing ref, want 1: %#v", len(findings), findings)
	}
}

func TestCheckCycles(t *testing.T) {
	tests := []struct {
		name  string
		items []RefItem
		want  string
	}{
		{
			name: "requirement cycle",
			items: []RefItem{
				{Ref: "R1", Kind: "R", File: "docs/requirements/R1.yaml", Needs: []string{"R2"}},
				{Ref: "R2", Kind: "R", File: "docs/requirements/R2.yaml", Needs: []string{"R1"}},
			},
			want: "R1 -> R2 -> R1",
		},
		{
			name: "feature cycle",
			items: []RefItem{
				{Ref: "F1", Kind: "F", File: "docs/features/F1.md", Needs: []string{"F2"}},
				{Ref: "F2", Kind: "F", File: "docs/features/F2.md", Needs: []string{"F1"}},
			},
			want: "F1 -> F2 -> F1",
		},
		{
			name: "spec cycle",
			items: []RefItem{
				{Ref: "S1", Kind: "S", File: "docs/specs/S1.md", Needs: []string{"S2"}},
				{Ref: "S2", Kind: "S", File: "docs/specs/S2.md", Needs: []string{"S1"}},
			},
			want: "S1 -> S2 -> S1",
		},
		{
			name: "self cycle",
			items: []RefItem{
				{Ref: "F8", Kind: "F", File: "docs/features/F8.md", Needs: []string{"F8"}},
			},
			want: "F8 -> F8",
		},
		{
			name: "cross-kind needs are not cycles",
			items: []RefItem{
				{Ref: "F8", Kind: "F", File: "docs/features/F8.md", Needs: []string{"R14"}},
				refItem("R14", "R", "docs/requirements/R14.yaml"),
			},
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			idx, _ := BuildIndex(tc.items)
			findings := CheckCycles(idx)
			if tc.want == "" {
				if len(findings) != 0 {
					t.Fatalf("unexpected cycles: %#v", findings)
				}
				return
			}
			f := oneFinding(t, findings)
			if f.Code != "dependency_cycle" || f.Severity != SevError || f.Field != "needs" {
				t.Errorf("finding = %+v, want error dependency_cycle in needs", f)
			}
			if f.Message != tc.want {
				t.Errorf("chain = %q, want %q", f.Message, tc.want)
			}
			if f.Fix != "remove one edge in the cycle" {
				t.Errorf("fix = %q", f.Fix)
			}
		})
	}
}

func TestCheckCyclesAcyclicDiamond(t *testing.T) {
	items := []RefItem{
		refItem("F1", "F", "docs/features/F1.md"),
		{Ref: "F2", Kind: "F", File: "docs/features/F2.md", Needs: []string{"F1"}},
		{Ref: "F3", Kind: "F", File: "docs/features/F3.md", Needs: []string{"F1"}},
		{Ref: "F4", Kind: "F", File: "docs/features/F4.md", Needs: []string{"F2", "F3"}},
	}
	idx, _ := BuildIndex(items)
	if findings := CheckCycles(idx); len(findings) != 0 {
		t.Fatalf("diamond must be acyclic: %#v", findings)
	}
}

func TestCheckCyclesOnePerCycle(t *testing.T) {
	items := []RefItem{
		{Ref: "F1", Kind: "F", File: "docs/features/F1.md", Needs: []string{"F2", "F3"}},
		{Ref: "F2", Kind: "F", File: "docs/features/F2.md", Needs: []string{"F3"}},
		{Ref: "F3", Kind: "F", File: "docs/features/F3.md", Needs: []string{"F1"}},
	}
	idx, _ := BuildIndex(items)
	findings := CheckCycles(idx)
	if len(findings) != 2 {
		t.Fatalf("got %d cycles, want 2: %#v", len(findings), findings)
	}
	got := []string{findings[0].Message, findings[1].Message}
	want := []string{"F1 -> F2 -> F3 -> F1", "F1 -> F3 -> F1"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("cycle %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSortFindings(t *testing.T) {
	input := []Finding{
		{Severity: SevWarning, Code: "orphan_doc", Ref: "DOC7", File: "docs/supporting/DOC7.md", Message: "w2"},
		{Severity: SevError, Code: "unresolved_ref", Ref: "F9", File: "docs/features/F8.md", Message: "e2"},
		{Severity: SevError, Code: "duplicate_id", Ref: "R14", File: "docs/requirements/R14.yaml", Message: "e1"},
		{Severity: SevWarning, Code: "agents_block_missing", Ref: "", File: "AGENTS.md", Message: "w1"},
		{Severity: SevError, Code: "duplicate_id", Ref: "F8", File: "docs/features/F8-a.md", Message: "same code later file"},
	}
	got := SortFindings(input)
	order := make([]string, 0, len(got))
	for _, f := range got {
		order = append(order, string(f.Severity)+"/"+f.Code+"/"+f.File+"/"+f.Ref)
	}
	want := []string{
		"error/duplicate_id/docs/features/F8-a.md/F8",
		"error/duplicate_id/docs/requirements/R14.yaml/R14",
		"error/unresolved_ref/docs/features/F8.md/F9",
		"warning/agents_block_missing/AGENTS.md/",
		"warning/orphan_doc/docs/supporting/DOC7.md/DOC7",
	}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %q, want %q", order, want)
	}
	if input[0].Code != "orphan_doc" {
		t.Fatal("SortFindings mutated its input")
	}
	got[0].Code = "changed"
	if input[0].Code != "orphan_doc" || got[0].Code != "changed" {
		t.Fatal("SortFindings did not return a copy")
	}
}

func TestDeterministicUnderShuffledInput(t *testing.T) {
	requirement := refItem("R14", "R", "docs/requirements/R14.yaml")
	requirement.Features = []string{"F9"}
	requirement.Criteria = []string{"R14.1", "R14.1"}
	items := []RefItem{
		requirement,
		refItem("R14", "R", "docs/requirements/R14-copy.yaml"),
		{Ref: "F8", Kind: "F", File: "docs/features/F8.md", Needs: []string{"F9"}},
		{Ref: "F9", Kind: "F", File: "docs/features/F9.md", Needs: []string{"F8"}},
	}
	run := func(in []RefItem) string {
		idx, findings := BuildIndex(in)
		findings = append(findings, CheckRefs(idx)...)
		findings = append(findings, CheckCycles(idx)...)
		var b strings.Builder
		for _, f := range SortFindings(findings) {
			fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%s|%s\n", f.Code, f.Severity, f.Ref, f.File, f.Field, f.Message, f.Fix)
		}
		return b.String()
	}
	first := run(items)
	reversed := append([]RefItem(nil), items...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	if second := run(reversed); first != second {
		t.Fatalf("input order leaked into output:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	if first == "" {
		t.Fatal("fixture produced no findings; the determinism test proved nothing")
	}
}

// TestPureImports proves the production file stays free of I/O imports. The
// test file itself may read source; the index builder may not.
func TestPureImports(t *testing.T) {
	data, err := os.ReadFile("refs.go")
	if err != nil {
		t.Fatalf("read refs.go: %v", err)
	}
	src := string(data)
	start := strings.Index(src, "import (")
	end := strings.Index(src[start:], "\n)")
	if start < 0 || end < 0 {
		t.Fatal("refs.go has no parenthesised import block")
	}
	block := src[start : start+end]
	for _, forbidden := range []string{`"os"`, `"io"`, `"net"`, `"os/exec"`, `"time"`} {
		if strings.Contains(block, forbidden) {
			t.Errorf("internal/workspace/refs.go imports forbidden package %s", forbidden)
		}
	}
}

// TestCycleEnumerationIsBounded pins the cap: a dense needs set has an
// exponential number of simple cycles, and check must terminate with a bounded
// list plus one summary finding rather than hang.
func TestCycleEnumerationIsBounded(t *testing.T) {
	ids := []string{"F1", "F2", "F3", "F4", "F5", "F6"}
	items := make([]RefItem, 0, len(ids))
	for _, id := range ids {
		var needs []string
		for _, other := range ids {
			if other != id {
				needs = append(needs, other)
			}
		}
		items = append(items, RefItem{Ref: id, Kind: "F", File: "docs/features/" + id + "-x.md", Needs: needs})
	}
	idx, dupes := BuildIndex(items)
	if len(dupes) != 0 {
		t.Fatalf("unexpected duplicate findings: %v", dupes)
	}
	got := CheckCycles(idx)
	if len(got) != maxCycleFindings+1 {
		t.Fatalf("cycles = %d, want %d (the cap plus one summary finding)", len(got), maxCycleFindings+1)
	}
	last := got[len(got)-1]
	if !strings.Contains(last.Message, "more than") || last.Ref != "" {
		t.Fatalf("summary finding = %+v, want the 'more than N cycles' message", last)
	}
	// Deterministic: the same input yields the same N findings in the same order.
	again := CheckCycles(idx)
	if len(again) != len(got) {
		t.Fatalf("second run = %d findings, want %d", len(again), len(got))
	}
	for i := range got {
		if got[i].Message != again[i].Message {
			t.Fatalf("run is not deterministic at %d: %q vs %q", i, got[i].Message, again[i].Message)
		}
	}
}
