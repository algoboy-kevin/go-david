package template

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// File is one path the skeleton wants, with its exact bytes.
type File struct {
	Path string // repo-relative, slash separated
	Data []byte
	Mode os.FileMode
}

// SkeletonConfig is what init knows before it reads the disk. The command
// layer derives Slug and Name from the repository directory; the other fields
// come from flags or fixed defaults. Skeleton itself performs no I/O.
type SkeletonConfig struct {
	Slug, Name, DocsRoot, ReleaseBranch, AgentsMD string
	Gates                                         []string          // approval_gates; --gates strict sets {"strict"}
	Statuses                                      map[string]string // active_card_statuses; the default preset
	Phases                                        []string
}

const (
	configFileMode = 0o644
	schemaFileMode = 0o644
)

// Skeleton returns every file init would create, in a fixed order:
// .david/config.yaml first, then .david/schema/<kind>.json sorted by name,
// then nothing else (directories are implied by these paths and by Dirs).
// Every schema file carries the exact embedded bytes from schema.Get.
func Skeleton(cfg SkeletonConfig) []File {
	files := make([]File, 0, 1+len(schema.All()))
	files = append(files, File{
		Path: workspace.ConfigPath,
		Data: []byte(renderConfig(cfg)),
		Mode: configFileMode,
	})

	kinds := append([]schema.Kind(nil), schema.All()...)
	sort.Slice(kinds, func(i, j int) bool { return schema.Name(kinds[i]) < schema.Name(kinds[j]) })
	for _, k := range kinds {
		files = append(files, File{
			Path: path.Join(".david", "schema", schema.Name(k)),
			Data: schema.Get(k),
			Mode: schemaFileMode,
		})
	}
	return files
}

// renderConfig renders the flat config mapping. Every key config.schema.json
// requires is emitted, in that schema's own order, and required_sections is
// deliberately absent (GD-19 does not guess sections). All string values are
// double-quoted so a value derived from a directory name cannot turn into a
// YAML 1.1 reserved word or a number.
func renderConfig(cfg SkeletonConfig) string {
	var b strings.Builder
	fmt.Fprintln(&b, "schema_version: 1")
	fmt.Fprintf(&b, "slug: %s\n", yamlString(cfg.Slug))
	fmt.Fprintf(&b, "name: %s\n", yamlString(cfg.Name))
	fmt.Fprintf(&b, "docs_root: %s\n", yamlString(cfg.DocsRoot))
	fmt.Fprintf(&b, "release_branch: %s\n", yamlString(cfg.ReleaseBranch))
	if len(cfg.Statuses) == 0 {
		fmt.Fprintln(&b, "active_card_statuses: {}")
	} else {
		fmt.Fprintln(&b, "active_card_statuses:")
		keys := make([]string, 0, len(cfg.Statuses))
		for k := range cfg.Statuses {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "  %s: %s\n", k, yamlString(cfg.Statuses[k]))
		}
	}
	fmt.Fprintf(&b, "approval_gates: %s\n", yamlFlowSeq(cfg.Gates))
	fmt.Fprintf(&b, "phases: %s\n", yamlFlowSeq(cfg.Phases))
	fmt.Fprintf(&b, "agents_md: %s\n", yamlString(cfg.AgentsMD))
	return b.String()
}

// yamlString quotes one YAML double-quoted scalar. yamlDouble only escapes
// the contents; the surrounding quotes are added here.
func yamlString(s string) string { return `"` + yamlDouble(s) + `"` }

// yamlFlowSeq renders a YAML flow sequence of quoted strings.
func yamlFlowSeq(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, yamlString(item))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Dirs returns the docs subdirectories to create, in fixed order. The names
// come from For so they can never drift from the directories `david new`
// writes. Duplicate directories are dropped; an unknown kind contributes none.
func Dirs(docsRoot string) []string {
	kinds := []string{"R", "F", "S", "REV", "DOC"}
	dirs := make([]string, 0, len(kinds))
	seen := make(map[string]bool, len(kinds))
	for _, kind := range kinds {
		t, ok := For(kind)
		if !ok || seen[t.Dir] {
			continue
		}
		seen[t.Dir] = true
		dirs = append(dirs, path.Join(docsRoot, t.Dir))
	}
	return dirs
}
