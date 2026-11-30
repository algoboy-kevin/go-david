package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// flatRequirementYAML is a workspace with one draft requirement and no
// features at all: statement, rationale and one criterion are present.
const flatRequirementYAML = `id: R1
title: Draft without features
statement: A minimal statement.
rationale: A minimal rationale.
priority: must
phase: v0.1
state: draft
features: []
needs: []
blocked: false
criteria:
  - id: R1.1
    text: A minimal criterion.
    state: not_run
    evidence_level: none
body: Free prose.
`

// TestRunNextFlatWorkspace drives a features-free workspace through the
// front door: the draft advice asks for no feature link, and once the user
// has approved the requirement next reaches specify (past define).
func TestRunNextFlatWorkspace(t *testing.T) {
	dir := newTestWorkspace(t)
	path := filepath.Join(dir, "docs", "requirements", "R1-flat.yaml")
	writeTestFile(t, path, flatRequirementYAML)
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"next"}, &out, &errb); code != exitOK {
		t.Fatalf("next = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	got := out.String()
	for _, want := range []string{
		"action: define",
		"why: R1 is draft, a statement, rationale and criterion are needed, no pending review blocks it.",
		"steps: Write the statement, rationale and one criterion in docs/requirements/R1-*.yaml; run david validate docs/requirements/R1-flat.yaml.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stdout = %q, want it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "feature link") {
		t.Errorf("stdout = %q, must not demand a feature link", got)
	}

	writeTestFile(t, path, strings.Replace(flatRequirementYAML, "state: draft", "state: approved", 1))
	out.Reset()
	errb.Reset()
	if code := run([]string{"next"}, &out, &errb); code != exitOK {
		t.Fatalf("next after approval = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "action: specify") {
		t.Errorf("stdout = %q, want action: specify past define", out.String())
	}
}

func TestRunNextAdviceAndUsage(t *testing.T) {
	// next is advice: it must answer through the front door with the A8 field
	// set and never fail a workspace that has one draft requirement. The
	// engine's rules are pinned in internal/next; this pins the CLI contract
	// (envelope, exit codes, flag errors) that the engine cannot see.
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), checkRequirementYAML)
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := run([]string{"next"}, &out, &errb); code != exitOK {
		t.Fatalf("next = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	for _, want := range []string{"action: define", "item: R14", "why: ", "read: docs/requirements/R14-a.yaml", "steps: ", "requires_approval: false", "blocked: -"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout = %q, want a line starting %q", out.String(), want)
		}
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--json"}, &out, &errb); code != exitOK {
		t.Fatalf("next --json = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	// The envelope carries the A8 header plus an actions array; the first
	// action's fields are also embedded at the root so a single-action consumer
	// never indexes into the array (pinned as a contract choice, not an accident).
	for _, want := range []string{`"schema":1`, `"command":"next"`, `"ok":true`, `"count":1`, `"actions":[{"action":"define"`, `"action":"define"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("next --json stdout = %q, want %q", out.String(), want)
		}
	}
	if !strings.Contains(out.String(), `"item":"R14 Reconnect on feed drop`) {
		t.Errorf("json item = %q, want the ref and title", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--limit", "x"}, &out, &errb); code != exitUsage {
		t.Fatalf("next --limit x = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errb.String(), "fix: ") {
		t.Errorf("stderr = %q, want a fix line", errb.String())
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"next", "--limit", "0"}, &out, &errb); code != exitUsage {
		t.Fatalf("next --limit 0 = %d, want %d", code, exitUsage)
	}
}
