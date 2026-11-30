package output

import (
	"testing"

	"github.com/algoboy-kevin/go-david/internal/workspace"
)

func TestAnnotationsEscaping(t *testing.T) {
	findings := []workspace.Finding{{
		Code: "criterion_edited_to_pass", Severity: workspace.SevError,
		Ref: "R14.1", Message: "100% done\nnext\rline",
	}}
	want := "::error::100%25 done%0Anext%0Dline\n"
	if got := Annotations(findings); got != want {
		t.Fatalf("Annotations = %q, want %q", got, want)
	}
}

func TestAnnotationsWithFile(t *testing.T) {
	findings := []workspace.Finding{{
		Code: "criterion_edited_to_pass", Severity: workspace.SevError,
		Ref: "R14.1", File: "docs/requirements/R14-a.yaml",
		Message: "criterion R14.1 state changed from not_run to passed",
	}}
	want := "::error file=docs/requirements/R14-a.yaml,line=1::criterion R14.1 state changed from not_run to passed\n"
	if got := Annotations(findings); got != want {
		t.Fatalf("Annotations = %q, want %q", got, want)
	}
}

func TestAnnotationsWithoutFile(t *testing.T) {
	findings := []workspace.Finding{{
		Code: "missing_section", Severity: workspace.SevWarning, Field: "Decision",
		Message: `body has no "Decision" section`,
	}}
	want := "::warning::body has no \"Decision\" section\n"
	if got := Annotations(findings); got != want {
		t.Fatalf("Annotations = %q, want %q", got, want)
	}
}

func TestAnnotationsSeverityAndOrder(t *testing.T) {
	findings := []workspace.Finding{
		{Severity: workspace.SevError, Message: "first"},
		{Severity: workspace.SevWarning, Message: "second"},
	}
	want := "::error::first\n::warning::second\n"
	if got := Annotations(findings); got != want {
		t.Fatalf("Annotations = %q, want %q", got, want)
	}
	if got := Annotations(nil); got != "" {
		t.Fatalf("Annotations(nil) = %q, want empty", got)
	}
}
