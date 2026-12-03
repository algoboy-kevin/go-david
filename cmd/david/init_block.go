package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const (
	defaultAgentsName   = "AGENTS.md"
	overrideAgentsName  = "AGENTS.override.md"
	lowercaseAgentsName = "agents.md"
)

// Extra states for refusals that the pure state machine cannot see; they are
// still block.State values so applyBlock has one return type.
const (
	stateRefusedSymlink  block.State = "refused-symlink"
	stateRefusedReadonly block.State = "refused-readonly"
)

// blockRepoRoot finds the repository containing path by walking up to .git.
func blockRepoRoot(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for cur := filepath.Dir(abs); ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no repository found above %s", path)
		}
	}
}

// initAgentsMDName returns the file init edits. It reads the config's
// agents_md name when a config exists, prefers an existing lower-case
// agents.md over creating a second file, and reports a present override file
// once. No path outside the repository root is accepted.
func initAgentsMDName(root string) (name, note string) {
	name = defaultAgentsName
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ConfigPath)))
	if err == nil {
		cfg, probs := workspace.LoadConfig(data)
		if len(probs) == 0 && cfg.AgentsMD != "" && cfg.AgentsMD != "none" {
			if clean := filepath.Clean(cfg.AgentsMD); clean == cfg.AgentsMD &&
				!filepath.IsAbs(clean) && !strings.ContainsRune(clean, filepath.Separator) &&
				clean != "." && clean != ".." {
				name = clean
			}
		}
	}
	if name == defaultAgentsName {
		if _, err := os.Lstat(filepath.Join(root, defaultAgentsName)); errors.Is(err, fs.ErrNotExist) {
			if _, err := os.Lstat(filepath.Join(root, lowercaseAgentsName)); err == nil {
				name = lowercaseAgentsName
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(root, overrideAgentsName)); err == nil {
		note = fmt.Sprintf("note: %s is present; david edits %s", overrideAgentsName, name)
	}
	return name, note
}

// blockTarget resolves path through a symlink. A symlink whose target stays
// inside the repository is written through (the symlink itself stays); an
// outside or dangling symlink is refused.
func blockTarget(path, root string) (target string, state block.State, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", stateRefusedSymlink, err
	}
	info, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return abs, "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("stat %s: %w", filepath.Base(path), err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		if !info.Mode().IsRegular() {
			return "", "", fmt.Errorf("%s is not a regular file", filepath.Base(path))
		}
		return abs, "", nil
	}
	link, err := os.Readlink(abs)
	if err != nil {
		return "", stateRefusedSymlink, fmt.Errorf("readlink %s: %w", filepath.Base(path), err)
	}
	target = link
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(abs), target)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", stateRefusedSymlink, err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", stateRefusedSymlink, fmt.Errorf("%s points outside the repository", filepath.Base(path))
	}
	if _, err := os.Stat(target); errors.Is(err, fs.ErrNotExist) {
		return "", stateRefusedSymlink, fmt.Errorf("%s is a dangling symlink", filepath.Base(path))
	} else if err != nil {
		return "", stateRefusedSymlink, fmt.Errorf("resolve %s: %w", filepath.Base(path), err)
	}
	return target, "", nil
}

type blockView struct {
	target   string
	exists   bool
	mode     os.FileMode
	original []byte
	state    block.State
}

// inspectBlock reads everything applyBlock and a dry run need, without writing.
func inspectBlock(path string) (blockView, error) {
	view := blockView{}
	root, err := blockRepoRoot(path)
	if err != nil {
		return view, err
	}
	target, refusal, err := blockTarget(path, root)
	if refusal != "" {
		view.state = refusal
		return view, err
	}
	if err != nil {
		return view, err
	}
	view.target = target
	info, err := os.Stat(target)
	if errors.Is(err, fs.ErrNotExist) {
		view.state = block.StateAbsent
		view.mode = 0o644
		return view, nil
	}
	if err != nil {
		return view, fmt.Errorf("stat %s: %w", filepath.Base(path), err)
	}
	view.exists = true
	view.mode = info.Mode().Perm()
	if view.mode&0o222 == 0 {
		view.state = stateRefusedReadonly
		return view, fmt.Errorf("%s is read-only (%04o); make it writable and re-run", filepath.Base(path), view.mode)
	}
	view.original, err = os.ReadFile(target)
	if err != nil {
		return view, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	view.state, _ = block.Locate(view.original)
	return view, nil
}

// writeBlockFile writes through a temp file in the same directory and renames
// it over the target, preserving the mode. The temp file is removed on error.
func writeBlockFile(target string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".david-block-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", filepath.Base(target), err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp for %s: %w", filepath.Base(target), err)
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp for %s: %w", filepath.Base(target), err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp for %s: %w", filepath.Base(target), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp for %s: %w", filepath.Base(target), err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(target), err)
	}
	return nil
}

// blockStep is shared by preview and write. With dryRun set it inspects and
// computes the diff but writes nothing.
func blockStep(path string, body []byte, force, dryRun bool) (block.State, string, error) {
	view, err := inspectBlock(path)
	if err != nil {
		return view.state, "", err
	}
	name := filepath.Base(path)
	preview := block.Preview(view.original, body, block.CurrentTemplate)
	want, err := block.Refresh(view.original, body, block.CurrentTemplate)
	if err != nil {
		if view.state != block.StateEdited || !force {
			if dryRun {
				return view.state, block.Diff(view.original, preview, name), nil
			}
			return view.state, block.Diff(view.original, preview, name), err
		}
		want = preview
	}
	if dryRun || bytes.Equal(view.original, want) {
		return view.state, "", nil
	}
	if err := writeBlockFile(view.target, want, view.mode); err != nil {
		return view.state, "", err
	}
	return view.state, "", nil
}

// applyBlock is init's block step: locate, refresh or refuse, writing through
// a temp file + rename and preserving the file mode. It returns the state and,
// when it refused, the diff for the message.
func applyBlock(path string, body []byte, force bool) (block.State, string, error) {
	return blockStep(path, body, force, false)
}

// previewBlock is the --dry-run form of applyBlock: same state and diff, no write.
func previewBlock(path string, body []byte, force bool) (block.State, string, error) {
	return blockStep(path, body, force, true)
}

// blockLine is the single status line init prints for the block step.
func blockLine(state block.State, name string, existed, force bool) string {
	switch {
	case state == block.StateAbsent && existed:
		return "append  " + name
	case state == block.StateAbsent:
		return "create  " + name
	case state == block.StateOK:
		return "skip  " + name + " (unchanged)"
	case state == block.StateOutdated:
		return "refreshed  " + name
	case state == block.StateEdited && force:
		return "refreshed  " + name
	case state == block.StateEdited:
		return "refused-edited  " + name
	case state == block.StateDamaged:
		return "refused-damaged  " + name
	case state == stateRefusedSymlink:
		return "refused-symlink  " + name
	case state == stateRefusedReadonly:
		return "refused-readonly  " + name
	default:
		return "refused-damaged  " + name
	}
}

// blockRefused reports whether a state means nothing was written by choice.
func blockRefused(state block.State, force bool) bool {
	return state == block.StateEdited && !force || state == block.StateDamaged ||
		state == stateRefusedSymlink || state == stateRefusedReadonly
}
