package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/algoboy-kevin/go-david/internal/source"
)

// NewSource returns a Source rooted at the repository that contains dir. It walks
// up from dir looking for .git (a directory, or a file for a linked worktree);
// every path it returns or accepts goes through source.Clean.
func NewSource(dir string) (source.Source, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", dir, err)
	}
	for cur := abs; ; {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return &fsSource{root: cur}, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return nil, fmt.Errorf("no .git found in %s or any parent directory", abs)
		}
		cur = parent
	}
}

// fsSource is the filesystem-backed source.Source. It lists and reads only files
// under root, and follows no symlink out of the workspace.
type fsSource struct {
	root string
}

// List returns every file under root, repo-relative, slash separated and sorted.
// The .git directory is skipped, as are symlinks.
func (s *fsSource) List() ([]string, error) {
	var paths []string
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", p, err)
		}
		if d.IsDir() {
			if p != s.root && d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(s.root, p)
		if err != nil {
			return fmt.Errorf("relativise %s: %w", p, err)
		}
		cleaned, err := source.Clean(filepath.ToSlash(rel))
		if err != nil {
			return fmt.Errorf("list %s: %w", p, err)
		}
		paths = append(paths, cleaned)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

// Read returns the bytes of one repo-relative path. A path outside the workspace
// is refused with source.ErrOutside before the filesystem is touched.
func (s *fsSource) Read(path string) ([]byte, error) {
	cleaned, err := source.Clean(path)
	if err != nil {
		return nil, err
	}
	full := filepath.Join(s.root, filepath.FromSlash(cleaned))
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", cleaned, fs.ErrNotExist)
		}
		return nil, fmt.Errorf("read %s: %w", cleaned, err)
	}
	return data, nil
}
