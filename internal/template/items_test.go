package template_test

import (
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/template"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

func TestRenderValidatesForEveryKind(t *testing.T) {
	tests := []struct {
		kind     string
		id       string
		path     string
		out      any
		sections []string
	}{
		{"R", "R1", "docs/requirements/R1-reconnect.yaml", &model.Requirement{},
			[]string{"Statement", "Rationale", "Acceptance"}},
		{"F", "F1", "docs/features/F1-reconnect.md", &model.Feature{},
			[]string{"Outcome", "Boundary"}},
		{"S", "S1", "docs/specs/S1-reconnect.md", &model.Spec{},
			[]string{"Contract", "Verification"}},
		{"REV", "REV1", "docs/reviews/REV1-reconnect.md", &model.ReviewItem{},
			[]string{"Question", "Options", "Recommendation"}},
		{"DOC", "DOC1", "docs/supporting/DOC1-reconnect.md", &model.Document{},
			[]string{"Summary", "Body"}},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			tmpl, ok := template.For(tc.kind)
			if !ok {
				t.Fatalf("For(%q) not found", tc.kind)
			}
			if tmpl.Kind != tc.kind || tmpl.State == "" || tmpl.Dir == "" || tmpl.Ext == "" {
				t.Errorf("For(%q) = %+v, want a complete template", tc.kind, tmpl)
			}
			got := template.Render(tmpl, tc.id, "Reconnect on feed drop", "reconnect-on-feed-drop")
			if _, probs := yamlio.Load(got, tc.out); len(probs) > 0 {
				t.Errorf("yamlio.Load(%s) problems: %v", tc.kind, probs)
			}
			res := validate.Validate(validate.File{Path: tc.path, Data: got})
			if len(res.Problems) > 0 {
				t.Errorf("validate.Validate(%s) problems: %v", tc.kind, res.Problems)
			}
			for _, section := range tc.sections {
				if !strings.Contains(string(got), "## "+section) {
					t.Errorf("%s template lacks section %q:\n%s", tc.kind, section, got)
				}
			}
			if missing := template.MissingSections(tc.kind, got, tc.sections); missing != nil {
				t.Errorf("MissingSections on a complete %s template = %v, want nil", tc.kind, missing)
			}
			broken := []byte(strings.Replace(string(got), "## "+tc.sections[0], "## Removed", 1))
			if missing := template.MissingSections(tc.kind, broken, tc.sections); len(missing) != 1 || missing[0] != tc.sections[0] {
				t.Errorf("MissingSections with %s's first section removed = %v, want [%s]", tc.kind, missing, tc.sections[0])
			}
		})
	}
}

func TestForUnknownKind(t *testing.T) {
	for _, kind := range []string{"", "X", "untitled", "prd"} {
		if _, ok := template.For(kind); ok {
			t.Errorf("For(%q) succeeded, want false", kind)
		}
	}
}

func TestMissingSectionsEmptyRequired(t *testing.T) {
	if got := template.MissingSections("R", []byte("nothing here"), nil); got != nil {
		t.Errorf("MissingSections with no required sections = %v, want nil", got)
	}
}

func TestRenderSubstitutesAllPlaceholders(t *testing.T) {
	tmpl := template.Template{Body: "{{id}}|{{title}}|{{slug}}|{{date}}"}
	got := string(template.Render(tmpl, "R1", `A "quoted" title`, "a-slug"))
	want := `R1|A \"quoted\" title|a-slug|`
	if got != want {
		t.Errorf("Render = %q, want %q", got, want)
	}
}
