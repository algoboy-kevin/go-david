package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/template"
)

// currentAgentsFile is the exact bytes a current david init writes for the
// managed block. Test fixtures use it so a check workspace starts clean.
func currentAgentsFile() string {
	return string(block.Render(block.CurrentTemplate, template.AgentsBlock()))
}

func removeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAgentsBlockStates(t *testing.T) {
	tests := []struct {
		name   string
		build  func(*testing.T) string
		code   int
		golden string
	}{
		{
			name: "missing file",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				removeTestFile(t, filepath.Join(dir, "AGENTS.md"))
				return dir
			},
			code:   exitOK,
			golden: "agents-block-missing.txt",
		},
		{
			name: "file with no markers",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "local instructions only\n")
				return dir
			},
			code:   exitOK,
			golden: "agents-block-missing.txt",
		},
		{
			name: "outdated template",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"),
					string(block.Render(0, template.AgentsBlock())))
				return dir
			},
			code:   exitOK,
			golden: "agents-block-outdated.txt",
		},
		{
			name: "hand edited block",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				// Edit inner text only; changing the marker line would damage it.
				edited := strings.Replace(currentAgentsFile(), "Product files live under", "Product files lived under", 1)
				if edited == currentAgentsFile() {
					t.Fatal("template text did not contain the edit anchor")
				}
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"), edited)
				return dir
			},
			code:   exitFindings,
			golden: "agents-block-edited.txt",
		},
		{
			name: "damaged markers",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"), block.Begin(block.CurrentTemplate, "0000000000000000")+"\n")
				return dir
			},
			code:   exitFindings,
			golden: "agents-block-damaged.txt",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.build(t))
			var out, errb bytes.Buffer
			if code := runCheckCommand(t, nil, &out, &errb); code != tc.code {
				t.Fatalf("check = %d, want %d (stdout %q stderr %q)", code, tc.code, out.String(), errb.String())
			}
			if errb.Len() != 0 {
				t.Errorf("stderr = %q, want empty", errb.String())
			}
			if want := readCheckGolden(t, tc.golden); out.String() != want {
				t.Errorf("stdout:\n got %q\nwant %q", out.String(), want)
			}
		})
	}
}

// The configured filename wins over the default. A repo whose config names
// TEAM.md must be clean when TEAM.md holds the block and no AGENTS.md exists.
func TestCheckAgentsBlockUsesConfiguredName(t *testing.T) {
	dir := newCheckWorkspace(t)
	writeTestFile(t, filepath.Join(dir, "TEAM.md"), currentAgentsFile())
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"),
		strings.Replace(fullConfigYAML, "agents_md: AGENTS.md", "agents_md: TEAM.md", 1))
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := runCheckCommand(t, nil, &out, &errb); code != exitOK {
		t.Fatalf("configured block = %d, want %d (stdout %q stderr %q)", code, exitOK, out.String(), errb.String())
	}
	if out.String() != readCheckGolden(t, "clean.txt") {
		t.Errorf("configured block stdout = %q, want clean", out.String())
	}

	// Rename the configured file away: the warning names TEAM.md, not AGENTS.md.
	if err := os.Rename(filepath.Join(dir, "TEAM.md"), filepath.Join(dir, "TEAM-old.md")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runCheckCommand(t, nil, &out, &errb); code != exitOK {
		t.Fatalf("missing configured block = %d, want %d", code, exitOK)
	}
	if !strings.Contains(out.String(), "agents_block_missing  TEAM.md") {
		t.Errorf("stdout does not name the configured file: %q", out.String())
	}
	if strings.Contains(out.String(), "AGENTS.md") {
		t.Errorf("stdout names the default file instead of the configured one: %q", out.String())
	}
}

// --strict turns both block warnings into exit 1 without changing output.
func TestCheckAgentsBlockStrict(t *testing.T) {
	for _, tc := range []struct {
		name   string
		golden string
		build  func(*testing.T) string
	}{
		{
			name:   "missing",
			golden: "agents-block-missing.txt",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				removeTestFile(t, filepath.Join(dir, "AGENTS.md"))
				return dir
			},
		},
		{
			name:   "outdated",
			golden: "agents-block-outdated.txt",
			build: func(t *testing.T) string {
				dir := newCheckWorkspace(t)
				writeTestFile(t, filepath.Join(dir, "AGENTS.md"),
					string(block.Render(0, template.AgentsBlock())))
				return dir
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.build(t))
			var plain, strict, errb bytes.Buffer
			if code := runCheckCommand(t, nil, &plain, &errb); code != exitOK {
				t.Fatalf("plain = %d, want %d", code, exitOK)
			}
			if code := runCheckCommand(t, []string{"--strict"}, &strict, &errb); code != exitFindings {
				t.Fatalf("--strict = %d, want %d (stdout %q stderr %q)", code, exitFindings, strict.String(), errb.String())
			}
			if strict.String() != plain.String() {
				t.Errorf("--strict changed stdout: %q vs %q", strict.String(), plain.String())
			}
			if want := readCheckGolden(t, tc.golden); strict.String() != want {
				t.Errorf("strict stdout = %q, want %q", strict.String(), want)
			}
		})
	}
}

// TestCheckAgentsBlockNoneOptOut proves agents_md: none records a deliberate
// opt-out: no warning, and --strict can pass in a workspace whose AGENTS.md is
// hand-written and frozen (GD-52).
func TestCheckAgentsBlockNoneOptOut(t *testing.T) {
	dir := newCheckWorkspace(t)
	removeTestFile(t, filepath.Join(dir, "AGENTS.md"))
	writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"),
		strings.Replace(fullConfigYAML, "agents_md: AGENTS.md", "agents_md: none", 1))
	t.Chdir(dir)

	var out, errb bytes.Buffer
	if code := runCheckCommand(t, []string{"--strict"}, &out, &errb); code != exitOK {
		t.Fatalf("check --strict with agents_md none = %d, want 0 (stdout %q stderr %q)", code, out.String(), errb.String())
	}
	if strings.Contains(out.String(), "agents_block") {
		t.Errorf("opt-out still reports a block finding: %q", out.String())
	}
}
