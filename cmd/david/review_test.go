package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture is deliberately out of order on disk so the verb's ordering,
// not the loader's, decides the queue. REV1 (low) blocks both R14 and REV3,
// so it also exercises the detail view's "blocked by" line.
const reviewREV1 = `---
id: REV1
title: Timing question
type: question
severity: low
state: pending
requires_user_approval: true
options: []
recommendation: ""
blocks: [R14, REV3]
related: []
summary: When should reconnect happen?
---

## Question

What the owner must answer.
`

const reviewREV2 = `---
id: REV2
title: Assumed latency
type: assumption
severity: medium
state: approved
requires_user_approval: false
options: []
recommendation: ""
blocks: [R99]
related: []
decision: accept
summary: Latency stays under a second.
---

## Decision

Recorded.
`

const reviewREV3 = `---
id: REV3
title: Scope change
type: scope_change
severity: high
state: pending
requires_user_approval: true
options:
  - label: option-a
    summary: Keep the original scope.
  - label: option-b
    summary: Take the new scope.
recommendation: option-b
blocks: [R20]
related: [R14]
summary: The owner must choose.
---

## Question

Which scope ships.
`

const reviewREV5 = `---
id: REV5
title: Later risk
type: risk
severity: medium
state: deferred
requires_user_approval: true
options: []
recommendation: ""
blocks: [R30]
related: []
revisit: after v0.2
summary: Revisit after the release.
---

## Risk

Check later.
`

func newReviewWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV3-scope.md"), reviewREV3)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV1-timing.md"), reviewREV1)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV2-latency.md"), reviewREV2)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV5-later.md"), reviewREV5)
	return dir
}

// newEmptyReviewWorkspace has a review, but no pending one, so the queue is
// empty while the pending filter is still exercised.
func newEmptyReviewWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV2-latency.md"), reviewREV2)
	return dir
}

func readReviewGolden(t *testing.T, goldenDir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(goldenDir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestRunReviewGoldens compares the verb's stdout with the golden files. The
// verb is called at its I/O entry point: cli.go registration belongs to the
// parent card, so a dispatcher-based test would see "unknown command" here.
func TestRunReviewGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "review"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(newReviewWorkspace(t))
	tests := []struct {
		name string
		args []string
	}{
		{name: "queue.txt", args: nil},
		{name: "detail.txt", args: []string{"REV3"}},
		{name: "queue.json", args: []string{"--json"}},
		{name: "detail.json", args: []string{"REV3", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := runReview(tt.args, &out, &errb)
			if code != exitOK {
				t.Fatalf("review %v = %d, want %d (stdout %q stderr %q)", tt.args, code, exitOK, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readReviewGolden(t, goldenDir, tt.name)
			if got := out.String(); got != want {
				t.Errorf("review %v stdout:\n got %q\nwant %q (golden %s)", tt.args, got, want, filepath.Join(goldenDir, tt.name))
			}
		})
	}
}

func TestRunReviewEmptyQueueGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "review"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(newEmptyReviewWorkspace(t))
	tests := []struct {
		name string
		args []string
	}{
		{name: "empty.txt", args: nil},
		{name: "empty.json", args: []string{"--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := runReview(tt.args, &out, &errb); code != exitOK {
				t.Fatalf("review %v = %d, want %d (stderr %q)", tt.args, code, exitOK, errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readReviewGolden(t, goldenDir, tt.name)
			if got := out.String(); got != want {
				t.Errorf("review %v stdout:\n got %q\nwant %q (golden %s)", tt.args, got, want, filepath.Join(goldenDir, tt.name))
			}
		})
	}
}

func TestRunReviewExitCodes(t *testing.T) {
	t.Chdir(newReviewWorkspace(t))
	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "queue", args: nil, want: exitOK},
		{name: "detail", args: []string{"REV3"}, want: exitOK},
		{name: "unknown ref", args: []string{"REV9"}, want: exitFindings},
		{name: "unknown ref json", args: []string{"REV9", "--json"}, want: exitFindings},
		{name: "wrong kind", args: []string{"R14"}, want: exitFindings},
		{name: "bad flag", args: []string{"--nope"}, want: exitUsage},
		{name: "two refs", args: []string{"REV1", "REV3"}, want: exitUsage},
		{name: "help", args: []string{"--help"}, want: exitOK},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := runReview(tt.args, &out, &errb); got != tt.want {
				t.Errorf("review %v = %d, want %d (stdout %q stderr %q)", tt.args, got, tt.want, out.String(), errb.String())
			}
		})
	}

	var out, errb bytes.Buffer
	if code := runReview([]string{"REV9"}, &out, &errb); code != exitFindings || !strings.HasPrefix(out.String(), "error  unresolved_ref") {
		t.Fatalf("unknown ref = (%d, %q, %q), want a compact text finding", code, out.String(), errb.String())
	}
	out.Reset()
	if code := runReview([]string{"REV9", "--json"}, &out, &errb); code != exitFindings {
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
	if env.Schema != 1 || env.Command != "review" || env.OK || env.Error == nil || env.Error.Code != "unresolved_ref" || env.Error.Fix == "" {
		t.Fatalf("finding envelope = %+v, want schema 1 command review ok=false code unresolved_ref with a fix", env)
	}

	// No workspace is exit 2, with the diagnostic on stderr and stdout empty.
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(empty)
	out.Reset()
	errb.Reset()
	if got := runReview([]string{"REV3"}, &out, &errb); got != exitUsage {
		t.Errorf("review without a workspace = %d, want %d", got, exitUsage)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("no-workspace channels: stdout %q stderr %q", out.String(), errb.String())
	}
}

// TestReviewDetailNeedsLine pins the unmet-condition line on a non-pending
// item, which the pending-item golden cannot show.
func TestReviewDetailNeedsLine(t *testing.T) {
	dir := newReviewWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV4-open.md"), `---
id: REV4
title: Open decision
type: decision
severity: medium
state: approved
requires_user_approval: false
options: []
recommendation: ""
blocks: []
related: []
summary: Not decided yet.
---

## Decision

Empty.
`)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runReview([]string{"REV4"}, &out, &errb); code != exitOK {
		t.Fatalf("review REV4 = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.Contains(out.String(), "needs: a decision\n") {
		t.Errorf("detail view = %q, want a 'needs: a decision' line", out.String())
	}
}

// TestReviewReportsLoaderProblems pins that a malformed sibling file is a
// finding (exit 1), names the file on stderr and leaves stdout empty.
func TestReviewReportsLoaderProblems(t *testing.T) {
	dir := newReviewWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "reviews", "REV9-broken.md"),
		"---\nid: REV9\ntitle: Broken\nstate: pending\nnot_a_field: 1\n---\n\nbody\n")
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runReview(nil, &out, &errb); code != exitFindings {
		t.Fatalf("review with a malformed sibling = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "REV9-broken.md") {
		t.Errorf("stderr does not name the malformed file: %q", errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a loader finding", out.String())
	}
}

// TestReviewVerbAdapter exercises the exact RunExit adapter the parent
// registers in cli.go, without changing registration in this card.
func TestReviewVerbAdapter(t *testing.T) {
	t.Chdir(newReviewWorkspace(t))
	var out, errb bytes.Buffer
	if code := runReviewExit(env{Stdout: &out, Stderr: &errb}, []string{"REV3"}); code != exitOK {
		t.Fatalf("runReviewExit = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.HasPrefix(out.String(), "REV3  pending  high  Scope change  blocks R20  recommend: option-b\n") {
		t.Fatalf("runReviewExit stdout = %q", out.String())
	}
}
