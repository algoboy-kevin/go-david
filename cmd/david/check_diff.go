package main

import (
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// diffBase returns the merge-base of base and HEAD, or an error that the command
// turns into exit 2 (unknown ref, missing git, no shared history).
func diffBase(dir, base string) (string, error) {
	if strings.TrimSpace(base) == "" {
		return "", fmt.Errorf("empty base revision")
	}
	out, err := exec.Command("git", "-C", dir, "merge-base", base, "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git merge-base %s HEAD: %w", base, err)
	}
	sha := strings.TrimSpace(string(out))
	if sha == "" {
		return "", fmt.Errorf("git merge-base %s HEAD: no shared history", base)
	}
	return sha, nil
}

// changedItemPaths lists the item files that differ between the merge-base and
// the working tree, restricted to the docs root.
//
// `git diff --name-only <mergeBase` covers tracked edits, staged and
// unstaged; `git status --porcelain` adds untracked files, because a working
// tree edit that is not committed is exactly what --diff must see. Deletions
// are filtered out (--diff-filter=d): there is no after-side file to decode.
// Only recognised item files under the docs root are returned, sorted and
// deduplicated.
func changedItemPaths(dir, mergeBase, docsRoot string) ([]string, error) {
	root := strings.Trim(strings.TrimSpace(docsRoot), "/")
	if root == "" {
		root = "docs"
	}
	diffOut, err := exec.Command("git", "-C", dir, "diff", "--name-only", "--diff-filter=d", mergeBase, "--", root).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only %s: %w", mergeBase, err)
	}
	statusOut, err := exec.Command("git", "-C", dir, "status", "--porcelain", "-z", "--untracked-files=all").Output()
	if err != nil {
		return nil, fmt.Errorf("git status --porcelain: %w", err)
	}

	paths := make(map[string]bool)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		clean, err := source.Clean(name)
		if err != nil {
			return
		}
		if clean != root && !strings.HasPrefix(clean, root+"/") {
			return
		}
		kind, known := validate.KindFor(clean)
		if !known || kind == schema.KindConfig || kind == schema.KindPRD {
			return
		}
		paths[path.Clean(clean)] = true
	}
	for _, line := range strings.Split(string(diffOut), "\n") {
		add(line)
	}
	for _, record := range strings.Split(string(statusOut), "\x00") {
		if strings.HasPrefix(record, "?? ") {
			add(strings.TrimPrefix(record, "?? "))
		}
	}
	out := make([]string, 0, len(paths))
	for p := range paths {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// diffFindings decodes the base side of every changed requirement with one
// gitSource at the merge-base (A6) and compares it with the working-tree
// values the command already loaded. Findings carry the current file path so
// --format github can name it.
func diffFindings(dir, baseSHA, docsRoot string, current output.Items, files map[string][]string) ([]workspace.Finding, error) {
	changed, err := changedItemPaths(dir, baseSHA, docsRoot)
	if err != nil {
		return nil, err
	}
	touched := itemFiles(changed)
	if len(touched) == 0 {
		return nil, nil
	}
	baseSrc, err := newGitSource(dir, baseSHA)
	if err != nil {
		return nil, err
	}

	beforeByID := make(map[string]model.Requirement, len(touched))
	for _, p := range changed {
		kind, known := validate.KindFor(p)
		if !known || kind != schema.KindRequirement {
			continue
		}
		data, ok := baseSrc.Read(p)
		if !ok {
			continue // a new file: all of its criteria are additions, not edits
		}
		var req model.Requirement
		if _, probs := yamlio.Load(data, &req); len(probs) > 0 {
			continue // the working-tree loader already reports this file
		}
		beforeByID[req.ID] = req
	}
	currentByID := make(map[string]model.Requirement, len(current.Requirements))
	for _, r := range current.Requirements {
		currentByID[r.ID] = r
	}

	ids := make([]string, 0, len(touched))
	for id := range touched {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var changes []workspace.CriterionChange
	for _, id := range ids {
		before, hadBefore := beforeByID[id]
		after, hadAfter := currentByID[id]
		if !hadBefore && !hadAfter {
			continue
		}
		if !hadBefore {
			before.ID = id
		}
		if !hadAfter {
			after.ID = id
		}
		changes = append(changes, workspace.DiffCriteria(before, after)...)
	}
	found := workspace.DiffFindings(changes)
	for i := range found {
		reqID := strings.SplitN(found[i].Ref, ".", 2)[0]
		if list := files[reqID]; len(list) > 0 {
			found[i].File = list[0]
		}
	}
	return found, nil
}
