package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// graphMD builds one feature file. The front matter is deliberately minimal:
// graph only reads id, title, needs and optional_needs from the shared loader.
func graphMD(id, title string, needs, optional []string) string {
	return fmt.Sprintf("---\nid: %s\ntitle: %s\nlayer: core\nstate: planned\nneeds: [%s]\noptional_needs: [%s]\n---\n# Body\n",
		id, title, strings.Join(needs, ", "), strings.Join(optional, ", "))
}

// newGraphWorkspace is a diamond: F1 -> F2, F1 -> F3, F2 -> F4, F3 -> F4.
// Two longest paths tie, so the critical path must pick F1, F2, F4.
func newGraphWorkspace(t *testing.T) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F1-projects.md"),
		graphMD("F1", "Projects and store", nil, nil))
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F2-entities.md"),
		graphMD("F2", "Entities and validation", []string{"F1"}, nil))
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F3-links.md"),
		graphMD("F3", "Links and feature graph", []string{"F1"}, nil))
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F4-trace.md"),
		graphMD("F4", "Trace, next, lint and PRD scan", []string{"F2", "F3"}, nil))
	return dir
}

func readGraphCmdGolden(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// runGraphCommand uses the dispatcher once the parent registers `graph` in
// cli.go. This worktree may not edit cli.go, so until that registration lands
// it calls runGraph directly — the same function the parent registers. The
// assertions below are identical on both paths.
func runGraphCommand(t *testing.T, args []string, stdout, stderr io.Writer) int {
	t.Helper()
	for _, v := range verbs() {
		if v.Name == "graph" {
			return run(append([]string{"graph"}, args...), stdout, stderr)
		}
	}
	return runGraph(args, stdout, stderr)
}

func TestRunGraphGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "graph"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(newGraphWorkspace(t))
	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "small.txt", args: nil, code: exitOK},
		{name: "critical-small.txt", args: []string{"--critical"}, code: exitOK},
		{name: "json.txt", args: []string{"--json"}, code: exitOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := runGraphCommand(t, tt.args, &out, &errb)
			if code != tt.code {
				t.Fatalf("graph %v = %d, want %d (stdout %q stderr %q)", tt.args, code, tt.code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			want := readGraphCmdGolden(t, goldenDir, tt.name)
			if got := out.String(); got != want {
				t.Errorf("graph %v stdout:\n got %q\nwant %q", tt.args, got, want)
			}
		})
	}
}

// TestRunGraphCycleFinding pins the cycle refusal: stdout carries one finding
// with the fix, stderr stays empty, and the exit code is 1.
func TestRunGraphCycleFinding(t *testing.T) {
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F1-a.md"), graphMD("F1", "First", []string{"F2"}, nil))
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F2-b.md"), graphMD("F2", "Second", []string{"F1"}, nil))
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "graph"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	for _, tt := range []struct {
		name string
		args []string
		code int
	}{
		{name: "cycle.txt", args: nil, code: exitFindings},
		{name: "cycle-json.txt", args: []string{"--json"}, code: exitFindings},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := runGraphCommand(t, tt.args, &out, &errb); code != tt.code {
				t.Fatalf("graph %v = %d, want %d (stdout %q stderr %q)", tt.args, code, tt.code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errb.String())
			}
			if want := readGraphCmdGolden(t, goldenDir, tt.name); out.String() != want {
				t.Errorf("graph %v stdout:\n got %q\nwant %q", tt.args, out.String(), want)
			}
		})
	}
}

func TestRunGraphExitCodes(t *testing.T) {
	dir := newGraphWorkspace(t)
	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "success", args: nil, want: exitOK},
		{name: "critical", args: []string{"--critical"}, want: exitOK},
		{name: "json", args: []string{"--json"}, want: exitOK},
		{name: "help", args: []string{"--help"}, want: exitOK},
		{name: "bad flag", args: []string{"--nope"}, want: exitUsage},
		{name: "positional argument", args: []string{"F1"}, want: exitUsage},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(dir)
			var out, errb bytes.Buffer
			if got := runGraphCommand(t, tt.args, &out, &errb); got != tt.want {
				t.Errorf("graph %v = %d, want %d (stdout %q stderr %q)", tt.args, got, tt.want, out.String(), errb.String())
			}
		})
	}

	// No workspace (a .git directory but no .david/config.yaml) is exit 2.
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(empty)
	var out, errb bytes.Buffer
	if got := runGraphCommand(t, nil, &out, &errb); got != exitUsage {
		t.Errorf("graph without a workspace = %d, want %d", got, exitUsage)
	}
	if out.Len() != 0 || errb.Len() == 0 {
		t.Errorf("no-workspace channels: stdout %q stderr %q", out.String(), errb.String())
	}
}

// TestRunGraphLoaderProblem mirrors show.go: a malformed item file is a
// finding on stderr with the file named and nothing at all on stdout.
func TestRunGraphLoaderProblem(t *testing.T) {
	dir := newGraphWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F9-broken.md"),
		"---\nid: F9\ntitle: Broken\nstate: planned\nnot_a_field: 1\n---\n# Body\n")
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runGraphCommand(t, nil, &out, &errb); code != exitFindings {
		t.Fatalf("graph with a malformed sibling = %d, want %d (stdout %q stderr %q)", code, exitFindings, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "F9-broken.md") {
		t.Errorf("stderr does not name the malformed file: %q", errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want empty on a loader finding", out.String())
	}
}
