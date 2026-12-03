package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const statusR14 = `id: R14
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: could
phase: v0.1
state: done
features:
  - F8
needs: []
blocked: false
criteria:
  - id: R14.1
    text: The client reconnects within five seconds.
    state: passed
    evidence_level: unit
  - id: R14.2
    text: The client retries once.
    state: not_run
    evidence_level: none
body: Free prose.
`

const statusR15 = `id: R15
title: Scope follow-up
statement: The follow-up is recorded.
rationale: The scope changed.
priority: must
phase: v0.1
state: draft
features:
  - F8
needs: []
blocked: false
criteria:
  - id: R15.1
    text: The follow-up is listed.
    state: not_run
    evidence_level: none
body: Free prose.
`

const statusR16 = `id: R16
title: Later phase item
statement: A later item is visible.
rationale: Phases are compared from stored states.
priority: could
phase: v0.2
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R16.1
    text: The item is counted.
    state: not_run
    evidence_level: none
body: Free prose.
`

const statusF8 = `---
id: F8
title: Feed reconnect
layer: core
state: planned
needs: []
optional_needs: []
specs:
  - S4
requirements:
  - R14
  - R15
paths: []
blocked: false
body: ""
---

## Boundary

Reconnect only.
`

const statusS4 = `---
id: S4
title: Reconnect contract
summary: The contract for reconnect.
state: draft
requirements:
  - R15
needs: []
paths: []
blocked: false
body: ""
---

## Contract

Reconnect on drop.
`

const statusREV3 = `---
id: REV3
title: Scope change
type: scope_change
severity: high
state: pending
requires_user_approval: true
options: []
recommendation: ""
blocks:
  - R15
related: []
summary: The owner must choose.
body: ""
---

## Question

Which scope ships.
`

const statusDOC5 = `---
id: DOC5
title: Feed design
kind: design
summary: Context for the feed.
state: current
links: []
body: ""
---

## Design

The feed reconnects.
`

// newStatusWorkspace seeds one of every item kind, a pending approval review,
// and one validation problem (a passed criterion with no evidence).
func newStatusWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"), statusR14)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R15-follow-up.yaml"), statusR15)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R16-later.yaml"), statusR16)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-feed.md"), statusF8)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S4-contract.md"), statusS4)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV3-scope.md"), statusREV3)
	writeTestFile(t, filepath.Join(dir, "docs", "supporting", "DOC5-design.md"), statusDOC5)
	return dir
}

// statusGoldenDir is resolved before any test changes the working directory.
var statusGoldenDir, _ = filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "status"))

func readStatusGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(statusGoldenDir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

func TestRunStatusGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "status"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		dir  func(*testing.T) string
		args []string
	}{
		{name: "seeded.txt", dir: newStatusWorkspace, args: nil},
		{name: "seeded.json", dir: newStatusWorkspace, args: []string{"--json"}},
		{name: "empty.txt", dir: newTestWorkspace, args: nil},
		{name: "empty.json", dir: newTestWorkspace, args: []string{"--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(tt.dir(t))
			var out, errb bytes.Buffer
			if code := runStatus(tt.args, &out, &errb); code != exitOK {
				t.Fatalf("status %v = %d, want %d (stdout %q stderr %q)", tt.args, code, exitOK, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readStatusGolden(t, tt.name)
			if got := out.String(); got != want {
				t.Errorf("status %v stdout:\n got %q\nwant %q (golden %s)", tt.args, got, want, filepath.Join(goldenDir, tt.name))
			}
		})
	}
}

func TestStatusProblemCountsAndNext(t *testing.T) {
	t.Chdir(newStatusWorkspace(t))
	var out, errb bytes.Buffer
	if code := runStatus(nil, &out, &errb); code != exitOK {
		t.Fatalf("status = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	text := out.String()
	for _, want := range []string{
		"validate: 1 problems\n",
		"check: 2 errors, 1 warnings\n",
		"next: user_review  ",
		"high=1  medium=0  low=0\n",
		"  REV3  high  blocks R15\n",
		"  requirement R14  A:1/2\n",
		"  feature F8  R:1/2\n",
		"  phase v0.1  R:1/2\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("stdout missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "  requirement R14  A:1/2\n") {
		t.Errorf("stdout has no per-requirement progress:\n%s", text)
	}

	out.Reset()
	if code := runStatus([]string{"--json"}, &out, &errb); code != exitOK {
		t.Fatalf("status --json = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Next    struct {
			Action string `json:"action"`
			Steps  string `json:"steps"`
		} `json:"next"`
		Problems struct {
			Validate      int      `json:"validate"`
			CheckErrors   int      `json:"check_errors"`
			CheckWarnings int      `json:"check_warnings"`
			Unknown       []string `json:"unknown"`
		} `json:"problems"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("status --json is not one object: %v (%q)", err, out.String())
	}
	if env.Schema != 1 || env.Command != "status" || !env.OK {
		t.Errorf("envelope = %+v, want schema 1 command status ok true", env)
	}
	if env.Next.Action != "user_review" || env.Next.Steps == "" {
		t.Errorf("next = %+v, want user_review with fixed steps from internal/next", env.Next)
	}
	if env.Problems.Validate != 1 || env.Problems.CheckErrors != 2 || env.Problems.CheckWarnings != 1 || len(env.Problems.Unknown) != 0 {
		t.Errorf("problems = %+v, want 1 validate, 2 errors, 1 warning (the fixture has no managed block), no unknown", env.Problems)
	}
}

func TestStatusEmptyWorkspace(t *testing.T) {
	t.Chdir(newTestWorkspace(t))
	var out, errb bytes.Buffer
	if code := runStatus(nil, &out, &errb); code != exitOK {
		t.Fatalf("status = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	text := out.String()
	for _, want := range []string{
		"  R  draft=0  approved=0  in_progress=0  done=0  dropped=0  total=0\n",
		"progress:\n  phase v0.1  R:0/0\n",
		"next: done  ",
		"validate: 0 problems\n",
		"check: 0 errors, 1 warnings\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("empty stdout missing %q:\n%s", want, text)
		}
	}
}

func TestStatusFlagsAndExitCodes(t *testing.T) {
	t.Chdir(newStatusWorkspace(t))
	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{name: "help", args: []string{"--help"}, code: exitOK, stdout: "counts by kind and state from the workspace index"},
		{name: "bad flag", args: []string{"--nope"}, code: exitUsage, stderr: "flag provided but not defined: -nope"},
		{name: "argument", args: []string{"R14"}, code: exitUsage, stderr: "takes no arguments"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := runStatus(tt.args, &out, &errb); got != tt.code {
				t.Errorf("status %v = %d, want %d (stdout %q stderr %q)", tt.args, got, tt.code, out.String(), errb.String())
			}
			if tt.stdout != "" && !strings.Contains(out.String(), tt.stdout) {
				t.Errorf("stdout %q does not contain %q", out.String(), tt.stdout)
			}
			if tt.stderr != "" && !strings.Contains(errb.String(), tt.stderr) {
				t.Errorf("stderr %q does not contain %q", errb.String(), tt.stderr)
			}
		})
	}

	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(empty)
	var out, errb bytes.Buffer
	if got := runStatus(nil, &out, &errb); got != exitUsage || out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("status without workspace = (%d, %q, %q), want (2, empty stdout, stderr)", got, out.String(), errb.String())
	}
}

func TestRunStatusExitAdapter(t *testing.T) {
	t.Chdir(newStatusWorkspace(t))
	var direct, adapted bytes.Buffer
	if code := runStatus(nil, &direct, ioDiscard()); code != exitOK {
		t.Fatalf("runStatus = %d", code)
	}
	if code := runStatusExit(env{Stdout: &adapted, Stderr: ioDiscard()}, nil); code != exitOK {
		t.Fatalf("runStatusExit = %d", code)
	}
	if direct.String() != adapted.String() {
		t.Errorf("adapter output differs:\n direct %q\n adapted %q", direct.String(), adapted.String())
	}
}

// ioDiscard returns a fresh writer so the adapter test cannot share buffers.
func ioDiscard() *bytes.Buffer { return &bytes.Buffer{} }

// TestStatusWarnsWhenBehindUpstream proves the dashboard names the revision it
// describes and warns when HEAD is behind its upstream (GD-51). The notice is
// stderr-only: the dashboard text and the JSON document stay unchanged.
func TestStatusWarnsWhenBehindUpstream(t *testing.T) {
	dir := newStatusWorkspace(t)
	remote := t.TempDir()
	gitIn(t, remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	gitIn(t, dir, "branch", "-M", "main")
	gitIn(t, dir, "remote", "add", "origin", remote)
	gitIn(t, dir, "push", "-q", "-u", "origin", "main")

	clone := t.TempDir()
	gitIn(t, clone, "clone", "-q", remote, ".")
	gitIn(t, clone, "checkout", "-q", "-B", "main", "origin/main")
	writeTestFile(t, filepath.Join(clone, "advance.txt"), "x\n")
	gitIn(t, clone, "add", ".")
	gitIn(t, clone, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "advance")
	gitIn(t, clone, "push", "-q", "origin", "HEAD:main")
	gitIn(t, dir, "fetch", "-q", "origin")

	code, stdout, stderr := runVerb(t, dir, "status")
	if code != exitOK {
		t.Fatalf("status exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stderr, "is 1 behind origin/main; counts reflect") {
		t.Fatalf("stderr = %q, want the behind-upstream notice", stderr)
	}
	if strings.Contains(stdout, "behind origin/main") {
		t.Fatalf("stdout carries the notice; it must stay on stderr: %q", stdout)
	}

	code, stdout, _ = runVerb(t, dir, "status", "--json")
	if code != exitOK {
		t.Fatalf("status --json exit = %d, want 0", code)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("status --json stdout is not JSON: %v\n%s", err, stdout)
	}
}
