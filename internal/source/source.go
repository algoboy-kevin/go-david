// Package source defines the read-only view of a workspace's files. It is an
// interface only: the implementation that touches the filesystem lives in
// cmd/david, so every package that reads workspace contents can be tested over
// an in-memory fake.
package source

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// Source is the read-only view of a workspace's files. It is implemented in
// cmd/david; this package never touches the filesystem.
type Source interface {
	// List returns every file path under the workspace, repo-relative, slash
	// separated, sorted. Paths never start with "/" and never contain "..".
	List() ([]string, error)
	// Read returns the bytes of one repo-relative path.
	Read(path string) ([]byte, error)
}

// ErrOutside is returned when a path escapes the workspace.
var ErrOutside = errors.New("path escapes the workspace")

// Clean validates and normalises one repo-relative path. It rejects an absolute
// path, a ".." segment, a NUL byte and an empty result. Redundant separators and
// "." segments are normalised away, so "a//b" and "./a/b" both return "a/b".
func Clean(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("%w: empty path", ErrOutside)
	}
	if strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("%w: %q contains a NUL byte", ErrOutside, p)
	}
	if strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("%w: %q is absolute", ErrOutside, p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: %q has a \"..\" segment", ErrOutside, p)
		}
	}
	c := path.Clean(p)
	if c == "." || c == "" {
		return "", fmt.Errorf("%w: %q is empty after cleaning", ErrOutside, p)
	}
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("%w: %q escapes the workspace", ErrOutside, p)
	}
	return c, nil
}
