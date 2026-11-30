package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/template"
)

// newGitWorkspace lays out a throwaway git repository with a valid config and
// an initial commit. The dispatcher's `run` cannot reach `new` until the parent
// registers it in cli.go, so these tests call runNew directly.
func newGitWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "test")
	if err := os.MkdirAll(filepath.Join(root, ".david"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".david", "config.yaml"), []byte(fullConfigYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".david/config.yaml")
	git("commit", "-qm", "init")
	git("branch", "-M", "main")
	return root
}

func runNewVerb(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(root)
	var stdout, stderr bytes.Buffer
	code := runNew(args[1:], &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestNewGoldenFiles(t *testing.T) {
	tests := []struct {
		kind string
		id   string
		file string
	}{
		{"R", "R1", "R.yaml"},
		{"F", "F1", "F.md"},
		{"S", "S1", "S.md"},
		{"REV", "REV1", "REV.md"},
		{"DOC", "DOC1", "DOC.md"},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			tmpl, ok := template.For(tc.kind)
			if !ok {
				t.Fatalf("template.For(%q) not found", tc.kind)
			}
			got := template.Render(tmpl, tc.id, "Reconnect on feed drop", "reconnect-on-feed-drop")
			want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "new", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("Render(%s) =\n%s\nwant\n%s", tc.kind, got, want)
			}
		})
	}
}

func TestNewEndToEnd(t *testing.T) {
	root := newGitWorkspace(t)
	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "new", "R.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect", "on", "feed", "drop")
	if code != exitOK {
		t.Fatalf("first new exit = %d, want 0 (stderr %q)", code, stderr)
	}
	first := "docs/requirements/R1-reconnect-on-feed-drop.yaml\n"
	if stdout != first {
		t.Fatalf("first new stdout = %q, want %q", stdout, first)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(strings.TrimSpace(first))))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("created file =\n%s\nwant\n%s", got, want)
	}

	code, stdout, stderr = runNewVerb(t, root, "new", "R", "Reconnect on feed drop")
	if code != exitOK {
		t.Fatalf("second new exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if want := "docs/requirements/R2-reconnect-on-feed-drop.yaml\n"; stdout != want {
		t.Errorf("second new stdout = %q, want %q", stdout, want)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "requirements", "R2-reconnect-on-feed-drop.yaml")); err != nil {
		t.Errorf("second new did not create R2 file: %v", err)
	}
}

func TestNewRefusesExistingTarget(t *testing.T) {
	root := newGitWorkspace(t)
	dir := filepath.Join(root, "docs", "requirements")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "R1-reconnect-on-feed-drop.yaml")
	if err := os.Symlink(victim, target); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect on feed drop")
	if code != exitFindings {
		t.Fatalf("new with an existing target exit = %d, want 1 (stdout %q stderr %q)", code, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("refused new wrote stdout %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "target already exists") || !strings.Contains(stderr, "fix:") {
		t.Errorf("refusal stderr = %q, want a message and a fix line", stderr)
	}
	data, err := os.ReadFile(victim)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "untouched\n" {
		t.Errorf("existing target was modified: %q", data)
	}
	assertNoTempFiles(t, dir)
}

func TestNewDryRunWritesNothing(t *testing.T) {
	root := newGitWorkspace(t)
	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect on feed drop", "--dry-run")
	if code != exitOK {
		t.Fatalf("new --dry-run exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.HasPrefix(stdout, "docs/requirements/R1-reconnect-on-feed-drop.yaml\n") {
		t.Errorf("dry-run stdout = %q, want a path line first", stdout)
	}
	if !strings.Contains(stdout, "id: R1") {
		t.Errorf("dry-run stdout missing the file bytes: %q", stdout)
	}
	target := filepath.Join(root, "docs", "requirements", "R1-reconnect-on-feed-drop.yaml")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("--dry-run created %s (stat error %v)", target, err)
	}
}

func TestNewNeedsWorkspace(t *testing.T) {
	noGit := t.TempDir()
	code, stdout, stderr := runNewVerb(t, noGit, "new", "R", "A title")
	if code != exitUsage {
		t.Errorf("new with no git repo exit = %d, want 2 (stdout %q stderr %q)", code, stdout, stderr)
	}
	noConfig := t.TempDir()
	if err := os.MkdirAll(filepath.Join(noConfig, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runNewVerb(t, noConfig, "new", "R", "A title")
	if code != exitUsage {
		t.Errorf("new with no workspace exit = %d, want 2 (stderr %q)", code, stderr)
	}
}

func TestNewBranchRefPushesID(t *testing.T) {
	root := newGitWorkspace(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	git("checkout", "-q", "-b", "feature")
	dir := filepath.Join(root, "docs", "requirements")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	branchItem := "id: R7\ntitle: Branch only\nstatement: s\nrationale: r\npriority: must\nphase: \"\"\n" +
		"state: draft\nfeatures: []\nneeds: []\nblocked: false\ncriteria: []\nbody: \"\"\n"
	if err := os.WriteFile(filepath.Join(dir, "R7-branch-only.yaml"), []byte(branchItem), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "docs/requirements/R7-branch-only.yaml")
	git("commit", "-qm", "branch-only R7")
	git("checkout", "-q", "main")
	if _, err := os.Stat(filepath.Join(dir, "R7-branch-only.yaml")); !os.IsNotExist(err) {
		t.Fatalf("R7 file is still in the working tree after checkout (err %v)", err)
	}

	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect on feed drop")
	if code != exitOK {
		t.Fatalf("new after a branch-only R7 exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if want := "docs/requirements/R8-reconnect-on-feed-drop.yaml\n"; stdout != want {
		t.Errorf("new after a branch-only R7 stdout = %q, want %q", stdout, want)
	}
}

func TestNewFailedCreateLeavesNoFile(t *testing.T) {
	root := newGitWorkspace(t)
	dir := filepath.Join(root, "docs", "requirements")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(dir, "victim.txt")
	target := filepath.Join(dir, "R1-reconnect-on-feed-drop.yaml")
	// A dangling symlink is invisible to os.Stat and to the file lister, but
	// os.Link refuses to clobber it. Writing straight to the target would
	// follow the link and create the victim file.
	if err := os.Symlink(victim, target); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect on feed drop")
	if _, err := os.Stat(victim); !os.IsNotExist(err) {
		t.Errorf("failed create left a file behind at %s (err %v)", victim, err)
	}
	if code != exitFindings {
		t.Fatalf("new into a dangling symlink exit = %d, want 1 (stdout %q stderr %q)", code, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("failed create wrote stdout %q, want empty", stdout)
	}
	assertNoTempFiles(t, dir)
}

func TestNewRequiredSectionWarning(t *testing.T) {
	root := newGitWorkspace(t)
	cfg := fullConfigYAML + "required_sections:\n  R: [Statement, Missing]\n  F: [Outcome]\n"
	if err := os.WriteFile(filepath.Join(root, ".david", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runNewVerb(t, root, "new", "R", "Reconnect on feed drop")
	if code != exitOK {
		t.Fatalf("new with required sections exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if stdout == "" {
		t.Error("new wrote no path")
	}
	want := "warning  missing_section  R1  Missing\n"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
	if strings.Contains(stderr, "missing_section  R1  Statement") {
		t.Errorf("stderr warned about a present section: %q", stderr)
	}
}

func TestNewRefusals(t *testing.T) {
	root := newGitWorkspace(t)
	tests := []struct {
		name string
		args []string
	}{
		{"no args", []string{"new"}},
		{"empty title", []string{"new", "R"}},
		{"unknown kind", []string{"new", "X", "A title"}},
		{"escaping slug", []string{"new", "R", "A title", "--slug", "../escape"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runNewVerb(t, root, tc.args...)
			if code != exitFindings {
				t.Fatalf("%v exit = %d, want 1 (stdout %q stderr %q)", tc.args, code, stdout, stderr)
			}
			if stdout != "" {
				t.Errorf("%v wrote stdout %q, want empty", tc.args, stdout)
			}
			if !strings.Contains(stderr, "fix:") {
				t.Errorf("%v stderr = %q, want a fix line", tc.args, stderr)
			}
		})
	}
}

// assertNoTempFiles fails if a create left its temp file behind.
func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".david-new-") {
			t.Errorf("temp file left behind: %s", filepath.Join(dir, entry.Name()))
		}
	}
}
