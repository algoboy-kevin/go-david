package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// fixtureItems is the synthetic workspace shared by every table case: the
// four A8 lines (R14, F8, S4, DOC5), a second requirement with an empty ID
// list and a passed+waived criteria ratio, a review item and a document.
func fixtureItems() Items {
	return Items{
		Requirements: []model.Requirement{
			{
				ID: "R14", Title: "Reconnect on feed drop",
				Priority: model.PriorityMust, Phase: "v0.2", State: model.ReqDraft,
				Features: []string{"F8"},
				Criteria: []model.Criterion{{ID: "R14.1", State: model.CritNotRun}},
			},
			{
				ID: "R20", Title: "Second requirement",
				Priority: model.PriorityShould, State: model.ReqApproved,
				Criteria: []model.Criterion{
					{ID: "R20.1", State: model.CritPassed},
					{ID: "R20.2", State: model.CritWaived},
				},
			},
		},
		Features: []model.Feature{{
			ID: "F8", Title: "Feed reconnect", Layer: "core", State: model.FeatPlanned,
			Needs: []string{"F3"}, Requirements: []string{"R14"}, Specs: []string{"S4"},
		}},
		Specs: []model.Spec{{
			ID: "S4", Title: "Reconnect contract", State: model.SpecApproved,
			Requirements: []string{"R14"},
		}},
		Reviews: []model.ReviewItem{{
			ID: "REV3", Title: "Scope change", Type: model.RevScopeChange,
			Severity: model.SevHigh, State: model.RevPending, Blocks: []string{"R20"},
		}},
		Documents: []model.Document{{
			ID: "DOC5", Title: "Feed incident report", Kind: "design",
			State: model.DocCurrent, Links: []string{"R14", "F8"},
		}},
	}
}

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "list", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

func TestListGolden(t *testing.T) {
	tests := []struct {
		name  string
		items Items
		opt   Options
		file  string
	}{
		{"requirements", fixtureItems(), Options{Kind: KindRequirement}, "list-R.txt"},
		{"features", fixtureItems(), Options{Kind: KindFeature}, "list-F.txt"},
		{"specs", fixtureItems(), Options{Kind: KindSpec}, "list-S.txt"},
		{"reviews", fixtureItems(), Options{Kind: KindReview}, "list-REV.txt"},
		{"documents", fixtureItems(), Options{Kind: KindDocument}, "list-DOC.txt"},
		{"all kinds", fixtureItems(), Options{}, "list-all.txt"},
		{"empty", Items{}, Options{}, "empty.txt"},
		{"next id", fixtureItems(), Options{Kind: KindRequirement, NextID: true}, "next-id.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := List(tc.items, tc.opt)
			if err != nil {
				t.Fatalf("List() error: %v", err)
			}
			if want := golden(t, tc.file); got != want {
				t.Fatalf("List() = %q, want golden %q", got, want)
			}
		})
	}
}

// TestListStableOrderShuffled reverses every input slice: the output must be
// byte-identical because the formatter sorts by kind then numeric ID.
func TestListStableOrderShuffled(t *testing.T) {
	items := fixtureItems()
	for i, j := 0, len(items.Requirements)-1; i < j; i, j = i+1, j-1 {
		items.Requirements[i], items.Requirements[j] = items.Requirements[j], items.Requirements[i]
	}
	for i, j := 0, len(items.Features)-1; i < j; i, j = i+1, j-1 {
		items.Features[i], items.Features[j] = items.Features[j], items.Features[i]
	}
	for i, j := 0, len(items.Specs)-1; i < j; i, j = i+1, j-1 {
		items.Specs[i], items.Specs[j] = items.Specs[j], items.Specs[i]
	}
	for i, j := 0, len(items.Reviews)-1; i < j; i, j = i+1, j-1 {
		items.Reviews[i], items.Reviews[j] = items.Reviews[j], items.Reviews[i]
	}
	for i, j := 0, len(items.Documents)-1; i < j; i, j = i+1, j-1 {
		items.Documents[i], items.Documents[j] = items.Documents[j], items.Documents[i]
	}
	got, err := List(items, Options{})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if want := golden(t, "list-all.txt"); got != want {
		t.Fatalf("shuffled List() = %q, want %q", got, want)
	}
}

func TestFilters(t *testing.T) {
	tests := []struct {
		name string
		opt  Options
		want string
	}{
		{"phase matches one requirement", Options{Kind: KindRequirement, Phase: "v0.2"},
			"R14  draft  must  v0.2  Reconnect on feed drop  F:8  S:4  A:0/1\n"},
		{"phase with no match", Options{Kind: KindRequirement, Phase: "v9.9"}, ""},
		{"state on requirements", Options{Kind: KindRequirement, State: "approved"},
			"R20  approved  should  -  Second requirement  F:-  S:-  A:2/2\n"},
		{"state over all kinds", Options{State: "draft"},
			"R14  draft  must  v0.2  Reconnect on feed drop  F:8  S:4  A:0/1\n"},
		{"state on wrong kind", Options{Kind: KindFeature, State: "planned"},
			"F8  planned  core  -  Feed reconnect  needs F:3  R:14  S:4\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := List(fixtureItems(), tc.opt)
			if err != nil {
				t.Fatalf("List() error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("List() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCriteriaRatio pins A:x/y: passed and waived count as passed, not_run
// and failed do not, and no criteria renders A:0/0 rather than a blank.
func TestCriteriaRatio(t *testing.T) {
	items := Items{Requirements: []model.Requirement{
		{ID: "R1", Criteria: []model.Criterion{
			{ID: "R1.1", State: model.CritPassed},
			{ID: "R1.2", State: model.CritWaived},
			{ID: "R1.3", State: model.CritNotRun},
		}},
		{ID: "R2"},
	}}
	got, err := List(items, Options{Kind: KindRequirement})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if !strings.Contains(got, "A:2/3") {
		t.Fatalf("List() = %q, want A:2/3", got)
	}
	if !strings.Contains(got, "A:0/0") {
		t.Fatalf("List() = %q, want A:0/0", got)
	}
}

// TestReverseIndexAndDash pins the derived columns: F: and S: on a
// requirement are reverse indexes, S4's F: is the reverse of feature specs,
// and an empty ID list is "-" with no trailing whitespace.
func TestReverseIndexAndDash(t *testing.T) {
	got, err := List(fixtureItems(), Options{})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	for _, want := range []string{
		"R14  draft  must  v0.2  Reconnect on feed drop  F:8  S:4  A:0/1",
		"R20  approved  should  -  Second requirement  F:-  S:-  A:2/2",
		"S4  approved  Reconnect contract  R:14  F:8",
		"F8  planned  core  -  Feed reconnect  needs F:3  R:14  S:4",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("List() = %q, want line %q", got, want)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if line == "" || strings.HasSuffix(line, " ") || strings.Contains(line, "   ") {
			t.Fatalf("bad column spacing in line %q", line)
		}
	}
}

func TestNextID(t *testing.T) {
	items := Items{
		Requirements: []model.Requirement{{ID: "R1"}, {ID: "R3"}},
		Features:     []model.Feature{{ID: "F2"}},
		Specs:        []model.Spec{{ID: "S1"}},
		Reviews:      []model.ReviewItem{{ID: "REV1"}},
		Documents:    []model.Document{{ID: "DOC1"}},
	}
	tests := []struct {
		kind Kind
		want string
	}{
		{KindRequirement, "R4"}, // A10: max(n)+1; a gap is reserved, never reused
		{KindFeature, "F3"},
		{KindSpec, "S2"},
		{KindReview, "REV2"},
		{KindDocument, "DOC2"},
	}
	for _, tc := range tests {
		got, err := NextID(items, tc.kind)
		if err != nil {
			t.Fatalf("NextID(%q) error: %v", tc.kind, err)
		}
		if got != tc.want {
			t.Errorf("NextID(%q) = %q, want %q", tc.kind, got, tc.want)
		}
	}

	// An empty workspace starts at 1, never at 0 and never at "".
	got, err := NextID(Items{}, KindRequirement)
	if err != nil || got != "R1" {
		t.Fatalf("NextID(empty) = (%q, %v), want R1", got, err)
	}

	// No kind is a usage refusal (exit 2 through the command layer).
	if _, err := NextID(items, KindAll); err == nil {
		t.Fatal("NextID(all kinds) = nil error, want a refusal")
	} else if _, ok := err.(*Refusal); !ok || !err.(*Refusal).Usage {
		t.Fatalf("NextID(all kinds) error = %v, want a *Refusal with Usage=true", err)
	}
	if _, err := List(items, Options{NextID: true}); err == nil {
		t.Fatal("List(--next-id without KIND) = nil error, want a refusal")
	}
	if _, err := JSON(items, Options{NextID: true}); err == nil {
		t.Fatal("JSON(--next-id without KIND) = nil error, want a refusal")
	}
}

func TestRefusals(t *testing.T) {
	tests := []struct {
		name     string
		opt      Options
		wantUse  bool
		wantFail bool
	}{
		{"unknown kind", Options{Kind: Kind("X")}, true, true},
		{"unknown state for kind", Options{Kind: KindFeature, State: "draft"}, false, true},
		{"valid state for kind", Options{Kind: KindFeature, State: "planned"}, false, false},
		{"state valid for another kind", Options{Kind: KindAll, State: "draft"}, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			text, textErr := List(fixtureItems(), tc.opt)
			_, jsonErr := JSON(fixtureItems(), tc.opt)
			if !tc.wantFail {
				if textErr != nil || jsonErr != nil {
					t.Fatalf("unexpected errors: text=%v json=%v", textErr, jsonErr)
				}
				return
			}
			if text != "" {
				t.Fatalf("text output on refusal = %q, want empty", text)
			}
			for label, err := range map[string]error{"List": textErr, "JSON": jsonErr} {
				var refusal *Refusal
				if err == nil {
					t.Fatalf("%s returned no error, want %s refusal", label, map[bool]string{true: "usage", false: "data"}[tc.wantUse])
				}
				if !asRefusal(err, &refusal) {
					t.Fatalf("%s error = %T (%v), want *Refusal", label, err, err)
				}
				if refusal.Usage != tc.wantUse {
					t.Errorf("%s refusal.Usage = %v, want %v", label, refusal.Usage, tc.wantUse)
				}
				if refusal.Problem.Fix == "" {
					t.Errorf("%s refusal has no fix text", label)
				}
			}
		})
	}
}

func asRefusal(err error, target **Refusal) bool {
	r, ok := err.(*Refusal)
	if ok {
		*target = r
	}
	return ok
}

func TestJSONGoldenAndEnvelope(t *testing.T) {
	b, err := JSON(fixtureItems(), Options{Kind: KindRequirement})
	if err != nil {
		t.Fatalf("JSON() error: %v", err)
	}
	if want := golden(t, "list-R-json.txt"); string(b)+"\n" != want {
		t.Fatalf("JSON() = %s, want golden %s", b, want)
	}

	var envelope map[string]any
	if err := json.Unmarshal(b, &envelope); err != nil {
		t.Fatalf("JSON is not valid JSON: %v", err)
	}
	for key, want := range map[string]any{
		"schema": float64(1), "command": "list", "ok": true,
		"kind": "R", "count": float64(2),
	} {
		if envelope[key] != want {
			t.Errorf("envelope[%q] = %v, want %v", key, envelope[key], want)
		}
	}
	if v, ok := envelope["project"]; !ok || v != nil {
		t.Errorf("envelope[project] = %v (present=%v), want null", v, ok)
	}
	items, ok := envelope["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("envelope[items] = %v, want two items", envelope["items"])
	}
	first, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("first item = %T, want object", items[0])
	}
	// Every field name in the reference corpus must be present, including the
	// ones the Go model does not carry yet (null / 0 in our output).
	for _, key := range []string{
		"blocked", "blocked_reason", "body_chars", "hypothesis_ref", "id", "kind",
		"legacy", "links", "notes", "origin", "phase", "prd_ref", "priority",
		"project", "rationale", "ref", "statement", "status", "status_reason",
		"superseded_by", "title", "updated_at",
	} {
		if _, ok := first[key]; !ok {
			t.Errorf("item is missing reference key %q", key)
		}
	}
	for key, want := range map[string]any{
		"id": float64(14), "ref": "R14", "kind": "requirement", "status": "draft",
		"priority": "must", "phase": "v0.2", "title": "Reconnect on feed drop",
		"blocked": float64(0), "body_chars": float64(0), "origin": nil,
		"updated_at": nil,
	} {
		if first[key] != want {
			t.Errorf("item[%q] = %v, want %v", key, first[key], want)
		}
	}
	links, ok := first["links"].(map[string]any)
	if !ok {
		t.Fatalf("item[links] = %T, want object", first["links"])
	}
	for key, want := range map[string]any{
		"criteria_passed": float64(0), "criteria_total": float64(1),
	} {
		if links[key] != want {
			t.Errorf("links[%q] = %v, want %v", key, links[key], want)
		}
	}
}

// TestLinkSources pins where each link column comes from: the requirement's own
// features field decides F: (PRD section 7: approved needs a linked feature, and
// that link is stored on the requirement), while S: has no field on a
// requirement and is therefore the reverse index over specs. A fixture where the
// two directions disagree is the only way to tell them apart.
func TestLinkSources(t *testing.T) {
	items := Items{
		Requirements: []model.Requirement{{
			ID: "R14", Title: "Reconnect on feed drop", State: model.ReqDraft,
			Priority: model.PriorityMust, Phase: "v0.2",
			Features: []string{"F99"}, // forward: what the requirement records
		}},
		Features: []model.Feature{{
			ID: "F8", Title: "Feed reconnect", State: model.FeatPlanned,
			Layer: "core", Requirements: []string{"R14"}, // reverse would say F:8
		}},
		Specs: []model.Spec{{
			ID: "S4", Title: "Reconnect contract", State: model.SpecApproved,
			Requirements: []string{"R14"},
		}},
	}
	got, err := List(items, Options{Kind: KindRequirement})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	want := "R14  draft  must  v0.2  Reconnect on feed drop  F:99  S:4  A:0/0\n"
	if got != want {
		t.Fatalf("List() = %q, want %q (F: must come from the requirement's own field)", got, want)
	}
}

// TestCommaJoinedIDLists pins the separator of a multi-ID column; a single-ID
// fixture cannot catch a wrong separator.
func TestCommaJoinedIDLists(t *testing.T) {
	items := Items{
		Requirements: []model.Requirement{{
			ID: "R14", Title: "Reconnect", State: model.ReqDraft, Priority: model.PriorityMust,
			Features: []string{"F9", "F8"},
		}},
		Specs: []model.Spec{
			{ID: "S5", Title: "b", State: model.SpecDraft, Requirements: []string{"R14"}},
			{ID: "S4", Title: "a", State: model.SpecDraft, Requirements: []string{"R14"}},
		},
		Reviews: []model.ReviewItem{{
			ID: "REV3", Title: "Scope", Type: model.RevScopeChange, Severity: model.SevHigh,
			State: model.RevPending, Blocks: []string{"R20", "R21"},
		}},
		Documents: []model.Document{{
			ID: "DOC5", Title: "Report", Kind: "design", State: model.DocCurrent,
			Links: []string{"R14", "F8", "S4"},
		}},
	}
	got, err := List(items, Options{})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	want := "R14  draft  must  -  Reconnect  F:9,8  S:5,4  A:0/0\n" +
		"S4  draft  a  R:14  F:-\n" +
		"S5  draft  b  R:14  F:-\n" +
		"REV3  pending  high  Scope  blocks R20,R21\n" +
		"DOC5  design  current  Report  links R14,F8,S4\n"
	if got != want {
		t.Fatalf("List() = %q, want %q", got, want)
	}
}

// TestPureImports proves the production file stays free of I/O imports. The
// test file itself may read source; the formatter may not.
func TestPureImports(t *testing.T) {
	data, err := os.ReadFile("list.go")
	if err != nil {
		t.Fatalf("read list.go: %v", err)
	}
	src := string(data)
	start := strings.Index(src, "import (")
	end := strings.Index(src[start:], "\n)")
	if start < 0 || end < 0 {
		t.Fatal("list.go has no parenthesised import block")
	}
	block := src[start : start+end]
	for _, forbidden := range []string{`"os"`, `"io"`, `"net"`, `"os/exec"`, `"time"`} {
		if strings.Contains(block, forbidden) {
			t.Errorf("internal/output/list.go imports forbidden package %s", forbidden)
		}
	}
}

// TestEmptyCellsRenderDash pins A8's no-empty-cell rule for the two columns a
// fresh item can leave blank: a new feature has no layer yet and a new document
// no kind, and a compact line with a blank cell reads as a broken format.
func TestEmptyCellsRenderDash(t *testing.T) {
	items := Items{
		Features:  []model.Feature{{ID: "F1", Title: "Feed reconnect", State: model.FeatPlanned, Layer: ""}},
		Documents: []model.Document{{ID: "DOC1", Title: "Report", State: model.DocCurrent, Kind: ""}},
	}
	got, err := List(items, Options{})
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	want := "F1  planned  -  -  Feed reconnect  needs F:-  R:-  S:-\n" +
		"DOC1  -  current  Report  links -\n"
	if got != want {
		t.Fatalf("List() = %q, want %q", got, want)
	}
}
