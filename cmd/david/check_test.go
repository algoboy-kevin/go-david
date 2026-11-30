package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const checkRequirementYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features:
  - F8
needs: []
blocked: false
criteria:
  - id: R14.1
    text: The client reconnects within five seconds.
    state: not_run
    evidence_level: none
body: Free prose.
`

const checkDuplicateYAML = `id: R14
title: Reconnect on feed drop, copy
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features:
  - F8
needs: []
blocked: false
criteria: []
body: Free prose.
`

const checkFeatureMD = `---
id: F8
title: Feed reconnect
layer: core
state: planned
needs: []
optional_needs: []
specs: [S4]
requirements: [R14]
paths: []
blocked: false
---
Body.
`

const checkSpecMD = `---
id: S4
title: Reconnect contract
summary: Backoff contract.
state: draft
requirements: [R14]
needs: []
paths: []
blocked: false
---
Body.
`

const checkDocMD = `---
id: DOC5
title: Feed incident report
kind: design
summary: Report.
state: current
links: [R14]
---
Body.
`

// newCheckWorkspace is a clean, fully resolved workspace: every link points
// at an existing item of the right kind and no item needs itself.
func newCheckWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-reconnect.md"), checkFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), checkSpecMD)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-report.md"), checkDocMD)
	return dir
}

func checkGoldenDir(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// Resolve from the source file, not the cwd: the tests t.Chdir into their
	// throwaway workspaces before reading a golden.
	return filepath.Join(filepath.Dir(source), "..", "..", "testdata", "golden", "check")
}

func readCheckGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(checkGoldenDir(t), name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// runCheckCommand uses the dispatcher once the parent registers `check` in
// cli.go. This worktree may not edit cli.go, so until that registration lands
// it calls runCheck directly — the same function runCheckExit delegates to.
func runCheckCommand(t *testing.T, args []string, stdout, stderr io.Writer) int {
	t.Helper()
	for _, v := range verbs() {
		if v.Name == "check" {
			return run(append([]string{"check"}, args...), stdout, stderr)
		}
	}
	return runCheck(args, stdout, stderr)
}

func TestRunCheckClean(t *testing.T) {
	t.Chdir(newCheckWorkspace(t))
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitOK {
		t.Fatalf("clean check = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
	if want := readCheckGolden(t, "clean.txt"); out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
}

func TestRunCheckFindings(t *testing.T) {
	tests := []struct {
		name   string
		build  func(*testing.T) string
		golden string
	}{
		{
			name: "duplicate",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-b.yaml"), checkDuplicateYAML)
				return dir
			},
			golden: "duplicate.txt",
		},
		{
			name: "unresolved",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"),
					strings.Replace(checkRequirementYAML, "  - F8\n", "  - F9\n", 1))
				return dir
			},
			golden: "unresolved.txt",
		},
		{
			name: "cycle",
			build: func(t *testing.T) string {
				dir := newTestWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "docs", "features", "F1.md"),
					"---\nid: F1\ntitle: First\nstate: planned\nneeds: [F2]\n---\nBody.\n")
				writeTestFile(t, filepath.Join(dir, "docs", "features", "F2.md"),
					"---\nid: F2\ntitle: Second\nstate: planned\nneeds: [F1]\n---\nBody.\n")
				return dir
			},
			golden: "cycle.txt",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.build(t))
			var out, errb bytes.Buffer
			if code := runCheckCommand(t, nil, &out, &errb); code != exitFindings {
				t.Fatalf("%s check = %d, want %d (stdout %q stderr %q)", tc.name, code, exitFindings, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("%s stderr = %q, want empty", tc.name, errb.String())
			}
			if want := readCheckGolden(t, tc.golden); out.String() != want {
				t.Errorf("%s stdout:\n got %q\nwant %q", tc.name, out.String(), want)
			}
		})
	}
}

func TestRunCheckJSON(t *testing.T) {
	tests := []struct {
		name   string
		build  func(*testing.T) string
		golden string
	}{
		{"clean", newCheckWorkspace, "json-clean.txt"},
		{
			name: "duplicate",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-b.yaml"), checkDuplicateYAML)
				return dir
			},
			golden: "json-duplicate.txt",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.build(t))
			var out, errb bytes.Buffer
			if code := runCheckCommand(t, []string{"--json"}, &out, &errb); code != (map[bool]int{true: exitFindings, false: exitOK})[tc.name == "duplicate"] {
				t.Fatalf("%s --json = %d (stdout %q stderr %q)", tc.name, code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("%s --json stderr = %q, want empty", tc.name, errb.String())
			}
			if want := readCheckGolden(t, tc.golden); out.String() != want {
				t.Errorf("%s --json stdout:\n got %q\nwant %q", tc.name, out.String(), want)
			}
		})
	}
}

// TestStrictWithOnlyWarning pins the strict branch. GD-11's three finders all
// emit errors, so the warning is supplied at the pure renderer/exit boundary;
// the goldens still render the exact public text and JSON shapes.
func TestStrictWithOnlyWarning(t *testing.T) {
	warning := workspace.Finding{
		Code: "orphan_doc", Severity: workspace.SevWarning, Ref: "DOC7",
		File: "docs/supporting/DOC7.md", Message: "current with no link",
		Fix: "add a link to a requirement or delete the document",
	}
	findings := []workspace.Finding{warning}
	if got := renderCheckText(findings); got != readCheckGolden(t, "warning.txt") {
		t.Errorf("warning text = %q, want %q", got, readCheckGolden(t, "warning.txt"))
	}
	b, err := renderCheckJSON(findings, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := readCheckGolden(t, "json-warning.txt"); string(b)+"\n" != want {
		t.Errorf("warning JSON = %q, want %q", b, want)
	}
	if got := checkExitCode(0, 1, false); got != exitOK {
		t.Errorf("one warning without --strict = %d, want %d", got, exitOK)
	}
	if got := checkExitCode(0, 1, true); got != exitFindings {
		t.Errorf("one warning with --strict = %d, want %d", got, exitFindings)
	}
	if got := checkExitCode(1, 0, false); got != exitFindings {
		t.Errorf("one error = %d, want %d", got, exitFindings)
	}
}

func TestRunCheckStrictEndToEnd(t *testing.T) {
	t.Chdir(newCheckWorkspace(t))
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, []string{"--strict"}, &out, &errb); code != exitOK {
		t.Fatalf("clean --strict = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if errb.Len() != 0 || out.String() != readCheckGolden(t, "clean.txt") {
		t.Errorf("clean --strict changed output: stdout %q stderr %q", out.String(), errb.String())
	}
}

func TestRunCheckExitCodes(t *testing.T) {
	clean := newCheckWorkspace(t)
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"--help"}, exitOK},
		{"bad flag", []string{"--nope"}, exitUsage},
		{"positional", []string{"R14"}, exitUsage},
		{"later-card flag", []string{"--diff", "HEAD"}, exitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(clean)
			var out, errb bytes.Buffer
			if got := runCheckCommand(t, tc.args, &out, &errb); got != tc.want {
				t.Errorf("check %v = %d, want %d (stdout %q stderr %q)", tc.args, got, tc.want, out.String(), errb.String())
			}
		})
	}
}

// TestRunCheckCannotRun pins exit 2: outside a workspace stdout stays empty
// and the diagnostic goes to stderr.
func TestRunCheckCannotRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitUsage {
		t.Fatalf("check without a workspace = %d, want %d", code, exitUsage)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("no-workspace channels: stdout %q stderr %q", out.String(), errb.String())
	}
}

func TestRunCheckLoaderProblem(t *testing.T) {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F9-broken.md"),
		"---\nid: F9\ntitle: Broken\nstate: planned\nnot_a_field: 1\n---\nBody.\n")
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitFindings {
		t.Fatalf("check with a malformed sibling = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "F9-broken.md") {
		t.Errorf("stderr does not name the malformed file: %q", errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a loader finding", out.String())
	}
}

func TestItemFiles(t *testing.T) {
	files := itemFiles([]string{
		".david/config.yaml",
		"docs/PRD.md",
		"docs/requirements/R14-a.yaml",
		"docs/features/F8.md",
		"docs/reviews/REV3-scope.md",
	})
	want := map[string][]string{
		"R14":  {"docs/requirements/R14-a.yaml"},
		"F8":   {"docs/features/F8.md"},
		"REV3": {"docs/reviews/REV3-scope.md"},
	}
	if len(files) != len(want) {
		t.Fatalf("itemFiles = %v, want %v", files, want)
	}
	for id, path := range want {
		if strings.Join(files[id], ",") != strings.Join(path, ",") {
			t.Errorf("itemFiles[%q] = %q, want %q", id, files[id], path)
		}
	}
	if got := itemFiles([]string{"docs/requirements/R14-b.yaml", "docs/requirements/R14-a.yaml"}); len(got["R14"]) != 2 {
		t.Errorf("duplicate ID paths were collapsed: %v", got)
	}
}
