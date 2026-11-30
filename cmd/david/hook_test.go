package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hookFixtureRepo returns a real git repository with the david config, so the
// installed hook can run `git diff --cached` and `david validate` inside it.
func hookFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), fullConfigYAML)
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// buildDavid compiles this package into dir/bin/david so the hook finds a real
// binary on PATH. The build runs from this package's directory (the module
// lives above it), never from the temp repo, which has no go.mod. It is never
// installed system-wide.
func buildDavid(t *testing.T, dir string) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller: cannot locate the package directory")
	}
	pkgDir := filepath.Dir(thisFile)
	bin := filepath.Join(dir, "bin", "david")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = pkgDir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build david: %v\n%s", err, out)
	}
	return bin
}

// runHook executes the installed hook from the repository root with PATH set to
// the given value and returns its exit code and stderr.
func runHook(t *testing.T, repo, path string) (int, string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(repo, ".david", "hooks", "pre-commit"))
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "PATH="+path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return 0, stderr.String()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), stderr.String()
	}
	t.Fatalf("run hook: %v", err)
	return -1, ""
}

func TestInitDoesNotInstallHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook only")
	}
	dir := hookFixtureRepo(t)
	t.Chdir(dir)
	for i := 0; i < 2; i++ {
		var out, errOut bytes.Buffer
		if code := executeCommand(newInitCmd(), []string{"--yes"}, &out, &errOut); code != exitOK {
			t.Fatalf("init run %d exit %d: %s", i+1, code, errOut.String())
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, ".david", "hooks", "pre-commit")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("init installed the hook (stat err %v); it must be written only by david hook install", err)
	}
}

func TestHookInstallWritesEmbeddedExecutableOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook only")
	}
	dir := hookFixtureRepo(t)
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	if code := executeCommand(newHookCmd(), []string{"install"}, &out, &errOut); code != exitOK {
		t.Fatalf("first install exit %d: %s", code, errOut.String())
	}
	target := filepath.Join(dir, ".david", "hooks", "pre-commit")
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, preCommitHook) {
		t.Fatal("installed hook differs from the embedded copy")
	}
	fi, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("installed hook is not executable: mode %v", fi.Mode().Perm())
	}

	out.Reset()
	errOut.Reset()
	if code := executeCommand(newHookCmd(), []string{"install"}, &out, &errOut); code != exitFindings {
		t.Fatalf("second install exit %d, want %d (refusal): stdout %q stderr %q", code, exitFindings, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "already exists") || !strings.Contains(errOut.String(), "fix:") {
		t.Fatalf("refusal must name the file and the fix, got %q", errOut.String())
	}
	again, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, got) {
		t.Fatal("second install overwrote the existing hook")
	}
}

func TestHookValidatesStagedItems(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook only")
	}
	dir := hookFixtureRepo(t)
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	if code := executeCommand(newHookCmd(), []string{"install"}, &out, &errOut); code != exitOK {
		t.Fatalf("install exit %d: %s", code, errOut.String())
	}
	bin := buildDavid(t, t.TempDir())
	pathWithDavid := filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH")

	valid := filepath.Join("docs", "requirements", "R14-ok.yaml")
	invalid := filepath.Join("docs", "requirements", "R15-bad.yaml")
	writeTestFile(t, filepath.Join(dir, valid), cleanRequirementYAML)
	writeTestFile(t, filepath.Join(dir, invalid), "id: R15\nstate: finished\n")

	// A file that is not staged must not be validated, even when it is broken.
	runGit(t, dir, "add", "--", valid)
	if code, stderr := runHook(t, dir, pathWithDavid); code != 0 {
		t.Fatalf("valid staged item: exit %d, want 0; stderr %q", code, stderr)
	}

	runGit(t, dir, "add", "--", invalid)
	if code, stderr := runHook(t, dir, pathWithDavid); code == 0 {
		t.Fatalf("invalid staged item: exit 0, want non-zero; stderr %q", stderr)
	}

	// Valid and invalid together: one finding is enough to block.
	runGit(t, dir, "reset", "-q")
	runGit(t, dir, "add", "--", valid, invalid)
	if code, stderr := runHook(t, dir, pathWithDavid); code == 0 {
		t.Fatalf("valid+invalid staged: exit 0, want non-zero; stderr %q", stderr)
	}

	// The hook validates ITEMS, not everything under the docs root: a staged
	// prose file beside a valid item must not fail the commit. Without this case
	// the item-path filter could be deleted and every test still passed.
	runGit(t, dir, "reset", "-q")
	note := filepath.Join("docs", "notes.md")
	writeTestFile(t, filepath.Join(dir, note), "# Notes\n\nnot an item, no front matter\n")
	runGit(t, dir, "add", "--", valid, note)
	if code, stderr := runHook(t, dir, pathWithDavid); code != 0 {
		t.Fatalf("staged non-item beside a valid item: exit %d, want 0 (it is not an item); stderr %q", code, stderr)
	}

	// Only a non-item staged: nothing to validate, so the hook passes.
	runGit(t, dir, "reset", "-q")
	runGit(t, dir, "add", "--", note)
	if code, stderr := runHook(t, dir, pathWithDavid); code != 0 {
		t.Fatalf("only a non-item staged: exit %d, want 0; stderr %q", code, stderr)
	}
}

func TestHookFailsHonestlyWithoutDavidOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook only")
	}
	dir := hookFixtureRepo(t)
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	if code := executeCommand(newHookCmd(), []string{"install"}, &out, &errOut); code != exitOK {
		t.Fatalf("install exit %d: %s", code, errOut.String())
	}
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-ok.yaml"), cleanRequirementYAML)
	runGit(t, dir, "add", "--", "docs/requirements/R14-ok.yaml")

	// PATH holds only the system tools the hook needs (sh, git's dir), never david.
	code, stderr := runHook(t, dir, "/usr/bin:/bin")
	if code == 0 {
		t.Fatalf("hook passed silently without david on PATH; stderr %q", stderr)
	}
	if !strings.Contains(stderr, "not on PATH") || !strings.Contains(stderr, "fix:") {
		t.Fatalf("hook must say david is missing and print the fix, got %q", stderr)
	}
}
