package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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

// configWithRequiredSections adds a config-driven section requirement to the
// clean workspace: the F8 body has no "## Decision" heading. The flow form is
// used because workspace.Find's flat config parser only reads a one-level map;
// yamlio.Load decodes the same key into model.Config.RequiredSections.
const configWithRequiredSections = fullConfigYAML + `required_sections: {F: ["## Decision"]}
`

const checkApprovedNoRationaleYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: ""
priority: must
phase: v0.2
state: approved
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

const checkDoneNotRunYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: done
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

// newCheckWorkspace is a clean, fully resolved workspace: every link points
// at an existing item of the right kind and no item needs itself.
func newCheckWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	// A11's missing warning fires on an absent configured file: give existing
	// check fixtures a current block so their goldens stay byte-identical.
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-reconnect.md"), checkFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), checkSpecMD)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-report.md"), checkDocMD)
	return dir
}

func newStateGateWorkspace(t *testing.T) string {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkApprovedNoRationaleYAML)
	return dir
}

func newDoneNotRunWorkspace(t *testing.T) string {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkDoneNotRunYAML)
	return dir
}

func newMissingSectionWorkspace(t *testing.T) string {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), configWithRequiredSections)
	return dir
}

func newNewCodeWorkspace(t *testing.T) string {
	dir := newStateGateWorkspace(t)
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), configWithRequiredSections)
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
	return run(append([]string{"check"}, args...), stdout, stderr)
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
			name: "state gate",
			build: func(t *testing.T) string {
				return newStateGateWorkspace(t)
			},
			golden: "state-gate.txt",
		},
		{
			name: "state gate done with not_run criterion",
			build: func(t *testing.T) string {
				return newDoneNotRunWorkspace(t)
			},
			golden: "state-gate-done.txt",
		},
		{
			name: "cycle",
			build: func(t *testing.T) string {
				dir := newTestWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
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

// TestStrictWithOnlyWarning pins the strict branch with a REAL finder warning:
// a config-driven missing_section, not a synthetic Finding. The goldens still
// render the exact public text and JSON shapes.
func TestStrictWithOnlyWarning(t *testing.T) {
	t.Chdir(newMissingSectionWorkspace(t))
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitOK {
		t.Fatalf("one warning without --strict = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
	if got := out.String(); got != readCheckGolden(t, "warning.txt") {
		t.Errorf("warning text = %q, want %q", got, readCheckGolden(t, "warning.txt"))
	}
	var jsonOut, jsonErr bytes.Buffer
	if code := runCheckCommand(t, []string{"--json"}, &jsonOut, &jsonErr); code != exitOK {
		t.Fatalf("one warning --json = %d, want %d (stdout %q stderr %q)", code, exitOK, jsonOut.String(), jsonErr.String())
	}
	if got := jsonOut.String(); got != readCheckGolden(t, "json-warning.txt") {
		t.Errorf("warning JSON = %q, want %q", got, readCheckGolden(t, "json-warning.txt"))
	}
	var strictOut, strictErr bytes.Buffer
	if code := runCheckCommand(t, []string{"--strict"}, &strictOut, &strictErr); code != exitFindings {
		t.Fatalf("one warning with --strict = %d, want %d (stdout %q stderr %q)", code, exitFindings, strictOut.String(), strictErr.String())
	}
	if strictOut.String() != out.String() {
		t.Errorf("--strict changed stdout: %q, want %q", strictOut.String(), out.String())
	}
	// The same decision at the pure exit boundary.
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

func TestRunCheckJSONNewCodes(t *testing.T) {
	t.Chdir(newNewCodeWorkspace(t))
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, []string{"--json"}, &out, &errb); code != exitFindings {
		t.Fatalf("--json with a gate error = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
	if want := readCheckGolden(t, "json-new-codes.txt"); out.String() != want {
		t.Errorf("--json stdout:\n got %q\nwant %q", out.String(), want)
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
		// --diff is real now (GD-14): this fixture has a bare .git directory and
		// no commits, so merge-base cannot resolve HEAD and the verb refuses to
		// run. A ref that exists is covered in check_diff_test.go.
		{"diff without history", []string{"--diff", "HEAD"}, exitUsage},
		{"bad format", []string{"--format", "nope"}, exitUsage},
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

// TestMissingSectionCoversEveryKind pins the wiring for all five kinds: the
// rule is one template call, but each verb loop is separate, and a golden built
// from a feature alone let a dropped requirement loop stay green.
func TestMissingSectionCoversEveryKind(t *testing.T) {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), fullConfigYAML+
		"required_sections: {R: [\"## Absent\"], F: [\"## Absent\"], S: [\"## Absent\"], REV: [\"## Absent\"], DOC: [\"## Absent\"]}\n")
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitOK {
		t.Fatalf("warnings only = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	for _, ref := range []string{"R14", "F8", "S4", "DOC5"} {
		want := "warning  missing_section  " + ref
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout is missing %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "error  missing_section") {
		t.Errorf("a missing section was reported as an error:\n%s", out.String())
	}
}

// A config that exists but breaks an invariant must be reported as a config
// problem with its own fix, not as "run david init" over a config the repo
// already has. Pinned because the yaml decoder is now the only config reader in
// check, so this branch is the first thing a user with a typo hits.
func TestRunCheckReportsConfigProblemNotInitHint(t *testing.T) {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"),
		"schema_version: 1\ndocs_root: docs\ndocs_rot: docs\n")
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitUsage {
		t.Fatalf("exit = %d, want %d (stdout %q stderr %q)", code, exitUsage, out.String(), errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", out.String())
	}
	got := errb.String()
	if !strings.Contains(got, "docs_rot") || !strings.Contains(got, "not found in type model.Config") {
		t.Errorf("stderr = %q, want the unknown key named", got)
	}
	if !strings.Contains(got, "fix: correct .david/config.yaml") {
		t.Errorf("stderr = %q, want the config fix line", got)
	}
	if strings.Contains(got, "run david init") {
		t.Errorf("stderr = %q, must not tell the reader to re-init", got)
	}
}

// lint and verify are the historical spellings of check (PRD D5). They are
// cobra aliases, so the only thing to pin is that the front door resolves them
// to check and the output is byte-identical — a second command would be a
// second implementation.
func TestAliasesResolveToCheck(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	t.Chdir(dir)

	runIt := func(args ...string) (int, string, string) {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}

	wantCode, wantOut, wantErr := runIt("check")
	for _, alias := range []string{"lint", "verify"} {
		code, out, errOut := runIt(alias)
		if code != wantCode || out != wantOut || errOut != wantErr {
			t.Errorf("%s = (%d, %q, %q), want check's (%d, %q, %q)", alias, code, out, errOut, wantCode, wantOut, wantErr)
		}
	}
	if _, out, _ := runIt("lint", "--help"); !strings.Contains(out, "check") {
		t.Errorf("lint --help does not describe check: %q", out)
	}
}
