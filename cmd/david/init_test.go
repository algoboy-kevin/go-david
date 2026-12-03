package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// newInitRepo returns a throwaway repository root named "go-david" so the
// slug, name and golden output are deterministic, and chdirs into it.
func newInitRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "go-david")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

// stubInitTerminal replaces the terminal answer and restores it after the test.
func stubInitTerminal(t *testing.T, terminal bool) {
	t.Helper()
	prev := initStdoutIsTerminal
	initStdoutIsTerminal = func() bool { return terminal }
	t.Cleanup(func() { initStdoutIsTerminal = prev })
}

type initFileSnap struct {
	size int64
	mod  int64
	sum  [32]byte
}

// snapshotInitFiles records bytes and mtime of every file except .git.
func snapshotInitFiles(t *testing.T, root string) map[string]initFileSnap {
	t.Helper()
	out := make(map[string]initFileSnap)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = initFileSnap{size: info.Size(), mod: info.ModTime().UnixNano(), sum: sha256.Sum256(data)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func initLines(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// TestRunInitFirstRun checks the first run creates the config, every embedded
// schema and exactly five docs directories, and pins the whole stdout.
func TestRunInitFirstRun(t *testing.T) {
	// Resolve the golden before chdir: the fixture lives in the package tree.
	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "init", "first-run.txt"))
	if err != nil {
		t.Fatal(err)
	}
	dir := newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
		t.Fatalf("init --yes = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}

	for _, rel := range []string{workspace.ConfigPath} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	kinds := append([]schema.Kind(nil), schema.All()...)
	for _, k := range kinds {
		rel := ".david/schema/" + schema.Name(k)
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("missing %s: %v", rel, err)
			continue
		}
		if !bytes.Equal(got, schema.Get(k)) {
			t.Errorf("%s bytes differ from the embedded schema", rel)
		}
	}
	for _, rel := range []string{"requirements", "features", "specs", "reviews", "supporting"} {
		info, err := os.Stat(filepath.Join(dir, "docs", rel))
		if err != nil || !info.IsDir() {
			t.Errorf("docs dir %s not created: %v", rel, err)
		}
	}

	createdDirs := 0
	for _, line := range initLines(out.String()) {
		if strings.HasPrefix(line, "create  ") && strings.HasSuffix(line, "/") {
			createdDirs++
		}
	}
	if createdDirs != 5 {
		t.Errorf("created %d docs directories, want 5; stdout:\n%s", createdDirs, out.String())
	}

	if out.String() != string(want) {
		t.Errorf("first-run stdout mismatch:\n got:\n%s\nwant:\n%s", out.String(), want)
	}
}

// TestRunInitIdempotent proves a second run writes nothing and prints only
// skip lines: bytes and mtimes of every file stay identical.
func TestRunInitIdempotent(t *testing.T) {
	dir := newInitRepo(t)
	stubInitTerminal(t, true)
	var first, errb bytes.Buffer
	if code := runInit([]string{}, &first, &errb); code != exitOK {
		t.Fatalf("first run = %d (stderr %q)", code, errb.String())
	}
	before := snapshotInitFiles(t, dir)

	var second, errb2 bytes.Buffer
	if code := runInit([]string{}, &second, &errb2); code != exitOK {
		t.Fatalf("second run = %d (stderr %q)", code, errb2.String())
	}
	lines := initLines(second.String())
	if len(lines) < 2 {
		t.Fatalf("second run printed %d lines, want the skip lines plus one summary", len(lines))
	}
	for _, line := range lines[:len(lines)-1] {
		if !strings.HasPrefix(line, "skip  ") {
			t.Errorf("second run line %q is not a skip", line)
		}
	}
	after := snapshotInitFiles(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("second run changed files:\nbefore: %v\nafter:  %v", before, after)
	}
	if want := "init: 0 created, " + fmt.Sprint(len(lines)-1) + " skipped"; lines[len(lines)-1] != want {
		t.Errorf("second run summary = %q, want %q (a no-op still reports one status line)", lines[len(lines)-1], want)
	}
}

// TestRunInitPreservesExistingConfig is the overwrite discrimination test.
func TestRunInitPreservesExistingConfig(t *testing.T) {
	dir := newInitRepo(t)
	custom := []byte("schema_version: 1\nslug: hand-written\n# keep me exactly\n")
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"), string(custom))
	stubInitTerminal(t, true)

	var out, errb bytes.Buffer
	if code := runInit([]string{}, &out, &errb); code != exitOK {
		t.Fatalf("init = %d (stderr %q)", code, errb.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, ".david", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, custom) {
		t.Errorf("config was modified:\n got: %q\nwant: %q", got, custom)
	}
	if !strings.Contains(out.String(), "skip  .david/config.yaml") {
		t.Errorf("expected a skip line for the existing config, got:\n%s", out.String())
	}
}

// TestRunInitDryRun creates nothing and never mentions the fix line.
func TestRunInitDryRun(t *testing.T) {
	dir := newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--dry-run"}, &out, &errb); code != exitOK {
		t.Fatalf("init --dry-run = %d (stderr %q)", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".david")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--dry-run created .david: %v", err)
	}
	if !strings.Contains(out.String(), "create  .david/config.yaml") {
		t.Errorf("dry run did not print the plan: %q", out.String())
	}
	if strings.Contains(out.String(), "fix:") {
		t.Errorf("explicit --dry-run must not print the confirmation fix: %q", out.String())
	}
}

// TestRunInitWritesWithYesNoTerminal proves --yes writes even without a tty.
func TestRunInitWritesWithYesNoTerminal(t *testing.T) {
	dir := newInitRepo(t)
	stubInitTerminal(t, false)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
		t.Fatalf("init --yes without a tty = %d (stderr %q)", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".david", "config.yaml")); err != nil {
		t.Errorf("--yes did not write the config: %v", err)
	}
	if strings.Contains(out.String(), "fix:") {
		t.Errorf("--yes must not preview: %q", out.String())
	}
}

// TestRunInitPreviewNoTerminal is the TTY-rule discrimination test.
func TestRunInitPreviewNoTerminal(t *testing.T) {
	dir := newInitRepo(t)
	stubInitTerminal(t, false)
	var out, errb bytes.Buffer
	if code := runInit([]string{}, &out, &errb); code != exitOK {
		t.Fatalf("preview without a tty = %d, want %d (stderr %q)", code, exitOK, errb.String())
	}
	if !strings.Contains(out.String(), "fix: re-run with --yes to write") {
		t.Errorf("preview missing the fix line: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".david")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("preview without --yes wrote .david: %v", err)
	}
}

func TestRunInitOutsideGitRepo(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitUsage {
		t.Errorf("init outside a git repo = %d, want %d (stdout %q stderr %q)", code, exitUsage, out.String(), errb.String())
	}
}

func TestRunInitBadGates(t *testing.T) {
	newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes", "--gates", "nope"}, &out, &errb); code != exitUsage {
		t.Errorf("init --gates nope = %d, want %d (stdout %q stderr %q)", code, exitUsage, out.String(), errb.String())
	}
	if !strings.Contains(errb.String(), "unknown --gates value") {
		t.Errorf("stderr does not name the bad gates value: %q", errb.String())
	}
}

// TestRunInitDocsRootFlag proves --docs-root reaches both the config and the
// directory skeleton, and that no default docs/ tree is created.
func TestRunInitDocsRootFlag(t *testing.T) {
	dir := newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes", "--docs-root", "product"}, &out, &errb); code != exitOK {
		t.Fatalf("init --docs-root = %d (stderr %q)", code, errb.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, ".david", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg model.Config
	if _, probs := yamlio.Load(data, &cfg); len(probs) > 0 {
		t.Fatal(probs)
	}
	if cfg.DocsRoot != "product" {
		t.Errorf("docs_root = %q, want product", cfg.DocsRoot)
	}
	if _, err := os.Stat(filepath.Join(dir, "product", "requirements")); err != nil {
		t.Errorf("product/requirements not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("default docs/ should not exist with --docs-root product: %v", err)
	}
}

// TestRunInitNoAgentsMDAccepted pins the flag's scope: --no-agents-md suppresses
// the managed block only. The guides are a separate feature (GD-21) controlled by
// the absence rule, not by this flag, so init writes them regardless.
func TestRunInitNoAgentsMDAccepted(t *testing.T) {
	dir := newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes", "--no-agents-md"}, &out, &errb); code != exitOK {
		t.Fatalf("init --no-agents-md = %d (stderr %q)", code, errb.String())
	}
	for _, rel := range []string{"AGENTS.md", ".david/agents.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("--no-agents-md must not write %s (got %v)", rel, err)
		}
	}
	// The opt-out is recorded so check does not warn forever (GD-52).
	cfg, err := os.ReadFile(filepath.Join(dir, ".david", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), `agents_md: "none"`) {
		t.Errorf("config does not record agents_md: none:\n%s", cfg)
	}
}

// TestInitHelpMentionsNoAgentsMD keeps the flag's deferred meaning visible.
func TestInitHelpMentionsNoAgentsMD(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runInit([]string{"--help"}, &out, &errb); code != exitOK {
		t.Fatalf("init --help = %d", code)
	}
	if !strings.Contains(out.String(), "GD-20 owns") {
		t.Errorf("help does not explain --no-agents-md: %q", out.String())
	}
}

// TestRunInitGatesStrictWritesThePreset pins the flag-to-config wiring: the
// pure skeleton test builds SkeletonConfig by hand, so a flag that stopped
// filling Gates stayed green there. This runs the verb.
func TestRunInitGatesStrictWritesThePreset(t *testing.T) {
	dir := newInitRepo(t)
	stubInitTerminal(t, true)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--gates", "strict"}, &out, &errb); code != exitOK {
		t.Fatalf("init --gates strict = %d (stderr %q)", code, errb.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, ".david", "config.yaml"))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg model.Config
	if _, probs := yamlio.Load(data, &cfg); len(probs) > 0 {
		t.Fatalf("written config does not decode: %v", probs)
	}
	if len(cfg.ApprovalGates) != 1 || cfg.ApprovalGates[0] != "strict" {
		t.Fatalf("approval_gates = %v, want [strict]", cfg.ApprovalGates)
	}
}
