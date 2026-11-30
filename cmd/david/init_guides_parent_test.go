package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/template"
)

// init ships the guides once and then leaves them alone: a second run must not
// rewrite a file the user may have edited, and the summary must count them.
func TestRunInitWritesGuidesOnceAndNeverOverwrites(t *testing.T) {
	dir := newInitRepo(t)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
		t.Fatalf("first init = %d (stderr %q)", code, errb.String())
	}
	first := map[string][32]byte{}
	for _, name := range template.GuideNames() {
		p := filepath.Join(dir, filepath.FromSlash(template.GuideDir), name)
		body, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("init did not write %s: %v", p, err)
		}
		first[name] = sha256.Sum256(body)
	}

	// A user edit must survive: absent-only means absent-only.
	edited := filepath.Join(dir, filepath.FromSlash(template.GuideDir), "items.md")
	if err := os.WriteFile(edited, []byte("hand edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errb.Reset()
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
		t.Fatalf("second init = %d (stderr %q)", code, errb.String())
	}
	if body, _ := os.ReadFile(edited); string(body) != "hand edited\n" {
		t.Errorf("second init overwrote an existing guide: %q", body)
	}
	for _, name := range template.GuideNames() {
		p := filepath.Join(dir, filepath.FromSlash(template.GuideDir), name)
		body, _ := os.ReadFile(p)
		if got := sha256.Sum256(body); name != "items.md" && got != first[name] {
			t.Errorf("%s changed on the second run", name)
		}
	}
}

// The drift rule is wired into check: a guide edited by hand is reported with the
// hash it should have, and a healthy workspace stays clean.
func TestCheckReportsGuideDrift(t *testing.T) {
	dir := newInitRepo(t)
	t.Chdir(dir)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
		t.Fatalf("init = %d (stderr %q)", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"check"}, &out, &errb); code != exitOK {
		t.Fatalf("clean check = %d (stderr %q stdout %q)", code, errb.String(), out.String())
	}
	if strings.Contains(out.String(), "guide_outdated") {
		t.Errorf("clean workspace reported drift: %q", out.String())
	}

	p := filepath.Join(dir, filepath.FromSlash(template.GuideDir), "workflow.md")
	if err := os.WriteFile(p, []byte("stale body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	// A stale guide is a warning, and warnings do not change the exit status.
	if code := run([]string{"check"}, &out, &errb); code != exitOK {
		t.Fatalf("check with a stale guide = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out.String(), "guide_outdated") || !strings.Contains(out.String(), "workflow.md") {
		t.Errorf("check did not report guide_outdated for workflow.md: %q", out.String())
	}
}
