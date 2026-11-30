package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const revRequirementYAML = `id: R14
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
    evidence: '"exact proof line" -- docs/proof.txt:1'
    evidence_level: unit
body: Free prose.
`

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// newGitCheckRepo commits a workspace whose one passed criterion quotes a
// committed file line, with a fixed committer identity so the test needs no
// user config.
func newGitCheckRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), fullConfigYAML)
	writeTestFile(t, filepath.Join(dir, "AGENTS.md"), currentAgentsFile())
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), revRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-reconnect.md"), checkFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), checkSpecMD)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-report.md"), checkDocMD)
	writeTestFile(t, filepath.Join(dir, "docs", "proof.txt"), "exact proof line\n")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	return dir
}

func checkInGitRepo(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	code := runCheckCommand(t, args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCheckRevEvidenceAtRevision(t *testing.T) {
	dir := newGitCheckRepo(t)
	proof := filepath.Join(dir, "docs", "proof.txt")

	// A committed, resolving quote is clean under both sources.
	for _, args := range [][]string{nil, {"--rev", "HEAD"}} {
		code, out, errb := checkInGitRepo(t, dir, args...)
		if code != exitOK || out != readCheckGolden(t, "clean.txt") || errb != "" {
			t.Fatalf("check %v = %d, stdout %q, stderr %q", args, code, out, errb)
		}
	}

	// Change the working tree only: the commit is still clean, the tree is not.
	writeTestFile(t, proof, "changed proof line\n")
	if code, out, _ := checkInGitRepo(t, dir); code != exitFindings || !strings.Contains(out, "error  evidence_unresolved  R14.1") {
		t.Fatalf("working-tree check = %d, stdout %q, want evidence_unresolved", code, out)
	} else if !strings.Contains(out, `"exact proof line" is not at docs/proof.txt:1`) {
		t.Errorf("stdout does not name the quote and location: %q", out)
	}
	if code, out, errb := checkInGitRepo(t, dir, "--rev", "HEAD"); code != exitOK || out != readCheckGolden(t, "clean.txt") || errb != "" {
		t.Fatalf("--rev HEAD after a dirty edit = %d, stdout %q, stderr %q", code, out, errb)
	}

	// Amend the commit: now even --rev HEAD reports the stale quote.
	gitIn(t, dir, "add", "docs/proof.txt")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--amend", "-m", "init")
	code, out, errb := checkInGitRepo(t, dir, "--rev", "HEAD")
	if code != exitFindings || !strings.Contains(out, "error  evidence_unresolved  R14.1") || errb != "" {
		t.Fatalf("--rev HEAD after amend = %d, stdout %q, stderr %q", code, out, errb)
	}

	// The JSON envelope carries the stable code.
	code, out, errb = checkInGitRepo(t, dir, "--json", "--rev", "HEAD")
	if code != exitFindings || !strings.Contains(out, `"code":"evidence_unresolved"`) || errb != "" {
		t.Fatalf("--json --rev HEAD = %d, stdout %q, stderr %q", code, out, errb)
	}
}

func TestCheckRevUnknownRevisionIsExitTwo(t *testing.T) {
	dir := newGitCheckRepo(t)
	code, out, errb := checkInGitRepo(t, dir, "--rev", "nosuchrev")
	if code != exitUsage {
		t.Fatalf("--rev nosuchrev = %d, want %d (stdout %q stderr %q)", code, exitUsage, out, errb)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty on a cannot-run error", out)
	}
	if !strings.Contains(errb, "fix: install git or omit --rev") {
		t.Errorf("stderr = %q, want the exit-2 fix line", errb)
	}
}

func TestCheckRevMissingGitIsExitTwo(t *testing.T) {
	dir := newGitCheckRepo(t)
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir()) // no git binary on PATH
	var out, errb bytes.Buffer
	if code := runCheck([]string{"--rev", "HEAD"}, &out, &errb); code != exitUsage {
		t.Fatalf("--rev HEAD without git = %d, want %d (stdout %q stderr %q)", code, exitUsage, out.String(), errb.String())
	}
	if out.Len() != 0 || !strings.Contains(errb.String(), "fix: install git or omit --rev") {
		t.Errorf("missing-git channels: stdout %q stderr %q", out.String(), errb.String())
	}
}
