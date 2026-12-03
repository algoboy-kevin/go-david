package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/output"
)

// This harness is deliberately driven by the cobra root. The cases below only
// say how to invoke a verb and which recorded file pins it; they are not the
// source of the verb list. A verb added to newRootCmd() without a --json flag,
// a contract file or a scenario fails TestReadVerbsAreEnumeratedFromRoot.
// nonReadVerbs are the commands the A8 read envelope does not cover: the ones
// that WRITE (init, new, hook, set, pass, evidence), help and completion, and
// gate, whose --json is S1's verdict object. Classify a new command here.
var nonReadVerbs = map[string]bool{
	"init": true, "new": true, "hook": true, "set": true, "pass": true, "evidence": true, "gate": true, "help": true, "completion": true,
}

// contractRoot is captured before any t.Chdir: runContract changes the process
// working directory to each fixture workspace.
var contractRoot, _ = filepath.Abs(filepath.Join("..", ".."))

type contractCase struct {
	fixture  string
	args     []string
	golden   string // relative to testdata/golden; empty when no golden exists
	wantCode int
}

var contractCases = map[string]contractCase{
	"check":    {"empty", []string{"check"}, "check/clean.txt", exitOK},
	"doctor":   {"empty", []string{"doctor"}, "contract/doctor.txt", exitOK},
	"graph":    {"graph", []string{"graph"}, "graph/small.txt", exitOK},
	"list":     {"list", []string{"list", "R"}, "list/list-R.txt", exitOK},
	"next":     {"empty", []string{"next"}, "next/done.txt", exitOK},
	"review":   {"empty", []string{"review"}, "review/empty.txt", exitOK},
	"show":     {"empty", []string{"show", "R99"}, "show/missing-ref.txt", exitFindings},
	"status":   {"empty", []string{"status"}, "contract/status.txt", exitOK},
	"sync":     {"empty", []string{"sync", "--cards", "-"}, "sync/empty.txt", exitOK},
	"trace":    {"trace", []string{"trace", "R14"}, "trace/nested.txt", exitOK},
	"validate": {"validate", []string{"validate", "docs/requirements/R14-ok.yaml"}, "validate/valid.txt", exitOK},
	// version prints build metadata, so there is no stable text golden.
	"version": {"empty", []string{"version"}, "", exitOK},
}

const contractFeature = `---
id: %s
title: %s
layer: core
state: planned
needs: [%s]
optional_needs: []
specs: [%s]
requirements: []
paths: [%s]
blocked: false
---

Body.
`

const contractRequirement = `id: R14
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
    state: %s
%s
    evidence_level: none
body: ""
`

const contractSecondRequirement = `id: R20
title: Second requirement
statement: Second statement.
rationale: Second rationale.
priority: should
phase: ""
state: approved
features: []
needs: []
blocked: false
criteria:
  - id: R20.1
    text: First criterion.
    state: passed
    evidence: '"x" -- docs/x.go:1'
    evidence_level: none
  - id: R20.2
    text: Second criterion.
    state: passed
    evidence: '"y" -- docs/x.go:2'
    evidence_level: none
body: ""
`

const contractSpec = `---
id: S4
title: Reconnect contract
summary: Backoff contract.
state: approved
requirements: [R14]
needs: []
paths: [%s]
blocked: false
---

Spec body.
`

const evidenceLine = `    evidence: '"x" -- internal/net/reconnect.go:41'`

// contractWorkspace builds the fixture named by a scenario case. Every
// fixture starts from newTestWorkspace, so the workspace shape is the same one
// the command-level tests use.
func contractWorkspace(t *testing.T, kind string) string {
	t.Helper()
	root := newTestWorkspace(t)
	// A realistic workspace has a current AGENTS.md managed block: without one,
	// check reports agents_block_missing (A11) and every contract golden below
	// would pin that warning instead of the verb's own output.
	writeTestFile(t, filepath.Join(root, "AGENTS.md"), currentAgentsFile())
	switch kind {
	case "graph":
		titles := map[int]string{
			1: "Projects and store", 2: "Entities and validation",
			3: "Links and feature graph", 4: "Trace, next, lint and PRD scan",
		}
		needs := map[int]string{1: "", 2: "F1", 3: "F1", 4: "F2,F3"}
		for n := 1; n <= 4; n++ {
			writeTestFile(t, filepath.Join(root, "docs", "features", fmt.Sprintf("F%d-f%d.md", n, n)),
				fmt.Sprintf(contractFeature, fmt.Sprintf("F%d", n), titles[n], needs[n], "", ""))
		}
	case "list":
		writeTestFile(t, filepath.Join(root, "docs", "requirements", "R14-reconnect.yaml"),
			fmt.Sprintf(contractRequirement, "not_run", ""))
		writeTestFile(t, filepath.Join(root, "docs", "requirements", "R20-second.yaml"), contractSecondRequirement)
		writeTestFile(t, filepath.Join(root, "docs", "features", "F8-reconnect.md"),
			fmt.Sprintf(contractFeature, "F8", "Feed reconnect", "", "S4", ""))
		writeTestFile(t, filepath.Join(root, "docs", "specs", "S4-contract.md"), fmt.Sprintf(contractSpec, ""))
	case "trace":
		writeTestFile(t, filepath.Join(root, "docs", "requirements", "R14-reconnect.yaml"),
			fmt.Sprintf(contractRequirement, "passed", evidenceLine))
		writeTestFile(t, filepath.Join(root, "docs", "features", "F8-reconnect.md"),
			fmt.Sprintf(contractFeature, "F8", "Feed reconnect", "", "S4", "internal/net/reconnect.go"))
		writeTestFile(t, filepath.Join(root, "docs", "specs", "S4-contract.md"),
			fmt.Sprintf(contractSpec, "internal/net/reconnect.go"))
	case "validate":
		writeTestFile(t, filepath.Join(root, "docs", "requirements", "R14-ok.yaml"),
			fmt.Sprintf(contractRequirement, "not_run", ""))
	}
	return root
}

// contractVerbs is the enumeration: the root command, not contractCases.
func contractVerbs(t *testing.T) []string {
	t.Helper()
	root := newRootCmd(io.Discard, io.Discard)
	names := make([]string, 0)
	for _, cmd := range root.Commands() {
		if !nonReadVerbs[cmd.Name()] {
			names = append(names, cmd.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("cobra root has no commands")
	}
	return names
}

func runContract(t *testing.T, tc contractCase, extra ...string) (int, string, string) {
	t.Helper()
	root := contractWorkspace(t, tc.fixture)
	// sync reads cards from stdin; other verbs ignore it. A fresh reader is
	// needed for every invocation because --cards - consumes it once.
	previous := cliStdin
	cliStdin = strings.NewReader(`{"schema":1,"cards":[]}`)
	t.Cleanup(func() { cliStdin = previous })
	args := append(append([]string{}, tc.args...), extra...)
	return runVerb(t, root, args...)
}

func readFixture(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(contractRoot, "testdata", rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func TestReadVerbsAreEnumeratedFromRoot(t *testing.T) {
	for _, name := range contractVerbs(t) {
		t.Run(name, func(t *testing.T) {
			root := newRootCmd(io.Discard, io.Discard)
			found, _, err := root.Find([]string{name})
			if err != nil || found == nil || found.Name() != name {
				t.Fatalf("cobra root lost verb %s: %v", name, err)
			}
			if found.Flags().Lookup("json") == nil {
				t.Fatalf("verb %s has no --json flag", name)
			}
			if _, ok := contractCases[name]; !ok {
				t.Fatalf("verb %s is on the root but has no contract scenario", name)
			}
			readFixture(t, "contract/"+name+".json")
		})
	}
}

func TestTextMatchesGolden(t *testing.T) {
	for _, name := range contractVerbs(t) {
		t.Run(name, func(t *testing.T) {
			tc := contractCases[name]
			code, stdout, stderr := runContract(t, tc)
			if code != tc.wantCode {
				t.Fatalf("%v exit = %d, want %d (stdout %q stderr %q)", tc.args, code, tc.wantCode, stdout, stderr)
			}
			if tc.golden == "" {
				if strings.Count(stdout, "\n") != 1 || !strings.HasPrefix(stdout, "david ") {
					t.Errorf("version text = %q, want one line starting 'david '", stdout)
				}
				return
			}
			if got, want := stdout, readFixture(t, "golden/"+tc.golden); got != want {
				t.Errorf("%v text = %q, want golden %q", tc.args, got, want)
			}
		})
	}
}

// normalizeVersion drops build metadata that legitimately changes between
// machines and commits; the remaining fields are the version contract.
func normalizeVersion(t *testing.T, data []byte) []byte {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("version JSON: %v", err)
	}
	for _, key := range []string{"version", "commit", "go", "modified"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("version JSON has no %q field: %s", key, data)
		}
		delete(fields, key)
	}
	out, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("normalize version: %v", err)
	}
	return out
}

func TestJSONMatchesContract(t *testing.T) {
	for _, name := range contractVerbs(t) {
		t.Run(name, func(t *testing.T) {
			tc := contractCases[name]
			code, stdout, stderr := runContract(t, tc, "--json")
			if code != tc.wantCode {
				t.Fatalf("%v --json exit = %d, want %d (stdout %q stderr %q)", tc.args, code, tc.wantCode, stdout, stderr)
			}
			if strings.Count(stdout, "\n") != 1 || !strings.HasSuffix(stdout, "\n") {
				t.Fatalf("%v --json = %q, want one newline-terminated JSON object", tc.args, stdout)
			}
			line := []byte(strings.TrimSuffix(stdout, "\n"))
			if err := output.CheckEnvelope(line, name); err != nil {
				t.Fatalf("%v --json envelope: %v (%s)", tc.args, err, line)
			}
			_, fields, err := output.DecodeEnvelope(line)
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
			if raw, ok := fields["error"]; ok {
				if err := output.ValidateFinding(raw); err != nil {
					t.Errorf("%s finding shape: %v", name, err)
				}
			}
			want := readFixture(t, "contract/"+name+".json")
			got, expected := string(line), strings.TrimSuffix(want, "\n")
			if name == "version" {
				got = string(normalizeVersion(t, line))
				expected = string(normalizeVersion(t, []byte(expected)))
			}
			if got != expected {
				t.Errorf("%v --json = %s, want contract %s", tc.args, got, expected)
			}
		})
	}
}

// TestBuilderReplaysContractBytes proves the shared builder can stand in for
// a verb's own renderer. list and graph are the two known exceptions: their
// current renderers emit alphabetically sorted fields, which the builder's
// canonical header order cannot reproduce byte for byte without moving their
// recorded golden bytes. version's fixture is normalized to sorted keys, so
// it is skipped too (see testdata/contract/notes.md).
func TestBuilderReplaysContractBytes(t *testing.T) {
	for _, name := range contractVerbs(t) {
		t.Run(name, func(t *testing.T) {
			want := strings.TrimSuffix(readFixture(t, "contract/"+name+".json"), "\n")
			if name == "version" {
				want = string(normalizeVersion(t, []byte(want)))
			}
			if name == "list" || name == "graph" || name == "version" {
				return // sorted or normalized fixtures; header decode is checked above
			}
			fields, err := output.Fields([]byte(want))
			if err != nil {
				t.Fatalf("Fields(%s): %v", name, err)
			}
			h, _, err := output.DecodeEnvelope([]byte(want))
			if err != nil {
				t.Fatalf("DecodeEnvelope(%s): %v", name, err)
			}
			var finding any
			payload := make([]output.Field, 0, len(fields))
			for _, f := range fields {
				if f.Name == "error" {
					finding = f.Value
				} else {
					payload = append(payload, f)
				}
			}
			got, err := output.BuildEnvelope(h.Command, h.OK, finding, payload...)
			if err != nil {
				t.Fatalf("BuildEnvelope(%s): %v", name, err)
			}
			if string(got) != want {
				t.Errorf("%s replay = %s, want %s", name, got, want)
			}
		})
	}
}
