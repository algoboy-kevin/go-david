package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNewSourceWalksUpToGit is the regression for the parent's N2 mutant: the
// .git check must actually gate the walk. A child that inverts or drops it
// returns a source for a directory that is not a repository at all.
func TestNewSourceWalksUpToGit(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := NewSource(sub)
	if err != nil {
		t.Fatalf("NewSource(%q) errored: %v", sub, err)
	}
	got, err := src.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("List() = %v, want empty (only .git exists, and it is skipped)", got)
	}
}

// TestNewSourceRefusesNonRepository pins the refusal: with no .git anywhere at
// or above dir, NewSource must fail rather than return a source rooted at "/".
func TestNewSourceRefusesNonRepository(t *testing.T) {
	dir := t.TempDir()
	if _, err := NewSource(dir); err == nil {
		t.Fatalf("NewSource(%q) = nil error, want a refusal", dir)
	}
}

// TestNewSourceCleansPaths checks that Read refuses an escaping path even when
// the rooted source is real.
func TestNewSourceCleansPaths(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := NewSource(root)
	if err != nil {
		t.Fatalf("NewSource: %v", err)
	}
	if _, err := src.Read("../outside"); err == nil {
		t.Errorf("Read(\"../outside\") = nil error, want a refusal")
	}
	b, err := src.Read("docs.md")
	if err != nil {
		t.Fatalf("Read(docs.md): %v", err)
	}
	if string(b) != "x\n" {
		t.Errorf("Read(docs.md) = %q, want %q", b, "x\n")
	}
}
