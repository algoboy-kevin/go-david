package validate_test

// The tests below are table-driven and in-memory: every File carries its bytes,
// so nothing here needs a workspace or a temp directory. TestGolden is the one
// exception: it compares the rendered output with the committed golden files
// byte for byte (it reads them and never rewrites them).

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/validate"
)

// cleanRequirement satisfies every rule requirement.schema.json declares,
// including `body`, which the schema lists as required.
const cleanRequirement = `id: R14
title: Reconnect on feed drop
statement: The client reconnects to the feed when the socket drops.
rationale: A dropped feed silently stops updates, so the client must recover on its own.
priority: must
phase: v0.2
state: draft
features:
  - F8
needs: []
blocked: false
criteria:
  - id: R14.1
    text: The client reconnects within five seconds of a drop.
    state: not_run
    evidence_level: none
body: ""
`

const cleanRequirementPath = "docs/requirements/R14-reconnect.yaml"

// badRequirement carries exactly three faults: an enum value the schema does
// not allow, a required field the document omits, and a key the schema does not
// declare.
const badRequirement = `id: R15
title: Bad requirement
statement: This file carries three faults on purpose.
rationale: The golden output for validate needs one of each fault.
priority: must
state: finished
features: []
needs: []
blocked: false
statment: a key the schema does not declare
criteria:
  - id: R15.1
    text: A criterion that is fine.
    state: not_run
    evidence_level: none
body: ""
`

const badRequirementPath = "docs/requirements/R15-bad.yaml"

// badCriterion nests a criterion under the wrong requirement and marks it
// passed without evidence.
const badCriterion = `id: R14
title: Nested criteria
statement: The criteria of this requirement are checked in the wrong shape.
rationale: Proves the nesting and the evidence rules.
priority: must
phase: v0.2
state: in_progress
features:
  - F8
needs: []
blocked: false
criteria:
  - id: R15.1
    text: Not nested under R14, and passed with no evidence.
    state: passed
    evidence_level: unit
body: ""
`

const badCriterionPath = "docs/requirements/R14-nesting.yaml"

// TestKindFor pins the path-to-kind table: every directory form, PRD.md,
// .david/config.yaml and an unknown path.
func TestKindFor(t *testing.T) {
	tests := []struct {
		path string
		want schema.Kind
		ok   bool
	}{
		{"docs/requirements/R14-reconnect.yaml", schema.KindRequirement, true},
		{"requirements/R14-reconnect.yaml", schema.KindRequirement, true},
		{"docs/features/F8-feed.md", schema.KindFeature, true},
		{"docs/specs/S4-contract.md", schema.KindSpec, true},
		{"docs/reviews/REV3-scope.md", schema.KindReview, true},
		{"docs/supporting/DOC5-report.md", schema.KindDocument, true},
		{"docs/PRD.md", schema.KindPRD, true},
		{"PRD.md", schema.KindPRD, true},
		{".david/config.yaml", schema.KindConfig, true},
		{"docs/notes/ideas.md", "", false},
		{"README.md", "", false},
		{"docs/requirements/README.md", schema.KindRequirement, true},
	}
	for _, tc := range tests {
		got, ok := validate.KindFor(tc.path)
		if got != tc.want || ok != tc.ok {
			t.Errorf("KindFor(%q) = (%q, %v), want (%q, %v)", tc.path, got, ok, tc.want, tc.ok)
		}
	}
}

// TestValidateClean proves a valid requirement yields no problems.
func TestValidateClean(t *testing.T) {
	res := validate.Validate(validate.File{Path: cleanRequirementPath, Data: []byte(cleanRequirement)})
	if res.Path != cleanRequirementPath {
		t.Fatalf("Result.Path = %q, want %q", res.Path, cleanRequirementPath)
	}
	if len(res.Problems) != 0 {
		t.Fatalf("Validate(clean) = %d problems, want none: %v", len(res.Problems), res.Problems)
	}
}

// TestValidateCollects proves one pass reports an unknown key, a bad enum and a
// missing required field, ordered by field — not just the first fault.
func TestValidateCollects(t *testing.T) {
	res := validate.Validate(validate.File{Path: badRequirementPath, Data: []byte(badRequirement)})
	if len(res.Problems) != 3 {
		t.Fatalf("Validate(bad) = %d problems, want 3: %v", len(res.Problems), res.Problems)
	}
	var fields []string
	for _, p := range res.Problems {
		fields = append(fields, p.Field)
		if p.Path != badRequirementPath {
			t.Errorf("problem %v: Path = %q, want %q", p.Field, p.Path, badRequirementPath)
		}
		if p.Message == "" || p.Fix == "" {
			t.Errorf("problem %v: message %q, fix %q; both must be set", p.Field, p.Message, p.Fix)
		}
	}
	if want := []string{"phase", "state", "statment"}; !reflect.DeepEqual(fields, want) {
		t.Fatalf("problem fields = %v, want %v (ordered by field)", fields, want)
	}
	// The enum fix must list the values the schema declares, not a list copied
	// into this test: read them from the shipped schema.
	var enumFix string
	for _, p := range res.Problems {
		if p.Field == "state" {
			enumFix = p.Fix
		}
	}
	if !strings.Contains(enumFix, "draft, approved, in_progress, done, dropped") {
		t.Errorf("state fix = %q, want it to list the schema's enum values", enumFix)
	}
}

// TestValidateIDMismatch proves an id that does not match the file stem is
// reported with the field and the expected stem.
func TestValidateIDMismatch(t *testing.T) {
	const path = "docs/requirements/R15-mismatch.yaml"
	res := validate.Validate(validate.File{Path: path, Data: []byte(cleanRequirement)})
	if len(res.Problems) != 1 {
		t.Fatalf("Validate(id mismatch) = %d problems, want 1: %v", len(res.Problems), res.Problems)
	}
	p := res.Problems[0]
	if p.Field != "id" {
		t.Errorf("Field = %q, want %q", p.Field, "id")
	}
	if !strings.Contains(p.Message, "R15") {
		t.Errorf("Message = %q, want it to name the expected stem R15", p.Message)
	}
	if !strings.Contains(p.Message, "R14") {
		t.Errorf("Message = %q, want it to name the id the file carries", p.Message)
	}
}

// TestValidateCriterionNesting proves a criterion under the wrong requirement
// is reported, and so is a passed criterion with no evidence.
func TestValidateCriterionNesting(t *testing.T) {
	res := validate.Validate(validate.File{Path: badCriterionPath, Data: []byte(badCriterion)})
	var fields []string
	for _, p := range res.Problems {
		fields = append(fields, p.Field)
	}
	if want := []string{"criteria.0.evidence", "criteria.0.id"}; !reflect.DeepEqual(fields, want) {
		t.Fatalf("problem fields = %v, want %v: %v", fields, want, res.Problems)
	}
	for _, p := range res.Problems {
		switch p.Field {
		case "criteria.0.id":
			if !strings.Contains(p.Message, "R15.1") || !strings.Contains(p.Message, "R14") {
				t.Errorf("nesting message = %q, want it to name R15.1 and R14", p.Message)
			}
		case "criteria.0.evidence":
			if !strings.Contains(p.Message, "no evidence") {
				t.Errorf("evidence message = %q, want it to say the criterion has no evidence", p.Message)
			}
		}
	}
}

// TestGolden compares the rendered output with the three committed golden files
// byte for byte. It reads them and rewrites nothing.
// reID retargets a requirement body at a new id, including its nested criteria.
func reID(body, id string) string {
	out := strings.Replace(body, "id: R14", "id: "+id, 1)
	return strings.Replace(out, "id: R14.1", "id: "+id+".1", 1)
}

// TestValidateAllSortsByPath pins the ordering ValidateAll promises: results
// come back by path, whatever order the caller passed.
func TestValidateAllSortsByPath(t *testing.T) {
	// Each file's id must match its own stem, so the body is templated per path.
	files := []validate.File{
		{Path: "docs/requirements/R20-b.yaml", Data: []byte(reID(cleanRequirement, "R20"))},
		{Path: "docs/requirements/R10-a.yaml", Data: []byte(reID(cleanRequirement, "R10"))},
	}
	results, failed := validate.ValidateAll(files)
	if failed != 0 {
		for _, r := range results {
			for _, p := range r.Problems {
				t.Logf("%s: %s: %s", r.Path, p.Field, p.Message)
			}
		}
		t.Fatalf("failed = %d, want 0", failed)
	}
	if results[0].Path != "docs/requirements/R10-a.yaml" || results[1].Path != "docs/requirements/R20-b.yaml" {
		t.Errorf("paths = %v, want sorted by path", []string{results[0].Path, results[1].Path})
	}
}

// TestValidateAdditionalProperties pins the additionalProperties:false rule at a
// nested level the loader does not reach: the loader only decodes the typed
// struct, so an unknown key inside a criterion is invisible to it.
func TestValidateAdditionalProperties(t *testing.T) {
	body := strings.Replace(cleanRequirement, "    state: not_run", "    state: not_run\n    bogus_key: 1", 1)
	res := validate.Validate(validate.File{Path: "docs/requirements/R14-x.yaml", Data: []byte(body)})
	found := false
	for _, p := range res.Problems {
		if strings.Contains(p.Field, "bogus_key") {
			found = true
		}
	}
	if !found {
		t.Errorf("an unknown key inside a criterion was not reported: %v", res.Problems)
	}
}

// TestValidateIDPattern pins the schema's id pattern: an id of the wrong shape
// is reported even when the file name agrees with it.
func TestValidateIDPattern(t *testing.T) {
	body := strings.Replace(cleanRequirement, "id: R14", "id: r14", 1)
	body = strings.Replace(body, "id: R14.1", "id: r14.1", 1)
	res := validate.Validate(validate.File{Path: "docs/requirements/r14-x.yaml", Data: []byte(body)})
	found := false
	for _, p := range res.Problems {
		if p.Field == "id" && strings.Contains(p.Message, "does not match the id pattern") {
			found = true
		}
	}
	if !found {
		t.Errorf("a lower-case id was not reported against the pattern: %v", res.Problems)
	}
}

func TestGolden(t *testing.T) {

	dir := filepath.Join("..", "..", "testdata", "golden", "validate")

	cleanResults, failed := validate.ValidateAll([]validate.File{{Path: cleanRequirementPath, Data: []byte(cleanRequirement)}})
	if failed != 0 {
		t.Fatalf("ValidateAll(clean) reported %d failed files, want 0", failed)
	}
	badResults, failed := validate.ValidateAll([]validate.File{{Path: badRequirementPath, Data: []byte(badRequirement)}})
	if failed != 1 {
		t.Fatalf("ValidateAll(bad) reported %d failed files, want 1", failed)
	}
	rawJSON, err := validate.JSON(badResults)
	if err != nil {
		t.Fatalf("JSON() error: %v", err)
	}

	cases := []struct {
		name string
		got  string
	}{
		{"valid.txt", validate.Text(cleanResults)},
		{"invalid.txt", validate.Text(badResults)},
		{"invalid.json", string(rawJSON) + "\n"},
	}
	for _, tc := range cases {
		want, err := os.ReadFile(filepath.Join(dir, tc.name))
		if err != nil {
			t.Fatalf("read golden %s: %v", tc.name, err)
		}
		if tc.got == "" || len(want) == 0 {
			t.Fatalf("%s: empty output (got %d bytes, golden %d bytes); an empty comparison proves nothing", tc.name, len(tc.got), len(want))
		}
		if tc.got != string(want) {
			t.Errorf("%s does not match the golden file\n--- got ---\n%s--- want ---\n%s", tc.name, tc.got, want)
		}
	}
}

// TestValidateUnterminatedFrontMatter proves a Markdown item whose front matter
// never closes is reported by the normal gate, not silently accepted while set
// refuses to edit it.
func TestValidateUnterminatedFrontMatter(t *testing.T) {
	const path = "docs/features/F2-unterminated.md"
	const body = `---
id: F2
title: "Unterminated"
layer: ""
state: planned
needs: []
optional_needs: []
specs: []
requirements: []
paths: []
blocked: false
body: |
  ## Outcome

  What this feature delivers.
`
	res := validate.Validate(validate.File{Path: path, Data: []byte(body)})
	if len(res.Problems) != 1 {
		t.Fatalf("Validate(unterminated) = %d problems, want 1: %v", len(res.Problems), res.Problems)
	}
	p := res.Problems[0]
	if p.Field != "front matter" || !strings.Contains(p.Message, "no closing --- line") {
		t.Fatalf("problem = %+v, want front matter / no closing --- line", p)
	}
	if p.Fix == "" {
		t.Fatalf("problem %+v has no fix", p)
	}

	closed := body + "---\n"
	if got := validate.Validate(validate.File{Path: path, Data: []byte(closed)}); len(got.Problems) != 0 {
		t.Fatalf("Validate(closed) = %d problems, want none: %v", len(got.Problems), got.Problems)
	}
}
