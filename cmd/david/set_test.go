package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const setR1YAML = `id: R1
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: v0.1
state: draft
features:
  - F1
needs: []
blocked: false
criteria:
  - id: R1.1
    text: Reconnects within five seconds.
    state: not_run
    evidence_level: none
body: |
  Intro.

  ## Summary

  The client reconnects.
`

// setR2YAML has no linked feature, so approved must be refused.
const setR2YAML = `id: R2
title: Backoff timer
statement: The client backs off between attempts.
rationale: A tight retry loop hammers the feed.
priority: should
phase: v0.1
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R2.1
    text: Backs off exponentially.
    state: not_run
    evidence_level: none
body: |
  Intro.
`

// setR3YAML carries an unknown key, so the would-be file fails validation.
const setR3YAML = `id: R3
title: Heartbeat
statement: The client sends a heartbeat.
rationale: Dead sockets are otherwise silent.
priority: could
phase: v0.1
state: draft
statment: typo key
features:
  - F1
needs: []
blocked: false
criteria:
  - id: R3.1
    text: Sends a heartbeat every thirty seconds.
    state: not_run
    evidence_level: none
body: |
  Intro.
`

// setR4YAML has a trailing comment on the state line and a state key inside a
// criterion; only the top-level state must change.
const setR4YAML = `id: R4
title: Retry budget
statement: The client caps retries.
rationale: Unbounded retries hide outages.
priority: must
phase: v0.1
state: draft   # set by hand, review before approval
features:
  - F1
needs: []
blocked: false
criteria:
  - id: R4.1
    text: Stops after the budget.
    state: not_run
    evidence_level: none
body: |
  state: approved is text in the body, not a key.
`

const setF1MD = `---
id: F1
title: Feed reconnect
layer: core
state: planned
needs: []
optional_needs: []
specs: []
requirements:
  - R1
paths: []
blocked: false
---
## Feed

Body line.
`

const setS1MD = `---
id: S1
title: Reconnect contract
summary: The reconnect contract.
state: draft
requirements:
  - R1
needs: []
paths: []
blocked: false
---
# Spec
`

const setREV1MD = `---
id: REV1
title: Scope change
type: scope_change
severity: high
state: pending
requires_user_approval: true
options: []
recommendation: ""
blocks: []
related: []
summary: Scope question.
body: ""
---
# Review
`

// newSetWorkspace builds a workspace with every kind the set verb can touch.
func newSetWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R1-reconnect.yaml"), setR1YAML)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R2-backoff.yaml"), setR2YAML)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R3-heartbeat.yaml"), setR3YAML)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R4-budget.yaml"), setR4YAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F1-feed.md"), setF1MD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S1-contract.md"), setS1MD)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV1-scope.md"), setREV1MD)
	return dir
}

// setSnapshot returns every file's bytes under the workspace, keyed by path.
func setSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRunSetGoldens compares stdout and stderr with the golden files. Each case
// has a .txt (stdout) or .json golden and, when it writes stderr, an .err.txt.
func TestRunSetGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "set"))
	if err != nil {
		t.Fatal(err)
	}
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	tests := []struct {
		name string
		args []string
		code int
		out  string
		err  string
	}{
		{name: "approve.txt", args: []string{"set", "R1", "state=approved"}, code: exitOK, out: "approve.txt"},
		{name: "drop-json.json", args: []string{"set", "R1", "state=dropped", "reason=superseded by R9", "--json"}, code: exitOK, out: "drop-json.json"},
		{name: "no-change.txt", args: []string{"set", "R4", "state=draft"}, code: exitOK, out: "no-change.txt"},
		{name: "refuse-gate.txt", args: []string{"set", "R2", "state=approved"}, code: exitFindings, err: "refuse-gate.err.txt"},
		{name: "refuse-gate.json", args: []string{"set", "R2", "state=approved", "--json"}, code: exitFindings, out: "refuse-gate.json"},
		{name: "refuse-unknown-ref.txt", args: []string{"set", "R99", "state=approved"}, code: exitFindings, err: "refuse-unknown-ref.err.txt"},
		{name: "refuse-value.txt", args: []string{"set", "R1", "state=shipped"}, code: exitFindings, err: "refuse-value.err.txt"},
		{name: "refuse-derived.txt", args: []string{"set", "S1", "state=verified"}, code: exitFindings, err: "refuse-derived.err.txt"},
		{name: "refuse-review-no-decision.txt", args: []string{"set", "REV1", "state=approved"}, code: exitFindings, err: "refuse-review-no-decision.err.txt"},
		{name: "refuse-validation.txt", args: []string{"set", "R3", "state=approved"}, code: exitFindings, err: "refuse-validation.err.txt"},
		{name: "usage-no-field.txt", args: []string{"set", "R1"}, code: exitUsage, err: "usage-no-field.err.txt"},
		{name: "usage-other-field.txt", args: []string{"set", "R1", "priority=must"}, code: exitUsage, err: "usage-other-field.err.txt"},
		// Last: this approves REV1, so the refusal above must run first.
		{name: "review-decision.txt", args: []string{"set", "REV1", "state=approved", "reason=Option A"}, code: exitOK, out: "review-decision.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := runSet(tt.args[1:], &out, &errb)
			if code != tt.code {
				t.Fatalf("set %v = %d, want %d (stdout %q stderr %q)", tt.args[1:], code, tt.code, out.String(), errb.String())
			}
			if tt.out != "" {
				if got, want := out.String(), readSetGolden(t, goldenDir, tt.out); got != want {
					t.Errorf("stdout:\n got %q\nwant %q", got, want)
				}
			} else if out.Len() != 0 {
				t.Errorf("unexpected stdout %q", out.String())
			}
			if tt.err != "" {
				if got, want := errb.String(), readSetGolden(t, goldenDir, tt.err); got != want {
					t.Errorf("stderr:\n got %q\nwant %q", got, want)
				}
			} else if errb.Len() != 0 {
				t.Errorf("unexpected stderr %q", errb.String())
			}
		})
	}
}

func readSetGolden(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestRunSetRefusalsLeaveFilesUntouched proves the gate runs before the write:
// after every refusal the whole workspace is byte-identical to before.
func TestRunSetRefusalsLeaveFilesUntouched(t *testing.T) {
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	before := setSnapshot(t, dir)
	for _, args := range [][]string{
		{"R2", "state=approved"},
		{"R99", "state=approved"},
		{"R1", "state=shipped"},
		{"S1", "state=verified"},
		{"REV1", "state=approved"},
		{"R3", "state=approved"},
		{"R1", "state=approved", "reason=x"},
		{"R1", "state=superseded"},
	} {
		var out, errb bytes.Buffer
		if code := runSet(args, &out, &errb); code == exitOK {
			t.Fatalf("set %v succeeded, want a refusal", args)
		}
	}
	after := setSnapshot(t, dir)
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed after refusals", name)
		}
	}
	if len(after) != len(before) {
		t.Errorf("file count changed: before %d after %d", len(before), len(after))
	}
}

// TestRunSetChangesOnlyTheStateField checks the bytes and the decoded fields.
// Line by line exactly one line differs, and field by field only state changes,
// with the trailing comment, the body and the nested criterion state preserved.
func TestRunSetChangesOnlyTheStateField(t *testing.T) {
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	path := filepath.Join(dir, "docs", "requirements", "R4-budget.yaml")
	beforeBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	if code := runSet([]string{"R4", "state=in_progress"}, &out, &errb); code != exitFindings {
		// in_progress needs an approved spec and is refused; use it to prove
		// the refusal writes nothing, then pick an allowed edit.
		t.Fatalf("set R4 in_progress = %d, want refusal (stderr %q)", code, errb.String())
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, beforeBytes) {
		t.Fatal("refused edit changed R4")
	}

	out.Reset()
	errb.Reset()
	if code := runSet([]string{"R4", "state=dropped", "reason=no longer needed"}, &out, &errb); code != exitOK {
		t.Fatalf("set R4 dropped = %d (stderr %q)", code, errb.String())
	}
	afterBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	bl := strings.Split(string(beforeBytes), "\n")
	al := strings.Split(string(afterBytes), "\n")
	// R4 has no state_reason, so the edit inserts exactly one line after state.
	// Drop that inserted line; what remains must differ from the original in
	// exactly one line: the state line.
	reasonAt := -1
	for i, l := range al {
		if strings.HasPrefix(l, "state_reason:") {
			reasonAt = i
		}
	}
	if reasonAt < 0 {
		t.Fatal("no state_reason line was inserted")
	}
	if al[reasonAt] != `state_reason: "no longer needed"` {
		t.Fatalf("reason line = %q", al[reasonAt])
	}
	if len(al) != len(bl)+1 {
		t.Fatalf("line count before %d after %d, want one inserted line", len(bl), len(al))
	}
	rest := append(append([]string{}, al[:reasonAt]...), al[reasonAt+1:]...)
	if len(rest) != len(bl) {
		t.Fatalf("after removing the reason line: %d lines, want %d", len(rest), len(bl))
	}
	var changed []int
	for i := range bl {
		if bl[i] != rest[i] {
			changed = append(changed, i)
		}
	}
	const stateLine = 6 // R4: id, title, statement, rationale, priority, phase, state
	if len(changed) != 1 || changed[0] != stateLine {
		t.Fatalf("changed lines %v, want exactly the state line (index %d)", changed, stateLine)
	}
	if !strings.HasPrefix(rest[stateLine], "state: dropped") || !strings.Contains(rest[stateLine], "# set by hand, review before approval") {
		t.Errorf("state line = %q, want the new value and the comment kept", rest[stateLine])
	}

	var bm, am map[string]any
	if err := yaml.Unmarshal(beforeBytes, &bm); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(afterBytes, &am); err != nil {
		t.Fatal(err)
	}
	for k, v := range bm {
		if k == "state" {
			continue
		}
		if !equalAny(am[k], v) {
			t.Errorf("field %s changed: %v -> %v", k, v, am[k])
		}
	}
	if am["state"] != "dropped" || am["state_reason"] != "no longer needed" {
		t.Errorf("state=%v state_reason=%v", am["state"], am["state_reason"])
	}
	if len(am) != len(bm)+1 {
		t.Errorf("field count %d -> %d, want one new state_reason", len(bm), len(am))
	}
}

func equalAny(a, b any) bool {
	ab, _ := yaml.Marshal(a)
	bb, _ := yaml.Marshal(b)
	return bytes.Equal(ab, bb)
}

// TestRunSetFilesOutsideTheItemUntouched: a successful edit changes one file.
func TestRunSetFilesOutsideTheItemUntouched(t *testing.T) {
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	before := setSnapshot(t, dir)
	var out, errb bytes.Buffer
	if code := runSet([]string{"R1", "state=approved"}, &out, &errb); code != exitOK {
		t.Fatalf("set R1 approved = %d (stderr %q)", code, errb.String())
	}
	after := setSnapshot(t, dir)
	var changed []string
	for name := range before {
		if after[name] != before[name] {
			changed = append(changed, name)
		}
	}
	if len(changed) != 1 || changed[0] != filepath.Join("docs", "requirements", "R1-reconnect.yaml") {
		t.Errorf("changed files %v, want only R1", changed)
	}
	for _, n := range func() []string {
		var s []string
		for k := range after {
			s = append(s, k)
		}
		return s
	}() {
		if strings.Contains(n, ".set-") {
			t.Errorf("temporary file left behind: %s", n)
		}
	}
}

// TestRunSetReplacesFileAtomically proves the write goes through a temporary
// file and a rename: the replaced file has a new inode, where an in-place write
// keeps the old one. A reader never sees a half-written file.
func TestRunSetReplacesFileAtomically(t *testing.T) {
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	path := filepath.Join(dir, "docs", "requirements", "R1-reconnect.yaml")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runSet([]string{"R1", "state=approved"}, &out, &errb); code != exitOK {
		t.Fatalf("set R1 approved = %d (stderr %q)", code, errb.String())
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("R1 kept its inode: the file was written in place, not replaced by a rename")
	}
	if after.Mode().Perm() != before.Mode().Perm() {
		t.Errorf("mode changed: %v -> %v", before.Mode().Perm(), after.Mode().Perm())
	}
}

// set must be reachable through the front door: GD-29 shipped the command and
// its tests, but the registration in newRootCmd was never added, so the binary
// answered `unknown command` for a verb the docs listed. This pins the wiring,
// not the behaviour (set_test.go covers that).
func TestRunSetIsReachable(t *testing.T) {
	dir := newSetWorkspace(t)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := run([]string{"set", "--help"}, &out, &errb); code != exitOK {
		t.Fatalf("david set --help = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.Contains(out.String(), "state=") {
		t.Errorf("set --help does not document the state= argument: %q", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"set"}, &out, &errb); code != exitUsage {
		t.Fatalf("david set with no args = %d, want %d", code, exitUsage)
	}
	if strings.Contains(errb.String(), "unknown command") {
		t.Errorf("set is not registered on the root: %q", errb.String())
	}
}

// TestRunSetApprovedSpecAllowsRequirementToAdvance is the GD-50 regression: an
// approved spec must not freeze its requirement at approved. Before the fix,
// set R14 approved succeeded but set R14 in_progress was refused by S4's own
// approved gate, so next's "implement" action could never be executed.
func TestRunSetApprovedSpecAllowsRequirementToAdvance(t *testing.T) {
	root := writeWorkspace(t)
	if code, _, stderr := runVerb(t, root, "set", "R14", "state=approved"); code != exitOK {
		t.Fatalf("set R14 approved = %d, want 0 (stderr %q)", code, stderr)
	}
	code, stdout, stderr := runVerb(t, root, "set", "R14", "state=in_progress")
	if code != exitOK {
		t.Fatalf("set R14 in_progress = %d, want 0 (stderr %q, stdout %q)", code, stderr, stdout)
	}
}
