package gates

import (
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
)

// The gate grammar is invented (A7 fixes no spelling), so it is pinned here:
// "<kind>-<state>" with a long or single-letter kind, plus the strict preset.
// A typo must never silently switch a configured gate off.
func TestParseGatesGrammar(t *testing.T) {
	tests := []struct {
		name    string
		in      []string
		want    []Gate
		unknown []string
	}{
		{name: "explicit long kind", in: []string{"spec-approved"},
			want: []Gate{{Name: "spec-approved", Kind: model.KindSpec, State: "approved"}}},
		{name: "single-letter kind", in: []string{"F-in_progress"},
			want: []Gate{{Name: "F-in_progress", Kind: model.KindFeature, State: "in_progress"}}},
		{name: "strict expands to the PRD examples", in: []string{"strict"},
			want: []Gate{
				{Name: "spec-approved", Kind: model.KindSpec, State: "approved"},
				{Name: "feature-in_progress", Kind: model.KindFeature, State: "in_progress"},
			}},
		{name: "duplicates collapse", in: []string{"spec-approved", "S-approved"},
			want: []Gate{{Name: "spec-approved", Kind: model.KindSpec, State: "approved"}}},
		{name: "blank entries are ignored", in: []string{"  ", "spec-approved"},
			want: []Gate{{Name: "spec-approved", Kind: model.KindSpec, State: "approved"}}},
		{name: "typo is kept as unknown", in: []string{"spec-done"}, unknown: []string{"spec-done"}},
		{name: "no separator is unknown", in: []string{"approved"}, unknown: []string{"approved"}},
		{name: "unknown kind is unknown", in: []string{"widget-approved"}, unknown: []string{"widget-approved"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseGates(tt.in)
			var known []Gate
			var unknown []string
			for _, g := range got {
				if g.Kind == "" {
					unknown = append(unknown, g.Name)
					continue
				}
				known = append(known, g)
			}
			if len(known) != len(tt.want) {
				t.Fatalf("gates = %+v, want %+v", got, tt.want)
			}
			for i := range known {
				if known[i] != tt.want[i] {
					t.Errorf("gate %d = %+v, want %+v", i, known[i], tt.want[i])
				}
			}
			if strings.Join(unknown, ",") != strings.Join(tt.unknown, ",") {
				t.Errorf("unknown = %v, want %v", unknown, tt.unknown)
			}
		})
	}
}

// A gated item needs an APPROVED review behind its `approval:` ref. The ref is
// authoritative: a review that merely names the item elsewhere does not approve
// it, and a pending review behind the ref is not enough.
func TestCheckApprovalNeedsAnApprovedReview(t *testing.T) {
	approved := model.ReviewItem{ID: "REV1", State: model.RevApproved}
	pending := model.ReviewItem{ID: "REV2", State: model.RevPending}

	tests := []struct {
		name   string
		cfg    model.Config
		items  output.Items
		want   int
		detail string
	}{
		{
			name:  "no configured gate",
			cfg:   model.Config{},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved}}},
			want:  0,
		},
		{
			name:  "item not in the gated state",
			cfg:   model.Config{ApprovalGates: []string{"spec-approved"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecDraft}}},
			want:  0,
		},
		{
			name:  "gated with no approval ref",
			cfg:   model.Config{ApprovalGates: []string{"spec-approved"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved}}},
			want:  1, detail: "approval is empty",
		},
		{
			name:  "approval ref names a pending review",
			cfg:   model.Config{ApprovalGates: []string{"spec-approved"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved, Approval: "REV2"}}, Reviews: []model.ReviewItem{pending}},
			want:  1, detail: "REV2 is pending",
		},
		{
			name:  "approval ref names a review that does not exist",
			cfg:   model.Config{ApprovalGates: []string{"spec-approved"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved, Approval: "REV9"}}},
			want:  1, detail: "no review REV9",
		},
		{
			name:  "approval ref names an approved review",
			cfg:   model.Config{ApprovalGates: []string{"spec-approved"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved, Approval: "REV1"}}, Reviews: []model.ReviewItem{approved}},
			want:  0,
		},
		{
			name: "strict covers the feature transition",
			cfg:  model.Config{ApprovalGates: []string{"strict"}},
			items: output.Items{
				Features: []model.Feature{{ID: "F8", State: model.FeatInProgress}},
				Specs:    []model.Spec{{ID: "S4", State: model.SpecApproved, Approval: "REV1"}},
				Reviews:  []model.ReviewItem{approved},
			},
			want: 1, detail: "F8",
		},
		{
			name:  "a typo in the config is an error, not a silent pass",
			cfg:   model.Config{ApprovalGates: []string{"spec-done"}},
			items: output.Items{Specs: []model.Spec{{ID: "S4", State: model.SpecApproved, Approval: "REV1"}}, Reviews: []model.ReviewItem{approved}},
			want:  1, detail: "names no known transition",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckApproval(tt.items, tt.cfg)
			if len(got) != tt.want {
				t.Fatalf("findings = %v, want %d", got, tt.want)
			}
			for _, f := range got {
				if f.Code != "approval_gate_unmet" {
					t.Errorf("code = %q, want approval_gate_unmet", f.Code)
				}
				if f.Severity != "error" {
					t.Errorf("severity = %q, want error", f.Severity)
				}
				if tt.detail != "" && !strings.Contains(f.Message+" "+f.Ref, tt.detail) {
					t.Errorf("finding = %+v, want %q", f, tt.detail)
				}
				if f.Fix == "" {
					t.Errorf("finding %+v has no fix", f)
				}
			}
		})
	}
}
