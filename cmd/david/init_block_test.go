package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/template"
)

func blockBody() []byte { return template.AgentsBlock() }

func oldBlockFile(prefix, suffix string) []byte {
	original := append(append([]byte(prefix), block.Render(0, blockBody())...), []byte(suffix)...)
	return original
}

func blockModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

func TestApplyBlockCreate(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	state, diff, err := applyBlock(path, blockBody(), false)
	if err != nil || diff != "" || state != block.StateAbsent {
		t.Fatalf("applyBlock = (%q, %q, %v), want (absent, empty, nil)", state, diff, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if state2, _ := block.Locate(data); state2 != block.StateOK {
		t.Errorf("created file state = %q, want ok", state2)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("created mode = %04o, want 0644", info.Mode().Perm())
	}
}

func TestApplyBlockAppendPreservesBytesAndIdempotent(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	original := []byte("local instructions\n")
	writeTestFile(t, path, string(original))

	state, _, err := applyBlock(path, blockBody(), false)
	if err != nil || state != block.StateAbsent {
		t.Fatalf("append = (%q, %v), want (absent, nil)", state, err)
	}
	appended, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(appended[:len(original)], original) {
		t.Errorf("append changed the original bytes: got prefix %q", appended[:len(original)])
	}
	if !strings.Contains(string(appended[len(original):]), "<!-- david:begin template=") {
		t.Errorf("no block after the original text: %q", appended[len(original):])
	}
	if state, _ := block.Locate(appended); state != block.StateOK {
		t.Fatalf("appended state = %q, want ok", state)
	}

	before := blockModTime(t, path)
	state, _, err = applyBlock(path, blockBody(), false)
	if err != nil || state != block.StateOK {
		t.Fatalf("second apply = (%q, %v), want (ok, nil)", state, err)
	}
	again, _ := os.ReadFile(path)
	if !bytes.Equal(again, appended) {
		t.Error("second apply changed the bytes")
	}
	if !blockModTime(t, path).Equal(before) {
		t.Error("unchanged apply touched the mtime")
	}
}

func TestApplyBlockRefreshChangesOnlyBlock(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	original := oldBlockFile("prefix above\n", "suffix below\n")
	writeTestFile(t, path, string(original))

	state, diff, err := applyBlock(path, blockBody(), false)
	if err != nil || diff != "" || state != block.StateOutdated {
		t.Fatalf("refresh = (%q, %q, %v), want (outdated, empty, nil)", state, diff, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[:len("prefix above\n")], []byte("prefix above\n")) || !bytes.HasSuffix(got, []byte("suffix below\n")) {
		t.Errorf("refresh changed bytes outside the markers: %q", got)
	}
	if state, _ := block.Locate(got); state != block.StateOK {
		t.Errorf("refreshed state = %q, want ok", state)
	}
}

func TestApplyBlockRefusesEditedAndForce(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	edited := []byte(strings.Replace(string(block.Render(block.CurrentTemplate, blockBody())),
		"# Working in this repository with david", "# Hand-edited heading", 1))
	writeTestFile(t, path, string(edited))

	state, diff, err := applyBlock(path, blockBody(), false)
	if err == nil || state != block.StateEdited || diff == "" {
		t.Fatalf("edited refusal = (%q, %d diff bytes, %v), want edited + diff + error", state, len(diff), err)
	}
	if !strings.Contains(diff, "--- a/AGENTS.md") || !strings.Contains(diff, "-# Hand-edited heading") {
		t.Errorf("refusal diff is not useful:\n%s", diff)
	}
	unchanged, _ := os.ReadFile(path)
	if !bytes.Equal(unchanged, edited) {
		t.Error("refused apply changed the file")
	}

	state, _, err = applyBlock(path, blockBody(), true)
	if err != nil || state != block.StateEdited {
		t.Fatalf("forced refresh = (%q, %v), want (edited, nil)", state, err)
	}
	refreshed, _ := os.ReadFile(path)
	if state, _ := block.Locate(refreshed); state != block.StateOK {
		t.Errorf("forced refresh state = %q, want ok", state)
	}
}

func TestApplyBlockRefusesDamaged(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	damaged := block.Begin(block.CurrentTemplate, "0000000000000000") + "\n"
	writeTestFile(t, path, damaged)

	state, diff, err := applyBlock(path, blockBody(), false)
	if err == nil || state != block.StateDamaged {
		t.Fatalf("damaged refusal = (%q, %v)", state, err)
	}
	if diff != "" {
		t.Errorf("damaged refusal printed a diff (%q): a damaged file has no reliable span, so the preview is the file unchanged", diff)
	}
	if !strings.Contains(err.Error(), "damaged") {
		t.Errorf("damaged refusal error = %q, want it to name the damage", err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != damaged {
		t.Error("refused damaged file changed")
	}
}

func TestApplyBlockReadOnlyRefused(t *testing.T) {
	dir := newInitRepo(t)
	path := filepath.Join(dir, "AGENTS.md")
	writeTestFile(t, path, string(block.Render(block.CurrentTemplate, blockBody())))
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	before := blockModTime(t, path)
	state, _, err := applyBlock(path, blockBody(), true)
	if err == nil || state != stateRefusedReadonly {
		t.Fatalf("read-only refusal = (%q, %v), want (refused-readonly, error)", state, err)
	}
	got, _ := os.ReadFile(path)
	if state, _ := block.Locate(got); state != block.StateOK {
		t.Errorf("read-only file should still hold its block, got %q", state)
	}
	if !blockModTime(t, path).Equal(before) {
		t.Error("read-only refusal touched the mtime")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApplyBlockSymlinks(t *testing.T) {
	t.Run("inside repository is written through", func(t *testing.T) {
		dir := newInitRepo(t)
		target := filepath.Join(dir, "AGENTS-target.md")
		path := filepath.Join(dir, "AGENTS.md")
		writeTestFile(t, target, string(oldBlockFile("prefix\n", "suffix\n")))
		if err := os.Symlink("AGENTS-target.md", path); err != nil {
			t.Fatal(err)
		}
		state, _, err := applyBlock(path, blockBody(), false)
		if err != nil || state != block.StateOutdated {
			t.Fatalf("symlink refresh = (%q, %v), want (outdated, nil)", state, err)
		}
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("symlink was replaced: info=%v err=%v", info, err)
		}
		got, _ := os.ReadFile(target)
		if state, _ := block.Locate(got); state != block.StateOK {
			t.Errorf("target state = %q, want ok", state)
		}
	})

	t.Run("outside repository is refused", func(t *testing.T) {
		dir := newInitRepo(t)
		outside := filepath.Join(t.TempDir(), "outside.md")
		writeTestFile(t, outside, string(oldBlockFile("outside prefix\n", "outside suffix\n")))
		path := filepath.Join(dir, "AGENTS.md")
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(outside)
		state, _, err := applyBlock(path, blockBody(), false)
		if err == nil || state != stateRefusedSymlink {
			t.Fatalf("outside symlink = (%q, %v), want (refused-symlink, error)", state, err)
		}
		after, _ := os.ReadFile(outside)
		if !bytes.Equal(before, after) {
			t.Error("outside target was changed")
		}
	})

	t.Run("dangling symlink is refused", func(t *testing.T) {
		dir := newInitRepo(t)
		path := filepath.Join(dir, "AGENTS.md")
		if err := os.Symlink("missing.md", path); err != nil {
			t.Fatal(err)
		}
		state, _, err := applyBlock(path, blockBody(), false)
		if err == nil || state != stateRefusedSymlink {
			t.Fatalf("dangling symlink = (%q, %v), want (refused-symlink, error)", state, err)
		}
		if _, err := os.Lstat(path); err != nil {
			t.Errorf("dangling symlink was replaced: %v", err)
		}
	})
}

func TestRunInitBlockFlags(t *testing.T) {
	t.Run("no-agents-md writes nothing", func(t *testing.T) {
		dir := newInitRepo(t)
		stubInitTerminal(t, true)
		var out, errb bytes.Buffer
		if code := runInit([]string{"--yes", "--no-agents-md"}, &out, &errb); code != exitOK {
			t.Fatalf("init = %d (stderr %q)", code, errb.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("--no-agents-md wrote AGENTS.md: %v", err)
		}
	})

	t.Run("dry-run previews", func(t *testing.T) {
		dir := newInitRepo(t)
		var out, errb bytes.Buffer
		if code := runInit([]string{"--dry-run", "--yes"}, &out, &errb); code != exitOK {
			t.Fatalf("init --dry-run = %d (stderr %q)", code, errb.String())
		}
		if !strings.Contains(out.String(), "create  AGENTS.md") {
			t.Errorf("dry run did not preview the block: %q", out.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("dry run wrote AGENTS.md: %v", err)
		}
	})

	t.Run("non-terminal preview writes nothing", func(t *testing.T) {
		dir := newInitRepo(t)
		stubInitTerminal(t, false)
		var out, errb bytes.Buffer
		if code := runInit([]string{}, &out, &errb); code != exitOK {
			t.Fatalf("preview = %d (stderr %q)", code, errb.String())
		}
		if !strings.Contains(out.String(), "create  AGENTS.md") {
			t.Errorf("preview did not show the block: %q", out.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("preview wrote AGENTS.md: %v", err)
		}
	})

	t.Run("force refreshes an edited block", func(t *testing.T) {
		dir := newInitRepo(t)
		path := filepath.Join(dir, "AGENTS.md")
		writeTestFile(t, path, string([]byte(strings.Replace(string(block.Render(block.CurrentTemplate, blockBody())),
			"# Working in this repository with david", "# Hand-edited heading", 1))))
		var out, errb bytes.Buffer
		if code := runInit([]string{"--yes", "--force-agents-md"}, &out, &errb); code != exitOK {
			t.Fatalf("init --force-agents-md = %d (stderr %q)", code, errb.String())
		}
		if !strings.Contains(out.String(), "refreshed  AGENTS.md") {
			t.Errorf("no refreshed line: %q", out.String())
		}
		got, _ := os.ReadFile(path)
		if state, _ := block.Locate(got); state != block.StateOK {
			t.Errorf("forced init state = %q, want ok", state)
		}
	})

	t.Run("edited block refused with diff and no write", func(t *testing.T) {
		dir := newInitRepo(t)
		path := filepath.Join(dir, "AGENTS.md")
		edited := []byte(strings.Replace(string(block.Render(block.CurrentTemplate, blockBody())),
			"# Working in this repository with david", "# Hand-edited heading", 1))
		writeTestFile(t, path, string(edited))
		var out, errb bytes.Buffer
		code := runInit([]string{"--yes"}, &out, &errb)
		if code != exitFindings {
			t.Errorf("init with edited block = %d, want %d", code, exitFindings)
		}
		if !strings.Contains(out.String(), "refused-edited  AGENTS.md") || !strings.Contains(out.String(), "--- a/AGENTS.md") {
			t.Errorf("refusal missing line or diff: %q", out.String())
		}
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, edited) {
			t.Error("refused init changed the file")
		}
	})

	t.Run("override note and lowercase file", func(t *testing.T) {
		dir := newInitRepo(t)
		writeTestFile(t, filepath.Join(dir, ".david", "config.yaml"),
			"schema_version: 1\nagents_md: \"AGENTS.override.md\"\n")
		writeTestFile(t, filepath.Join(dir, "AGENTS.override.md"), "local override\n")
		stubInitTerminal(t, true)
		var out, errb bytes.Buffer
		if code := runInit([]string{}, &out, &errb); code != exitOK {
			t.Fatalf("init = %d (stderr %q)", code, errb.String())
		}
		note := "note: AGENTS.override.md is present; david edits AGENTS.override.md"
		if n := strings.Count(out.String(), note); n != 1 {
			t.Errorf("override note count = %d, want 1: %q", n, out.String())
		}
		got, err := os.ReadFile(filepath.Join(dir, "AGENTS.override.md"))
		if err != nil {
			t.Fatal(err)
		}
		if state, _ := block.Locate(got); state != block.StateOK {
			t.Errorf("override block state = %q, want ok", state)
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a second AGENTS.md was created: %v", err)
		}
	})

	t.Run("lowercase agents.md edited in place", func(t *testing.T) {
		dir := newInitRepo(t)
		path := filepath.Join(dir, "agents.md")
		original := []byte("local lower-case instructions\n")
		writeTestFile(t, path, string(original))
		var out, errb bytes.Buffer
		if code := runInit([]string{"--yes"}, &out, &errb); code != exitOK {
			t.Fatalf("init = %d (stderr %q)", code, errb.String())
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got[:len(original)], original) {
			t.Error("agents.md prefix changed")
		}
		if state, _ := block.Locate(got); state != block.StateOK {
			t.Errorf("agents.md block state = %q, want ok", state)
		}
		// On a case-insensitive filesystem AGENTS.md and agents.md are the same
		// name; count entries instead of stat-ing a second spelling.
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), "agents.md") {
				count++
			}
		}
		if count != 1 {
			t.Errorf("found %d agents.md spellings, want 1 (no second file created)", count)
		}
	})
}

// TestInitNoAgentsMdPreviewHidesTheBlock pins the preview branch's own guard:
// the write branch and the preview branch each test --no-agents-md, and only
// the write branch was covered, so a preview that ignored the flag stayed green.
func TestInitNoAgentsMdPreviewHidesTheBlock(t *testing.T) {
	dir := newInitRepo(t)
	stubInitTerminal(t, false)
	var out, errb bytes.Buffer
	if code := runInit([]string{"--no-agents-md"}, &out, &errb); code != exitOK {
		t.Fatalf("preview with --no-agents-md = %d (stderr %q)", code, errb.String())
	}
	if strings.Contains(out.String(), "AGENTS.md") {
		t.Errorf("preview mentions AGENTS.md despite --no-agents-md:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("preview wrote AGENTS.md: %v", err)
	}
	if !strings.Contains(out.String(), "fix: re-run with --yes to write") {
		t.Errorf("preview is missing the fix line:\n%s", out.String())
	}
}
