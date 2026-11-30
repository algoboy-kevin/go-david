package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeWorkspace lays out a throwaway repository with .david, one requirement,
// one feature, one spec and a PRD.md, and returns its root. It is the fixture
// every command-level list test runs in.
func writeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		".git/HEAD":          "ref: refs/heads/main\n",
		".david/config.yaml": "schema_version: 1\nslug: demo\nname: Demo\ndocs_root: docs\n",
		"docs/PRD.md":        "---\nid: PRD\ntitle: Demo PRD\nkind: prd\nstate: current\nsummary: demo\nlinks: []\n---\n\nThe PRD body.\n",
		"docs/requirements/R14-reconnect.yaml": "id: R14\ntitle: Reconnect on feed drop\nstatement: When the feed drops the system shall reconnect.\n" +
			"rationale: Feeds drop.\npriority: must\nphase: v0.2\nstate: draft\nfeatures: [F8]\nneeds: []\nblocked: false\n" +
			"criteria:\n  - id: R14.1\n    text: A drop reconnects within 5s\n    state: not_run\n    evidence_level: none\nbody: \"\"\n",
		"docs/features/F8-reconnect.md": "---\nid: F8\ntitle: Feed reconnect\nlayer: core\nstate: planned\nneeds: []\noptional_needs: []\nspecs: [S4]\nrequirements: [R14]\npaths: []\nblocked: false\n---\n\nFeed reconnect body.\n",
		"docs/specs/S4-contract.md":     "---\nid: S4\ntitle: Reconnect contract\nsummary: Backoff contract.\nstate: approved\nrequirements: [R14]\nneeds: []\npaths: []\nblocked: false\n---\n\nSpec body.\n",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runVerb(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(root)
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestListIsRegistered closes the "unknown command" gap: the verb must come from
// verbs(), not from a direct call, or the shipped binary cannot reach it.
func TestListIsRegistered(t *testing.T) {
	found := false
	for _, v := range verbs() {
		if v.Name == "list" {
			found = true
		}
	}
	if !found {
		t.Fatal("verbs() does not register list")
	}
}

func TestListEndToEnd(t *testing.T) {
	root := writeWorkspace(t)
	code, stdout, stderr := runVerb(t, root, "list")
	if code != exitOK {
		t.Fatalf("list exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if stderr != "" {
		t.Errorf("list stderr = %q, want empty", stderr)
	}
	for _, want := range []string{
		"R14  draft  must  v0.2  Reconnect on feed drop  F:8  S:4  A:0/1\n",
		"F8  planned  core  -  Feed reconnect  needs F:-  R:14  S:4\n",
		"S4  approved  Reconnect contract  R:14  F:8\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("list output is missing %q; got:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "prd") {
		t.Errorf("list printed the PRD.md document (no ID):\n%s", stdout)
	}
}

func TestListExitCodes(t *testing.T) {
	root := writeWorkspace(t)
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"success", []string{"list", "R"}, exitOK},
		{"unknown kind", []string{"list", "X"}, exitUsage},
		{"unknown state", []string{"list", "F", "--state", "draft"}, exitFindings},
		{"bad flag", []string{"list", "--nope"}, exitUsage},
		{"next id without kind", []string{"list", "--next-id"}, exitUsage},
		{"next id", []string{"list", "R", "--next-id"}, exitOK},
		{"json", []string{"list", "--json"}, exitOK},
		{"two positionals", []string{"list", "R", "F"}, exitUsage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stderr := runVerb(t, root, tc.args...)
			if code != tc.want {
				t.Fatalf("%v exit = %d, want %d (stderr %q)", tc.args, code, tc.want, stderr)
			}
		})
	}
}

func TestListNextIDAndJSON(t *testing.T) {
	root := writeWorkspace(t)
	code, stdout, _ := runVerb(t, root, "list", "R", "--next-id")
	if code != exitOK || stdout != "R15\n" {
		t.Fatalf("list R --next-id = (%d, %q), want (0, %q)", code, stdout, "R15\n")
	}

	code, stdout, stderr := runVerb(t, root, "list", "R", "--json")
	if code != exitOK {
		t.Fatalf("list R --json exit = %d (stderr %q)", code, stderr)
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Kind    string `json:"kind"`
		Count   int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("--json is not one JSON object: %v (%q)", err, stdout)
	}
	if env.Schema != 1 || env.Command != "list" || !env.OK || env.Kind != "R" || env.Count != 1 {
		t.Fatalf("envelope = %+v, want schema 1 command list ok R count 1", env)
	}
}

// TestListNeedsWorkspace pins exit 2 outside a repository: "cannot run" is not a
// finding.
func TestListNeedsWorkspace(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := runVerb(t, dir, "list")
	if code != exitUsage {
		t.Fatalf("list outside a repository exit = %d, want 2 (stdout %q stderr %q)", code, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("list outside a repository wrote stdout %q, want empty", stdout)
	}
}
