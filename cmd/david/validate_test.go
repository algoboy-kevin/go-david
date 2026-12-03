package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestFile writes one file under a throwaway workspace, creating parents.
func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newTestWorkspace returns a directory that looks like a repository root:
// NewSource walks up for .git, so the fixture needs one.
func newTestWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// config.schema.json requires all nine keys (no Config field is optional).
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), fullConfigYAML)
	return dir
}

const fullConfigYAML = `schema_version: 1
slug: go-david
name: david
docs_root: docs
release_branch: main
active_card_statuses:
  todo: active
approval_gates: []
phases:
  - v0.1
agents_md: AGENTS.md
`

const cleanRequirementYAML = `id: R14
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

// TestRunValidateExitCodes pins the exit contract through the dispatcher: a
// finding exits 1, a clean tree exits 0, a bad flag exits 2.
func TestRunValidateExitCodes(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-ok.yaml"), cleanRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R15-bad.yaml"), "id: R15\nstate: finished\n")

	// run() takes no working directory, so the test runs where the tree is.
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"validate"}, &out, &errb); code != exitFindings {
		t.Errorf("validate with a bad file = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("required field is missing")) {
		t.Errorf("stdout missing the required-field finding: %q", out.String())
	}

	// A clean tree is a separate workspace: the run above must not be able to
	// see the bad file at all, so the assertion cannot pass by accident.
	clean := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(clean, "docs", "requirements", "R14-ok.yaml"), cleanRequirementYAML)
	t.Chdir(clean)

	out.Reset()
	errb.Reset()
	if code := run([]string{"validate"}, &out, &errb); code != exitOK {
		t.Errorf("validate on a clean tree = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	// Two files: .david/config.yaml is itself an item file and is validated too.
	if !bytes.Contains(out.Bytes(), []byte("2 files, 0 problems")) {
		t.Errorf("clean stdout = %q, want 2 files and 0 problems", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"validate", "--nope"}, &out, &errb); code != exitUsage {
		t.Errorf("validate --nope = %d, want %d", code, exitUsage)
	}
}

// TestRunValidateGitHubFormat pins R25.2: --format github prints one ::error
// annotation per problem and nothing else, with the findings exit code.
func TestRunValidateGitHubFormat(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R15-bad.yaml"), "id: R15\nstate: finished\n")
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"validate", "--format", "github"}, &out, &errb); code != exitFindings {
		t.Fatalf("validate --format github = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	got := out.String()
	if !bytes.Contains(out.Bytes(), []byte("::error file=docs/requirements/R15-bad.yaml,line=1::")) {
		t.Errorf("stdout = %q, want an ::error annotation naming the file", got)
	}
	for _, unwanted := range []string{"files failed validation"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("stdout = %q, want no text footer (%q)", got, unwanted)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		if !strings.HasPrefix(line, "::error ") {
			t.Errorf("stdout line %q is not an annotation", line)
		}
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
}

// TestRunValidateJSON checks the --json envelope carries the counts.
func TestRunValidateJSON(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R15-bad.yaml"), "id: R15\nstate: finished\n")
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"validate", "--json"}, &out, &errb); code != exitFindings {
		t.Fatalf("validate --json = %d, want %d", code, exitFindings)
	}
	for _, want := range []string{`"schema":1`, `"command":"validate"`, `"ok":false`, `"problems":`} {
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Errorf("--json output missing %s: %s", want, out.String())
		}
	}
}
