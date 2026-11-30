package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/template"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// initGuides is init's guide step. It writes each embedded guide only when the
// target is absent: an outdated or hand-edited guide is left byte-for-byte
// alone, and check reports it. The lines it prints use init's create/skip
// vocabulary and are identical in preview and write mode. With preview set no
// file is created and created stays 0.
func initGuides(root string, preview bool, stdout io.Writer) (created, skipped int, err error) {
	for _, name := range template.GuideNames() {
		rel := path.Join(template.GuideDir, name)
		target := filepath.Join(root, filepath.FromSlash(rel))

		_, statErr := os.Lstat(target)
		if statErr == nil {
			fmt.Fprintf(stdout, "skip  %s\n", rel)
			skipped++
			continue
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			return created, skipped, fmt.Errorf("stat %s: %w", rel, statErr)
		}

		fmt.Fprintf(stdout, "create  %s\n", rel)
		if preview {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return created, skipped, fmt.Errorf("create %s: %w", filepath.Dir(rel), err)
		}
		body, ok := template.Guide(name)
		if !ok {
			return created, skipped, fmt.Errorf("load embedded guide %s: no such guide", name)
		}
		if err := atomicCreate(target, body); err != nil {
			if errors.Is(err, os.ErrExist) {
				// A file appeared between the Lstat and the write: leave it alone.
				skipped++
				continue
			}
			return created, skipped, fmt.Errorf("create %s: %w", rel, err)
		}
		if err := os.Chmod(target, 0o644); err != nil {
			return created, skipped, fmt.Errorf("chmod %s: %w", rel, err)
		}
		created++
	}
	return created, skipped, nil
}

// checkGuideDrift is the adapter check.go calls: it reads the guides through
// the workspace Source, applies the pure template.GuideOutdated rule and
// returns findings in GuideNames order (check sorts the full stream). It does
// no stdout I/O and returns only warnings.
func checkGuideDrift(src source.Source) []workspace.Finding {
	files := make(map[string][]byte, len(template.GuideNames()))
	for _, name := range template.GuideNames() {
		body, err := src.Read(path.Join(template.GuideDir, name))
		if err != nil {
			// An unreadable or absent guide is drift with an empty got hash;
			// the pure rule reports it.
			continue
		}
		files[name] = body
	}

	var out []workspace.Finding
	for _, d := range template.GuideOutdated(files) {
		file := path.Join(template.GuideDir, d.Name)
		out = append(out, workspace.Finding{
			Code:     "guide_outdated",
			Severity: workspace.SevWarning,
			Ref:      d.Name,
			File:     file,
			Message:  fmt.Sprintf("guide hash %s does not match embedded %s", hashOrAbsent(d.GotHash), d.WantHash),
			Fix:      fmt.Sprintf("restore %s from this david release; init writes guides only when absent", file),
		})
	}
	return out
}

func hashOrAbsent(hash string) string {
	if hash == "" {
		return "absent"
	}
	return hash
}
