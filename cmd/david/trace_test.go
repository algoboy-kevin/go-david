package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const traceRequirementYAML = `id: R14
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
    text: Reconnect within 5s
    state: passed
    evidence: '"x" -- internal/net/reconnect.go:41'
    evidence_level: unit
`

const traceFeatureMD = `---
id: F8
title: Feed reconnect
layer: core
state: planned
specs: [S4]
requirements: [R14]
paths: [internal/net/reconnect.go]
---
## Feed

Body line.
`

const traceSpecMD = `---
id: S4
title: Reconnect contract
state: approved
requirements: [R14]
paths: [internal/net/reconnect.go]
---
# Contract

Body line.
`

// newTraceWorkspace builds a workspace with a requirement, its feature and
// its spec, all connected in both directions and sharing one code path.
func newTraceWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), traceRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-feed.md"), traceFeatureMD)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), traceSpecMD)
	return dir
}

func readTraceGolden(t *testing.T, goldenDir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(goldenDir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestRunTraceGoldens compares the verb's stdout with the golden files. The
// verb is called at its I/O entry point: cli.go registration belongs to the
// parent card, so a dispatcher-based test would see "unknown command" here.
func TestRunTraceGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "trace"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(newTraceWorkspace(t))
	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "requirement.txt", args: []string{"R14"}, code: exitOK},
		{name: "feature.txt", args: []string{"F8"}, code: exitOK},
		{name: "spec.txt", args: []string{"S4"}, code: exitOK},
		{name: "json.txt", args: []string{"R14", "--json"}, code: exitOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := runTrace(tt.args, &out, &errb)
			if code != tt.code {
				t.Fatalf("trace %v = %d, want %d (stdout %q stderr %q)", tt.args, code, tt.code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readTraceGolden(t, goldenDir, tt.name)
			if got := out.String(); got != want {
				t.Errorf("trace %v stdout:\n got %q\nwant %q (golden %s)", tt.args, got, want, filepath.Join(goldenDir, tt.name))
			}
		})
	}
}

// TestRunTraceExitCodes pins 0/1/2 and the output channels at the verb
// boundary, including the A8 finding for an unknown ref.
func TestRunTraceExitCodes(t *testing.T) {
	t.Chdir(newTraceWorkspace(t))
	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "success", args: []string{"R14"}, want: exitOK},
		{name: "unknown ref", args: []string{"R99"}, want: exitFindings},
		{name: "unknown ref json", args: []string{"R99", "--json"}, want: exitFindings},
		{name: "bad flag", args: []string{"R14", "--nope"}, want: exitUsage},
		{name: "no ref", args: nil, want: exitUsage},
		{name: "two refs", args: []string{"R14", "F8"}, want: exitUsage},
		{name: "help", args: []string{"--help"}, want: exitOK},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := runTrace(tt.args, &out, &errb); got != tt.want {
				t.Errorf("trace %v = %d, want %d (stdout %q stderr %q)", tt.args, got, tt.want, out.String(), errb.String())
			}
		})
	}

	var out, errb bytes.Buffer
	if code := runTrace([]string{"R99"}, &out, &errb); code != exitFindings || !strings.HasPrefix(out.String(), "error  unresolved_ref") {
		t.Fatalf("unknown ref = (%d, %q, %q), want a compact text finding", code, out.String(), errb.String())
	}
	out.Reset()
	if code := runTrace([]string{"R99", "--json"}, &out, &errb); code != exitFindings {
		t.Fatalf("unknown ref --json = %d, want %d", code, exitFindings)
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Error   *struct {
			Code string `json:"code"`
			Fix  string `json:"fix"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("finding is not one JSON object: %v (%q)", err, out.String())
	}
	if env.Schema != 1 || env.Command != "trace" || env.OK || env.Error == nil || env.Error.Code != "unresolved_ref" || env.Error.Fix == "" {
		t.Fatalf("finding envelope = %+v, want schema 1 command trace ok=false code unresolved_ref with a fix", env)
	}

	// No workspace is exit 2, with the diagnostic on stderr and stdout empty.
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(empty)
	out.Reset()
	errb.Reset()
	if got := runTrace([]string{"R14"}, &out, &errb); got != exitUsage {
		t.Errorf("trace without a workspace = %d, want %d", got, exitUsage)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("no-workspace channels: stdout %q stderr %q", out.String(), errb.String())
	}
}

// TestTraceReportsLoaderProblems pins that a malformed sibling file is a
// finding (exit 1), names the file on stderr and leaves stdout empty.
func TestTraceReportsLoaderProblems(t *testing.T) {
	dir := newTraceWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S9-broken.md"),
		"---\nid: S9\ntitle: Broken\nstate: draft\nsummary: x\nnot_a_field: 1\n---\n\nbody\n")
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runTrace([]string{"R14"}, &out, &errb); code != exitFindings {
		t.Fatalf("trace R14 with a malformed sibling = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "S9-broken.md") {
		t.Errorf("stderr does not name the malformed file: %q", errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a loader finding", out.String())
	}
}

// TestTraceVerbAdapter exercises the exact RunExit adapter the parent
// registers in cli.go, without changing registration in this card.
func TestTraceVerbAdapter(t *testing.T) {
	t.Chdir(newTraceWorkspace(t))
	var out, errb bytes.Buffer
	if code := runTraceExit(env{Stdout: &out, Stderr: &errb}, []string{"R14"}); code != exitOK {
		t.Fatalf("runTraceExit = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.HasPrefix(out.String(), "R14  draft  must  v0.2  Reconnect on feed drop\n") {
		t.Fatalf("runTraceExit stdout = %q", out.String())
	}
}

// TestTraceIsRegistered closes the "unreachable verb" gap: trace must come from
// verbs(), not from a direct call, or the shipped binary answers "unknown
// command".
func TestTraceIsRegistered(t *testing.T) {
	found := false
	for _, v := range verbs() {
		if v.Name == "trace" {
			found = true
		}
	}
	if !found {
		t.Fatal("verbs() does not register trace")
	}
}

// TestTraceThroughDispatcher runs the verb the way a user does (run, not
// runTrace) so the verb table, the exit code and stdout are all exercised.
func TestTraceThroughDispatcher(t *testing.T) {
	dir := newTraceWorkspace(t)
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"trace", "R14"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run(trace R14) = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "R14  draft  must  v0.2  Reconnect on feed drop\n") {
		t.Errorf("trace R14 stdout = %q, want the compact root line first", stdout.String())
	}

	// An unknown ref is a finding on stdout, exit 1.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"trace", "R99"}, &stdout, &stderr); code != exitFindings {
		t.Fatalf("run(trace R99) = %d, want %d", code, exitFindings)
	}
	if !strings.Contains(stdout.String(), "R99") {
		t.Errorf("trace R99 stdout = %q, want the ref named", stdout.String())
	}
}
