package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const showRequirementYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features: [F8]
needs: []
blocked: false
criteria:
  - id: R14.1
    text: Reconnects within five seconds.
    state: not_run
    evidence_level: none
  - id: R14.2
    text: Emits one event.
    state: passed
    evidence_level: unit
  - id: R14.3
    text: Logs the reason.
    state: waived
    evidence_level: none
body: |
  Short intro.

  ## Summary

  The client reconnects.

  ## Design

  Use a backoff timer:

  ` + "```sh" + `
  # Not a heading
  echo hi
  ` + "```" + `

  ~~~
  # Also not a heading
  ~~~

  Keep it bounded.

  ## Risks

  None known.
`

const showFeatureMD = `---
id: F8
title: Feed reconnect
layer: core
state: planned
---
## Feed

Body line.
`

const showDocumentMD = `---
id: DOC5
title: Feed incident report
kind: design
state: current
summary: What broke and why.
links: [R14, F8]
---
# Incident

A long body for truncation.
`

// newShowWorkspace builds a small workspace with all five referenceable kinds.
func newShowWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), showRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-feed.md"), showFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-incident.md"), showDocumentMD)
	return dir
}

func readShowGolden(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestRunShowGoldens compares the verb's stdout with the golden files. runShow
// is the function the parent registers with the dispatcher.
func TestRunShowGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "show"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(newShowWorkspace(t))
	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "detail-short.txt", args: []string{"F8"}, code: exitOK},
		{name: "detail-3-criteria.txt", args: []string{"R14"}, code: exitOK},
		{name: "body.txt", args: []string{"F8", "--body"}, code: exitOK},
		{name: "section.txt", args: []string{"R14", "--section", "Summary"}, code: exitOK},
		{name: "section-fence.txt", args: []string{"R14", "--section", "Design"}, code: exitOK},
		{name: "truncate.txt", args: []string{"DOC5", "--body", "--max-chars", "20"}, code: exitOK},
		{name: "section-truncate.txt", args: []string{"R14", "--section", "Design", "--max-chars", "30"}, code: exitOK},
		{name: "json.txt", args: []string{"R14", "--json"}, code: exitOK},
		{name: "missing-ref.txt", args: []string{"R99"}, code: exitFindings},
		{name: "json-error.txt", args: []string{"R99", "--json"}, code: exitFindings},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := runShow(tt.args, &out, &errb)
			if code != tt.code {
				t.Fatalf("show %v = %d, want %d (stdout %q stderr %q)", tt.args, code, tt.code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readShowGolden(t, goldenDir, tt.name)
			if got := out.String(); got != want {
				t.Errorf("show %v stdout:\n got %q\nwant %q", tt.args, got, want)
			}
		})
	}
}

// TestRunShowExitCodes pins 0/1/2 and the refusal channel through runShow.
func TestRunShowExitCodes(t *testing.T) {
	dir := newShowWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), "---\nid: S4\ntitle: Reconnect contract\nstate: approved\n---\n# Spec\n")
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV3-scope.md"), "---\nid: REV3\ntitle: Scope change\nstate: pending\n---\n# Review\n")
	t.Chdir(dir)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "success", args: []string{"R14"}, want: exitOK},
		{name: "spec", args: []string{"S4"}, want: exitOK},
		{name: "review", args: []string{"REV3"}, want: exitOK},
		{name: "criterion", args: []string{"R14.2"}, want: exitOK},
		{name: "missing ref", args: []string{"R99"}, want: exitFindings},
		{name: "bad flag", args: []string{"R14", "--nope"}, want: exitUsage},
		{name: "negative bound", args: []string{"R14", "--max-chars", "-1"}, want: exitUsage},
		{name: "no ref", args: nil, want: exitUsage},
		{name: "two refs", args: []string{"R14", "F8"}, want: exitUsage},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := runShow(tt.args, &out, &errb); got != tt.want {
				t.Errorf("show %v = %d, want %d (stdout %q stderr %q)", tt.args, got, tt.want, out.String(), errb.String())
			}
		})
	}

	// No workspace is exit 2, and the diagnostic goes to stderr.
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(empty)
	var out, errb bytes.Buffer
	if got := runShow([]string{"R14"}, &out, &errb); got != exitUsage {
		t.Errorf("show without a workspace = %d, want %d", got, exitUsage)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("no-workspace channels: stdout %q stderr %q", out.String(), errb.String())
	}
}
