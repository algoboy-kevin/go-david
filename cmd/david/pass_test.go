package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/output"
)

const passRequirementYAML = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.2
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R14.1
    text: The client reconnects within five seconds.
    state: not_run
    evidence_level: none
  - id: R14.2
    text: Emits one event per reconnect.
    state: not_run
    evidence_level: none
body: Free prose.
`

// passProofLine is what lives at internal/x_test.go:42 in the fixture. The
// evidence the verb accepts is this exact line, trimmed.
const passProofLine = "if got != want {"

// passProofFile has passProofLine on line 42, so the fixture exercises a line
// number, not just the first line of a file.
func passProofFile() string {
	var b strings.Builder
	b.WriteString("package internal\n\n")
	for i := 3; i < 42; i++ {
		fmt.Fprintf(&b, "// line %d\n", i)
	}
	b.WriteString(passProofLine + "\n")
	b.WriteString("\treturn\n}\n")
	return b.String()
}

// newPassWorkspace is a scratch repository whose R14 has two criteria and
// whose proof file has the cited line at 42. AGENTS.md carries the current
// block so `david check` has no unrelated findings.
func newPassWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), passRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "internal", "x_test.go"), passProofFile())
	return dir
}

func passRequirementPath(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml")
}

// passArgs is the acceptance invocation from the card.
func passArgs(ref string) []string {
	return []string{"pass", ref, "--evidence", passProofLine, "--path", "internal/x_test.go:42"}
}

// TestRunPassWritesCriterionAndCheckIsClean is GD-55's acceptance: the verb
// writes the three keys in the canonical form and the workspace then checks
// clean.
func TestRunPassWritesCriterionAndCheckIsClean(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := run(passArgs("R14.1"), &out, &errb); code != exitOK {
		t.Fatalf("pass R14.1 = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
	if !strings.Contains(out.String(), "R14.1  state  not_run -> passed") {
		t.Errorf("stdout = %q, want the state change", out.String())
	}

	got, err := os.ReadFile(passRequirementPath(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	// Byte-exact: the three keys changed; every other byte is the fixture's.
	want := strings.Replace(passRequirementYAML,
		"    state: not_run\n    evidence_level: none\n  - id: R14.2",
		"    state: passed\n    evidence: '\"if got != want {\" -- internal/x_test.go:42'\n    evidence_level: unit\n  - id: R14.2", 1)
	if string(got) != want {
		t.Errorf("requirement file:\n got %q\nwant %q", got, want)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"check"}, &out, &errb); code != exitOK {
		t.Fatalf("check after pass = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if strings.Contains(out.String(), "error  ") {
		t.Errorf("check after pass reports an error:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "0 errors") {
		t.Errorf("check after pass = %q, want 0 errors", out.String())
	}
}

// TestRunPassWrongLineIsRefusedAndWritesNothing pins the evidence_unresolved
// refusal: exit 1, no byte of the workspace changes.
func TestRunPassWrongLineIsRefusedAndWritesNothing(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)
	before := setSnapshot(t, dir)

	var out, errb bytes.Buffer
	args := []string{"pass", "R14.1", "--evidence", "not the line", "--path", "internal/x_test.go:42"}
	if code := run(args, &out, &errb); code != exitFindings {
		t.Fatalf("pass with a wrong line = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a refusal", out.String())
	}
	if !strings.Contains(errb.String(), "evidence_unresolved") || !strings.Contains(errb.String(), "internal/x_test.go:42") {
		t.Errorf("stderr = %q, want evidence_unresolved naming the line", errb.String())
	}

	after := setSnapshot(t, dir)
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed after a refused pass", name)
		}
	}
	if len(after) != len(before) {
		t.Errorf("file count changed: before %d after %d", len(before), len(after))
	}
}

// TestRunPassDryRunLeavesTheFileByteIdentical: the preview names every change
// and writes nothing, in both forms.
func TestRunPassDryRunLeavesTheFileByteIdentical(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)
	before := setSnapshot(t, dir)

	var out, errb bytes.Buffer
	args := append(passArgs("R14.1"), "--dry-run")
	if code := run(args, &out, &errb); code != exitOK {
		t.Fatalf("pass --dry-run = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.Contains(out.String(), "dry run: docs/requirements/R14-reconnect.yaml not written") {
		t.Errorf("stdout = %q, want the dry-run line", out.String())
	}
	for _, field := range []string{"state", "evidence", "evidence_level"} {
		if !strings.Contains(out.String(), "  "+field+"  ") {
			t.Errorf("stdout = %q, missing the %s change", out.String(), field)
		}
	}

	// JSON plus dry-run preflights the same change and still writes nothing.
	out.Reset()
	errb.Reset()
	args = append(passArgs("R14.1"), "--json", "--dry-run")
	if code := run(args, &out, &errb); code != exitOK {
		t.Fatalf("pass --json --dry-run = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if _, _, err := output.DecodeEnvelope([]byte(out.String())); err != nil {
		t.Errorf("dry-run JSON is not one schema:1 envelope: %v", err)
	}

	after := setSnapshot(t, dir)
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed after --dry-run", name)
		}
	}
}

// TestRunPassJSON pins both envelopes: the change list on success and the A8
// finding on a refusal.
func TestRunPassJSON(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)

	var out, errb bytes.Buffer
	args := append(passArgs("R14.1"), "--json")
	if code := run(args, &out, &errb); code != exitOK {
		t.Fatalf("pass --json = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	h, fields, err := output.DecodeEnvelope([]byte(out.String()))
	if err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if h.Schema != 1 || h.Command != "pass" || !h.OK {
		t.Errorf("header = %+v, want schema 1, command pass, ok true", h)
	}
	var ref string
	if err := json.Unmarshal(fields["ref"], &ref); err != nil || ref != "R14.1" {
		t.Errorf("ref = %s, want R14.1", fields["ref"])
	}
	var changes []passChange
	if err := json.Unmarshal(fields["changes"], &changes); err != nil {
		t.Fatalf("changes: %v", err)
	}
	if len(changes) != 3 {
		t.Fatalf("changes = %+v, want state, evidence and evidence_level", changes)
	}
	wantChanges := []passChange{
		{Field: "state", From: "not_run", To: "passed"},
		{Field: "evidence", From: "", To: `"if got != want {" -- internal/x_test.go:42`},
		{Field: "evidence_level", From: "none", To: "unit"},
	}
	for i := range wantChanges {
		if changes[i] != wantChanges[i] {
			t.Errorf("change %d = %+v, want %+v", i, changes[i], wantChanges[i])
		}
	}

	// A refusal is still one schema:1 object, with the A8 finding.
	dir2 := newPassWorkspace(t)
	t.Chdir(dir2)
	out.Reset()
	errb.Reset()
	args = []string{"pass", "R14.1", "--evidence", "not the line", "--path", "internal/x_test.go:42", "--json"}
	if code := run(args, &out, &errb); code != exitFindings {
		t.Fatalf("refused --json = %d, want %d (stderr %q)", code, exitFindings, errb.String())
	}
	h, fields, err = output.DecodeEnvelope([]byte(out.String()))
	if err != nil {
		t.Fatalf("decode refusal envelope: %v", err)
	}
	if h.OK {
		t.Error("refusal envelope says ok true")
	}
	if err := output.ValidateFinding(fields["error"]); err != nil {
		t.Errorf("error finding: %v", err)
	}
	var finding output.Finding
	json.Unmarshal(fields["error"], &finding)
	if finding.Code != "evidence_unresolved" {
		t.Errorf("error code = %q, want evidence_unresolved", finding.Code)
	}
}

// TestRunPassRefusals covers every documented refusal: an unknown criterion,
// an invalid level, a non-criterion ref, and the usage errors. Nothing is
// written.
func TestRunPassRefusals(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)
	before := setSnapshot(t, dir)

	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"unknown criterion", []string{"pass", "R14.9", "--evidence", passProofLine, "--path", "internal/x_test.go:42"}, exitFindings, "unresolved_ref"},
		{"invalid level", []string{"pass", "R14.1", "--evidence", passProofLine, "--path", "internal/x_test.go:42", "--level", "bogus"}, exitFindings, "invalid_level"},
		{"a requirement ref", []string{"pass", "R14", "--evidence", passProofLine, "--path", "internal/x_test.go:42"}, exitFindings, "invalid_ref"},
		{"an absolute path", []string{"pass", "R14.1", "--evidence", passProofLine, "--path", "/etc/x.go:1"}, exitFindings, "invalid_evidence"},
		{"a path with ..", []string{"pass", "R14.1", "--evidence", passProofLine, "--path", "../x.go:1"}, exitFindings, "invalid_evidence"},
		{"a missing evidence file", []string{"pass", "R14.1", "--evidence", passProofLine, "--path", "internal/nope.go:1"}, exitFindings, "evidence_unresolved"},
		{"a line past the end", []string{"pass", "R14.1", "--evidence", passProofLine, "--path", "internal/x_test.go:9999"}, exitFindings, "evidence_unresolved"},
		{"no evidence", []string{"pass", "R14.1", "--path", "internal/x_test.go:42"}, exitUsage, "--evidence is required"},
		{"no path", []string{"pass", "R14.1", "--evidence", passProofLine}, exitUsage, "--path is required"},
		{"no ref", []string{"pass"}, exitUsage, "exactly one criterion ref"},
		{"two refs", []string{"pass", "R14.1", "R14.2", "--evidence", passProofLine, "--path", "internal/x_test.go:42"}, exitUsage, "exactly one criterion ref"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run(tc.args, &out, &errb); code != tc.code {
				t.Fatalf("pass %v = %d, want %d (stdout %q stderr %q)", tc.args[1:], code, tc.code, out.String(), errb.String())
			}
			if !strings.Contains(errb.String(), tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", errb.String(), tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, want empty", out.String())
			}
		})
	}

	after := setSnapshot(t, dir)
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed after a refusal", name)
		}
	}
}

// TestRunPassIsReachableThroughTheRoot proves the verb is registered on the
// root command, not only constructible: a constructor-only test cannot.
func TestRunPassIsReachableThroughTheRoot(t *testing.T) {
	if !registeredVerb("pass") {
		t.Fatal("the cobra root does not register pass")
	}
	var out, errb bytes.Buffer
	if code := run([]string{"pass", "--help"}, &out, &errb); code != exitOK {
		t.Fatalf("david pass --help = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	for _, want := range []string{"--evidence", "--path", "--level", "--dry-run", "--json"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("pass --help does not document %s: %q", want, out.String())
		}
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"pass"}, &out, &errb); code != exitUsage {
		t.Fatalf("david pass with no args = %d, want %d", code, exitUsage)
	}
	if strings.Contains(errb.String(), "unknown command") {
		t.Errorf("pass is not registered on the root: %q", errb.String())
	}
}

// TestPassThroughTheBuiltBinary proves the shipped entrypoint reaches the same
// code: build cmd/david and run the acceptance invocation against a scratch
// workspace.
func TestPassThroughTheBuiltBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Join(filepath.Dir(source), "..", "..")
	bin := filepath.Join(t.TempDir(), "david")
	build := exec.Command("go", "build", "-o", bin, "./cmd/david")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/david: %v\n%s", err, out)
	}

	dir := newPassWorkspace(t)
	cmd := exec.Command(bin, passArgs("R14.1")...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("david pass through the binary: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	got, err := os.ReadFile(passRequirementPath(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"    state: passed\n",
		"    evidence: '\"if got != want {\" -- internal/x_test.go:42'\n",
		"    evidence_level: unit\n",
		"    state: not_run\n", // R14.2 is untouched
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("binary-written file is missing %q:\n%s", want, got)
		}
	}
}

// TestRunPassTrimsEvidenceWhitespace is the review fix: a line copied with its
// leading indentation is accepted and written trimmed, the same comparison
// check uses. Refusing it would make the natural copy-paste fail.
func TestRunPassTrimsEvidenceWhitespace(t *testing.T) {
	dir := newPassWorkspace(t)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	args := []string{"pass", "R14.1", "--evidence", "\t  " + passProofLine + "  ", "--path", "internal/x_test.go:42"}
	if code := run(args, &out, &errb); code != exitOK {
		t.Fatalf("pass with indented evidence = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	data, err := os.ReadFile(passRequirementPath(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `evidence: '"if got != want {" -- internal/x_test.go:42'`) {
		t.Fatalf("evidence was not written trimmed:\n%s", data)
	}
}
