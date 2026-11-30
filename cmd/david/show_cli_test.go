package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestShowIsRegistered closes the "unreachable verb" gap GD-5 hit: a verb that
// is not in verbs() answers "unknown command" in the shipped binary.
func TestShowIsRegistered(t *testing.T) {
	found := false
	for _, v := range verbs() {
		if v.Name == "show" {
			found = true
		}
	}
	if !found {
		t.Fatal("verbs() does not register show")
	}
}

// TestShowThroughDispatcher runs the verb the way a user does (run, not runShow)
// and pins the exit codes and the output channels at that boundary.
func TestShowThroughDispatcher(t *testing.T) {
	t.Chdir(newShowWorkspace(t))

	tests := []struct {
		name       string
		args       []string
		want       int
		wantStdout string
	}{
		{name: "detail", args: []string{"show", "F8"}, want: exitOK, wantStdout: "F8  planned  core  Feed reconnect\n"},
		{name: "body", args: []string{"show", "F8", "--body"}, want: exitOK, wantStdout: "## Feed\n\nBody line.\n"},
		{name: "section", args: []string{"show", "R14", "--section", "Summary"}, want: exitOK,
			wantStdout: "## Summary\n\nThe client reconnects.\n\n"},
		{name: "criterion", args: []string{"show", "R14.2"}, want: exitOK, wantStdout: "R14.2  passed  Emits one event.\n"},
		{name: "missing ref", args: []string{"show", "R99"}, want: exitFindings,
			wantStdout: "error  unresolved_ref  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != tt.want {
				t.Fatalf("run(%v) = %d, want %d (stdout %q stderr %q)", tt.args, code, tt.want, stdout.String(), stderr.String())
			}
			if !strings.HasPrefix(stdout.String(), tt.wantStdout) {
				t.Errorf("run(%v) stdout = %q, want prefix %q", tt.args, stdout.String(), tt.wantStdout)
			}
		})
	}

	// A finding with --json goes to stdout as one parseable object (A8).
	var stdout, stderr bytes.Buffer
	if code := run([]string{"show", "R99", "--json"}, &stdout, &stderr); code != exitFindings {
		t.Fatalf("show R99 --json = %d, want %d", code, exitFindings)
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
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("finding is not one JSON object: %v (%q)", err, stdout.String())
	}
	if env.Schema != 1 || env.Command != "show" || env.OK || env.Error == nil || env.Error.Code != "unresolved_ref" {
		t.Fatalf("finding envelope = %+v, want schema 1 command show ok=false code unresolved_ref", env)
	}
}

// TestShowReportsLoaderProblems pins that a malformed item file is a finding
// (exit 1) with the file named on stderr, not a silently partial item.
func TestShowReportsLoaderProblems(t *testing.T) {
	dir := newShowWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "specs", "S9-broken.md"),
		"---\nid: S9\ntitle: Broken\nstate: draft\nsummary: x\nnot_a_field: 1\n---\n\nbody\n")
	t.Chdir(dir)

	var stdout, stderr bytes.Buffer
	code := run([]string{"show", "R14"}, &stdout, &stderr)
	if code != exitFindings {
		t.Fatalf("show R14 with a malformed sibling = %d, want %d (stdout %q stderr %q)", code, exitFindings, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "S9-broken.md") {
		t.Errorf("stderr does not name the malformed file: %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a loader finding", stdout.String())
	}
}
