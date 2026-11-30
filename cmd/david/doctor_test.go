package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// doctorUnmanagedMD is an ordinary Markdown file with no front matter: it is
// the file doctor must list without editing it.
const doctorUnmanagedMD = "# Reconnect contract\n\nProse with no front matter.\n"

func newDoctorWorkspace(t *testing.T, issues bool) string {
	t.Helper()
	dir := newTestWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-a.yaml"), cleanRequirementYAML)
	writeTestFile(t, filepath.Join(dir, "docs", "features", "F8-reconnect.md"), checkFeatureMD)
	if issues {
		writeTestFile(t, filepath.Join(dir, "docs", "specs", "reconnect-contract.md"), doctorUnmanagedMD)
		writeTestFile(t, filepath.Join(dir, "docs", "requirements", "R14-b.yaml"), checkDuplicateYAML)
	}
	return dir
}

// treeHash hashes paths and bytes under root, never mtimes. .git holds process
// metadata, not the repository tree, so it is skipped just as fsSource.List
// skips it. The hash is taken from an absolute path, so t.Chdir cannot affect it.
func treeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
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
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(data))
		_, _ = h.Write(data)
		return nil
	})
	if err != nil {
		t.Fatalf("hash tree %s: %v", root, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func doctorGoldenDir(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(source), "..", "..", "testdata", "golden", "doctor")
}

func readDoctorGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(doctorGoldenDir(t), name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestDoctorWritesNothing is the card's CLI test: doctor must leave every
// path and every byte under the workspace unchanged, including when it reports
// an unmanaged file and a duplicate ID. Both output modes are exercised.
func TestDoctorWritesNothing(t *testing.T) {
	dir := newDoctorWorkspace(t, true)
	before := treeHash(t, dir)
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := runDoctor(nil, &out, &errb); code != exitOK {
		t.Fatalf("doctor = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errb.String())
	}
	if want := readDoctorGolden(t, "issues.txt"); out.String() != want {
		t.Errorf("doctor stdout = %q, want %q", out.String(), want)
	}

	out.Reset()
	errb.Reset()
	if code := runDoctor([]string{"--json"}, &out, &errb); code != exitOK {
		t.Fatalf("doctor --json = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if got := treeHash(t, dir); got != before {
		t.Fatalf("workspace changed: before %s, after %s", before, got)
	}
	if want := readDoctorGolden(t, "issues.json"); out.String() != want {
		t.Errorf("doctor --json stdout = %q, want %q", out.String(), want)
	}
}

func TestDoctorGoldens(t *testing.T) {
	tests := []struct {
		name   string
		issues bool
		args   []string
		golden string
	}{
		{name: "healthy", golden: "healthy.txt"},
		{name: "healthy json", args: []string{"--json"}, golden: "healthy.json"},
		{name: "issues", issues: true, golden: "issues.txt"},
		{name: "issues json", issues: true, args: []string{"--json"}, golden: "issues.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(newDoctorWorkspace(t, tc.issues))
			var out, errb bytes.Buffer
			if code := runDoctor(tc.args, &out, &errb); code != exitOK {
				t.Fatalf("doctor %v = %d, want %d (stderr %q)", tc.args, code, exitOK, errb.String())
			}
			if want := readDoctorGolden(t, tc.golden); out.String() != want {
				t.Errorf("doctor %v stdout:\n got %q\nwant %q", tc.args, out.String(), want)
			}
		})
	}
}

// TestDoctorRefusals pins the A8 exit-2 cases: no git repository, a repository
// with no workspace, and a bad flag. A refusal writes no stdout at all.
func TestDoctorRefusals(t *testing.T) {
	t.Run("no repository", func(t *testing.T) {
		t.Chdir(t.TempDir())
		var out, errb bytes.Buffer
		if code := runDoctor(nil, &out, &errb); code != exitUsage {
			t.Fatalf("doctor = %d, want %d (stderr %q)", code, exitUsage, errb.String())
		}
		if out.Len() != 0 || !strings.Contains(errb.String(), "no .git found") {
			t.Errorf("stdout = %q, stderr = %q; want a no-git refusal", out.String(), errb.String())
		}
	})
	t.Run("no workspace", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		var out, errb bytes.Buffer
		if code := runDoctor(nil, &out, &errb); code != exitUsage {
			t.Fatalf("doctor = %d, want %d (stderr %q)", code, exitUsage, errb.String())
		}
		if out.Len() != 0 || !strings.Contains(errb.String(), "no .david/config.yaml found") {
			t.Errorf("stdout = %q, stderr = %q; want a no-workspace refusal", out.String(), errb.String())
		}
	})
	t.Run("bad flag", func(t *testing.T) {
		t.Chdir(newDoctorWorkspace(t, false))
		var out, errb bytes.Buffer
		if code := runDoctor([]string{"--nope"}, &out, &errb); code != exitUsage {
			t.Fatalf("doctor --nope = %d, want %d (stderr %q)", code, exitUsage, errb.String())
		}
		if out.Len() != 0 || !strings.Contains(errb.String(), "flag provided but not defined: -nope") {
			t.Errorf("stdout = %q, stderr = %q; want a flag refusal", out.String(), errb.String())
		}
	})
}
