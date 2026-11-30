package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const diffNotRunYAML = `id: R14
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

const diffPassedLine1YAML = `id: R14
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
    state: passed
    evidence: '"line one" -- docs/proof.txt:1'
    evidence_level: unit
body: Free prose.
`

const diffPassedLine2YAML = `id: R14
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
    state: passed
    evidence: '"line two" -- docs/proof.txt:2'
    evidence_level: unit
body: Free prose.
`

// newDiffRepo commits a clean workspace with one requirement. Proof has two
// quoted lines so the same file can support an evidence edit that resolves on
// both sides of a diff.
func newDiffRepo(t *testing.T, requirementYAML string) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), fullConfigYAML)
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), requirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-reconnect.md"), checkFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), checkSpecMD)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-report.md"), checkDocMD)
	writeTestFile(t, filepath.Join(dir, "docs", "proof.txt"), "line one\nline two\n")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "base")
	return dir
}

func editRequirement(t *testing.T, dir, body string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), body)
}

func TestCheckDiffCommittedEvidenceEdit(t *testing.T) {
	dir := newDiffRepo(t, diffPassedLine1YAML)
	editRequirement(t, dir, diffPassedLine2YAML)
	gitIn(t, dir, "add", "docs/requirements/R14-a.yaml")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "edit evidence")

	code, out, errb := checkInGitRepo(t, dir, "--diff", "HEAD~1")
	if code != exitFindings {
		t.Fatalf("--diff HEAD~1 = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if errb != "" {
		t.Errorf("stderr = %q, want empty", errb)
	}
	if !strings.Contains(out, "error  criterion_edited_to_pass  R14.1") {
		t.Errorf("stdout = %q, want criterion_edited_to_pass", out)
	}
	if !strings.Contains(out, "check: 1 errors, 0 warnings\n") {
		t.Errorf("stdout = %q, want one error in the footer", out)
	}
}

func TestCheckDiffUncommittedStateEdit(t *testing.T) {
	dir := newDiffRepo(t, diffNotRunYAML)
	editRequirement(t, dir, diffPassedLine1YAML) // working tree only: no commit

	code, out, errb := checkInGitRepo(t, dir, "--diff", "HEAD")
	if code != exitFindings {
		t.Fatalf("--diff HEAD with an uncommitted edit = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if errb != "" || !strings.Contains(out, "error  criterion_edited_to_pass  R14.1") {
		t.Fatalf("stdout %q stderr %q, want the diff error on R14.1", out, errb)
	}
	if !strings.Contains(out, "state changed from not_run to passed") {
		t.Errorf("stdout does not name the state change: %q", out)
	}
}

func TestCheckDiffClean(t *testing.T) {
	dir := newDiffRepo(t, diffPassedLine1YAML)
	code, out, errb := checkInGitRepo(t, dir, "--diff", "HEAD")
	if code != exitOK || errb != "" {
		t.Fatalf("clean --diff HEAD = %d, stdout %q, stderr %q", code, out, errb)
	}
	if want := readCheckGolden(t, "clean.txt"); out != want {
		t.Fatalf("clean --diff stdout = %q, want %q", out, want)
	}
}

func TestCheckDiffUnknownRefIsExitTwo(t *testing.T) {
	dir := newDiffRepo(t, diffNotRunYAML)
	code, out, errb := checkInGitRepo(t, dir, "--diff", "nosuchref")
	if code != exitUsage || out != "" {
		t.Fatalf("--diff nosuchref = %d, stdout %q, stderr %q", code, out, errb)
	}
	if !strings.Contains(errb, "fix: install git or omit --diff") {
		t.Errorf("stderr = %q, want the exit-2 fix line", errb)
	}
}

func TestCheckDiffGitHubFormatGolden(t *testing.T) {
	dir := newDiffRepo(t, diffNotRunYAML)
	editRequirement(t, dir, diffPassedLine1YAML)
	code, out, errb := checkInGitRepo(t, dir, "--diff", "HEAD", "--format", "github")
	if code != exitFindings {
		t.Fatalf("--format github = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if errb != "" || out != readCheckGolden(t, "github.txt") {
		t.Fatalf("--format github:\n got stdout %q stderr %q\nwant stdout %q", out, errb, readCheckGolden(t, "github.txt"))
	}
	if strings.Contains(out, "check: ") {
		t.Errorf("github format printed the footer: %q", out)
	}
}

func TestCheckBadFormatIsExitTwo(t *testing.T) {
	dir := newDiffRepo(t, diffNotRunYAML)
	code, out, errb := checkInGitRepo(t, dir, "--format", "nope")
	if code != exitUsage || out != "" {
		t.Fatalf("--format nope = %d, stdout %q, stderr %q", code, out, errb)
	}
	if !strings.Contains(errb, "fix: use --format text or --format github") {
		t.Errorf("stderr = %q, want the format fix line", errb)
	}
}

func TestCheckJSONWinsOverFormat(t *testing.T) {
	dir := newDiffRepo(t, diffNotRunYAML)
	editRequirement(t, dir, diffPassedLine1YAML)
	code, out, errb := checkInGitRepo(t, dir, "--diff", "HEAD", "--format", "github", "--json")
	if code != exitFindings || errb != "" {
		t.Fatalf("--json --format github = %d, stdout %q, stderr %q", code, out, errb)
	}
	if !strings.Contains(out, `"code":"criterion_edited_to_pass"`) {
		t.Errorf("--json did not carry the stable code: %q", out)
	}
	if strings.Contains(out, "::error") {
		t.Errorf("--json also printed annotations: %q", out)
	}
}
