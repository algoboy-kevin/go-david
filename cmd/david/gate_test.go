package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// gateConfig makes both tracker statuses sync calls active, so candidate
// filtering is the same rule in every test.
const gateConfig = `schema_version: 1
slug: gate
name: gate
docs_root: docs
release_branch: main
active_card_statuses:
  running: active
  todo: active
approval_gates: []
phases: []
agents_md: AGENTS.md
`

// gateCriteria renders one criterion. A passed or waived criterion must carry
// evidence check can resolve, so both point at PROOF.md line 1.
func gateCriteria(id, state string) string {
	evidence, level := "", "none"
	if state == "passed" || state == "waived" {
		evidence = "\n    evidence: '\"gate proof\" -- proof.txt:1'"
		level = "unit"
	}
	return "criteria:\n  - id: " + id + ".1\n" +
		"    text: The client reconnects within five seconds.\n" +
		"    state: " + state + evidence + "\n" +
		"    evidence_level: " + level + "\n"
}

// gateRequirement renders one requirement whose criteria block the test picks.
func gateRequirement(id, phase, criteria string) string {
	return `id: ` + id + `
title: Reconnect on feed drop
statement: The client reconnects when the socket drops.
rationale: A dropped feed silently stops updates.
priority: must
phase: ` + phase + `
state: draft
features: []
needs: []
blocked: false
` + criteria + `body: |
  ## Statement

  What the system must do.

  ## Rationale

  Why this requirement exists.

  ## Acceptance

  How this requirement will be proven.
`
}

// gateWorkspace is a git-rooted workspace with the gate config and the test's
// own requirement files. It changes the process working directory, as the
// other in-process CLI tests do.
func gateWorkspace(t *testing.T, requirements map[string]string) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), gateConfig)
	writeTestFile(t, filepath.Join(dir, "proof.txt"), "gate proof\n")
	for name, body := range requirements {
		writeTestFile(t, filepath.Join(dir, "docs", "requirements", name), body)
	}
	t.Chdir(dir)
	return dir
}

func runGateForTest(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	var in *strings.Reader
	if stdin != "" {
		in = strings.NewReader(stdin)
	}
	code := runGate(args, &out, &errb, in)
	return code, out.String(), errb.String()
}

// TestGateMergeNamesNotRunCriterion is acceptance 1: a phase whose criterion
// is not_run exits 1 naming it, and exits 0 once it is passed.
func TestGateMergeNamesNotRunCriterion(t *testing.T) {
	dir := gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0")
	if code != exitFindings {
		t.Fatalf("gate = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	for _, want := range []string{"R14.1: criterion is not_run", "fix: ", "gate: not accepted (1 findings)"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	}

	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-reconnect.yaml"),
		gateRequirement("R14", "v1.2.0", gateCriteria("R14", "passed")))
	code, out, errb = runGateForTest(t, "", "--phase", "v1.2.0")
	if code != exitOK {
		t.Fatalf("gate after pass = %d, want %d (stdout %q stderr %q)", code, exitOK, out, errb)
	}
	if !strings.Contains(out, "gate: accepted") {
		t.Errorf("stdout = %q, want the accepted line", out)
	}
}

// TestGateWaivedOptOut is acceptance 2: waived is satisfied and counted, and
// --no-waived turns it into a gate_waived finding.
func TestGateWaivedOptOut(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "waived")),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0", "--json")
	if code != exitOK {
		t.Fatalf("gate waived = %d, want %d (stdout %q stderr %q)", code, exitOK, out, errb)
	}
	var v gateVerdict
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("verdict JSON: %v (%s)", err, out)
	}
	if !v.Accepted || v.Counts.CriteriaWaived != 1 || v.Counts.CriteriaPassed != 0 {
		t.Errorf("waived verdict = %+v, want accepted with 1 waived", v)
	}

	code, out, errb = runGateForTest(t, "", "--phase", "v1.2.0", "--no-waived")
	if code != exitFindings {
		t.Fatalf("gate --no-waived = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	for _, want := range []string{"R14.1: criterion is waived and --no-waived was given", "gate: not accepted (1 findings)"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	}
}

// TestGateUnknownPhase is acceptance 3: a phase no requirement names is one
// finding and exit 1, never a crash or a silent pass.
func TestGateUnknownPhase(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "passed")),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "9.9.9", "--json")
	if code != exitFindings {
		t.Fatalf("gate 9.9.9 = %d, want %d (stderr %q)", code, exitFindings, errb)
	}
	var v gateVerdict
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("verdict JSON: %v (%s)", err, out)
	}
	if len(v.Findings) != 1 || v.Findings[0].Code != "gate_no_requirements" || v.Findings[0].Ref != "9.9.9" {
		t.Errorf("findings = %+v, want one gate_no_requirements on 9.9.9", v.Findings)
	}
	if v.Counts.Requirements != 0 {
		t.Errorf("requirements = %d, want 0", v.Counts.Requirements)
	}
}

// TestGateDispatchCards is acceptance 4: dispatch names an uncited candidate,
// accepts a fully cited board, and never requires criteria to be passed.
func TestGateDispatchCards(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
	})

	uncited := `[{"id":"c1","status":"running","body":"product: R14"},{"id":"c2","status":"running","body":"no link"}]`
	code, out, errb := runGateForTest(t, uncited, "--phase", "v1.2.0", "--mode", "dispatch", "--cards", "-")
	if code != exitFindings {
		t.Fatalf("dispatch = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if !strings.Contains(out, "c2: candidate card cites no product item") {
		t.Errorf("stdout = %q, want c2 named as uncited", out)
	}

	cited := `[{"id":"c1","status":"running","body":"product: R14"},{"id":"c2","status":"todo","body":"product: R14"}]`
	code, out, errb = runGateForTest(t, cited, "--phase", "v1.2.0", "--mode", "dispatch", "--cards", "-", "--json")
	if code != exitOK {
		t.Fatalf("dispatch all cited = %d, want %d (stdout %q stderr %q)", code, exitOK, out, errb)
	}
	var v gateVerdict
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("verdict JSON: %v (%s)", err, out)
	}
	if !v.Accepted || v.Counts.CardsTotal != 2 || v.Counts.CardsCited != 2 {
		t.Errorf("verdict = %+v, want accepted with 2/2 cards", v)
	}
	if v.Counts.CriteriaNotPassed != 1 {
		t.Errorf("criteria_not_passed = %d, want 1 (dispatch must not demand passed criteria)", v.Counts.CriteriaNotPassed)
	}
}

// TestGateDispatchRefs pins the two citation findings beyond "uncited": an
// unknown ref and a requirement with no criteria.
func TestGateDispatchRefs(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
		"R15-empty.yaml":     gateRequirement("R15", "v1.2.0", "criteria: []\n"),
	})

	board := `[{"id":"c1","status":"running","body":"product: R99"},{"id":"c2","status":"running","body":"product: R15"}]`
	code, out, errb := runGateForTest(t, board, "--phase", "v1.2.0", "--mode", "dispatch", "--cards", "-")
	if code != exitFindings {
		t.Fatalf("dispatch = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	for _, want := range []string{
		"c1: cites unknown item R99",
		"c2: cites R15, which has no criteria",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	}
}

// TestGateJSONIsSchemaOne is acceptance 6a: --json is one schema:1 verdict with
// the same counts and findings, and the same exit code, as text.
func TestGateJSONIsSchemaOne(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
	})

	textCode, textOut, _ := runGateForTest(t, "", "--phase", "v1.2.0")
	jsonCode, jsonOut, errb := runGateForTest(t, "", "--phase", "v1.2.0", "--json")
	if textCode != jsonCode {
		t.Fatalf("text exit %d, json exit %d", textCode, jsonCode)
	}
	if strings.Count(jsonOut, "\n") != 1 || !strings.HasSuffix(jsonOut, "\n") {
		t.Fatalf("--json = %q, want one newline-terminated object", jsonOut)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(jsonOut), &raw); err != nil {
		t.Fatalf("schema 1 JSON: %v (%s %q)", err, jsonOut, errb)
	}
	for _, key := range []string{"schema", "phase", "mode", "accepted", "counts", "findings"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("JSON has no %q: %s", key, jsonOut)
		}
	}
	var v gateVerdict
	if err := json.Unmarshal([]byte(jsonOut), &v); err != nil {
		t.Fatal(err)
	}
	if v.Schema != 1 || v.Phase != "v1.2.0" || v.Mode != "merge" || v.Accepted || len(v.Findings) != 1 {
		t.Errorf("verdict = %+v", v)
	}
	if v.Counts.Requirements != 1 || v.Counts.CriteriaTotal != 1 || v.Counts.CriteriaNotPassed != 1 {
		t.Errorf("counts = %+v", v.Counts)
	}
	if v.Findings[0].Code != "gate_criterion_not_passed" || v.Findings[0].Ref != "R14.1" {
		t.Errorf("finding = %+v", v.Findings[0])
	}
	if !strings.Contains(textOut, "gate: not accepted (1 findings)") {
		t.Errorf("text = %q", textOut)
	}
}

// TestGateGitHubAnnotations is acceptance 6b: one ::error per finding, the
// item's file, and no line, as S1 fixes the annotation shape.
func TestGateGitHubAnnotations(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0", "--format", "github")
	if code != exitFindings {
		t.Fatalf("github = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	wantPrefix := "::error file=docs/requirements/R14-reconnect.yaml::R14.1 criterion is not_run; fix: "
	if !strings.HasPrefix(out, wantPrefix) {
		t.Errorf("annotation = %q, want prefix %q", out, wantPrefix)
	}
	if strings.Contains(out, "line=") {
		t.Errorf("annotation = %q, must not carry a line", out)
	}

	board := `[{"id":"c2","status":"running","body":"no link"}]`
	code, out, errb = runGateForTest(t, board, "--phase", "v1.2.0", "--mode", "dispatch", "--cards", "-", "--format", "github")
	if code != exitFindings {
		t.Fatalf("github dispatch = %d, want %d (stderr %q)", code, exitFindings, errb)
	}
	if !strings.Contains(out, "::error::c2 candidate card cites no product item") {
		t.Errorf("annotation = %q, want the file-less card form", out)
	}
}

// TestGateCannotRun pins the exit-2 cases S1 names.
func TestGateCannotRun(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "not_run")),
	})
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing phase", args: nil},
		{name: "unknown mode", args: []string{"--phase", "v1.2.0", "--mode", "release"}},
		{name: "dispatch without cards", args: []string{"--phase", "v1.2.0", "--mode", "dispatch"}},
		{name: "unreadable cards", args: []string{"--phase", "v1.2.0", "--mode", "dispatch", "--cards", "missing.json"}},
		{name: "unknown format", args: []string{"--phase", "v1.2.0", "--format", "jsonl"}},
		{name: "positional", args: []string{"--phase", "v1.2.0", "extra"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errb := runGateForTest(t, "", tt.args...)
			if code != exitUsage {
				t.Fatalf("gate %v = %d, want %d (stdout %q stderr %q)", tt.args, code, exitUsage, out, errb)
			}
			if !strings.Contains(errb, "fix: ") {
				t.Errorf("stderr = %q, want a fix line", errb)
			}
		})
	}
}

// TestGateReportsValidateAndCheckFindings proves gate composes the existing
// validate and check paths instead of only reading criteria.
func TestGateReportsValidateAndCheckFindings(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "passed")),
		"R16-broken.yaml":    "id: R16\nstate: finished\n",
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0")
	if code != exitFindings {
		t.Fatalf("gate = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if !strings.Contains(out, `docs/requirements/R16-broken.yaml: value "finished" not allowed`) {
		t.Errorf("stdout = %q, want the validate problem on R16", out)
	}
}

// TestGateStrictTurnsWarningsIntoFindings covers merge condition 5's --strict
// half: the missing AGENTS.md block is a warning, so plain gate accepts and
// --strict does not.
// TestGateRegistrationFindings covers both registration holes R34.2 names: a
// requirement with no criteria, and a phase no requirement names.
func TestGateRegistrationFindings(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-empty.yaml": gateRequirement("R14", "v1.2.0", "criteria: []\n"),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0", "--json")
	if code != exitFindings {
		t.Fatalf("gate on a criteria-less requirement = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	var v gateVerdict
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("verdict JSON: %v (%s)", err, out)
	}
	if len(v.Findings) != 1 || v.Findings[0].Code != "gate_no_criteria" || v.Findings[0].Ref != "R14" {
		t.Errorf("findings = %+v, want one gate_no_criteria on R14", v.Findings)
	}

	code, out, errb = runGateForTest(t, "", "--phase", "9.9.9", "--json")
	if code != exitFindings {
		t.Fatalf("gate on an unknown phase = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("verdict JSON: %v (%s)", err, out)
	}
	if len(v.Findings) != 1 || v.Findings[0].Code != "gate_no_requirements" || v.Findings[0].Ref != "9.9.9" {
		t.Errorf("findings = %+v, want one gate_no_requirements on 9.9.9", v.Findings)
	}
}

// TestGateStrictTurnsWarningsIntoFindings covers merge condition 5's --strict
// half: the missing AGENTS.md block is a warning, so plain gate accepts and
// --strict does not.
func TestGateStrictTurnsWarningsIntoFindings(t *testing.T) {
	gateWorkspace(t, map[string]string{
		"R14-reconnect.yaml": gateRequirement("R14", "v1.2.0", gateCriteria("R14", "passed")),
	})

	code, out, errb := runGateForTest(t, "", "--phase", "v1.2.0")
	if code != exitOK {
		t.Fatalf("gate = %d, want %d (stdout %q stderr %q)", code, exitOK, out, errb)
	}
	code, out, errb = runGateForTest(t, "", "--phase", "v1.2.0", "--strict")
	if code != exitFindings {
		t.Fatalf("gate --strict = %d, want %d (stdout %q stderr %q)", code, exitFindings, out, errb)
	}
	if !strings.Contains(out, "agents_block_missing") {
		t.Errorf("stdout = %q, want a check warning as a finding", out)
	}
}
