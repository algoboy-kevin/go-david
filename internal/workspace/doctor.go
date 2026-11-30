// Package workspace is the pure workspace layer: it discovers a .david
// directory over a source.Source and builds the reference index. It never
// touches the filesystem, never creates anything and holds no package-level
// state.
package workspace

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/ids"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
	"go.yaml.in/yaml/v3"
)

// UnmanagedMarkdown is one .md file under the docs root with no front-matter
// id. ID and Kind are the front matter that file WOULD need; doctor advises,
// it never edits the file.
type UnmanagedMarkdown struct {
	Path string // repo-relative path
	ID   string // path-derived id, e.g. S1
	Kind string // id kind: R, F, S, REV or DOC
}

// FrontMatter is the suggested strict part of the file: the id line the
// document contract requires.
func (u UnmanagedMarkdown) FrontMatter() string { return "id: " + u.ID + "\n" }

// DuplicateID is one id claimed by more than one file in the workspace index.
type DuplicateID struct {
	ID    string
	Files []string
}

// DoctorReport is the whole read-only health report. Fields that need I/O
// (the AGENTS.md block state and the presence of a git remote) are computed by
// the command layer and injected, so this package stays pure.
type DoctorReport struct {
	WorkspaceFound bool
	Root           string
	SchemaVersion  int
	DocsRoot       string
	AgentsBlock    string // block.State spelled as a string, to keep workspace below block
	GitRemote      bool
	Unmanaged      []UnmanagedMarkdown
	Duplicates     []DuplicateID
}

// Doctor builds the health report over an injected source and workspace index.
// It only calls Source.List and Source.Read: no os, no exec, no clock and no
// writes. The unmanaged scan is path-ordered (Source.List is sorted) and the
// duplicate list is id-ordered, so output never depends on map iteration.
func Doctor(src source.Source, ws Dir, idx Index, state string, gitRemote bool) (DoctorReport, error) {
	rep := DoctorReport{
		WorkspaceFound: true,
		Root:           ws.Root,
		SchemaVersion:  ws.Config.SchemaVersion,
		DocsRoot:       ws.Config.DocsRoot,
		AgentsBlock:    state,
		GitRemote:      gitRemote,
		Unmanaged:      []UnmanagedMarkdown{},
		Duplicates:     []DuplicateID{},
	}

	paths, err := src.List()
	if err != nil {
		return DoctorReport{}, fmt.Errorf("list workspace: %w", err)
	}
	docs := ws.Config.DocsRoot
	if ws.Root != "." && ws.Root != "" {
		docs = path.Join(ws.Root, docs)
	}
	prefix := strings.TrimSuffix(docs, "/") + "/"

	// Every known id reserves its number, so a suggested id never reuses one
	// already in the index. Suggestions also reserve their own number, which
	// keeps two unmanaged files of one kind from getting the same advice.
	refs := make([]string, 0, len(idx.Items))
	for _, item := range idx.Items {
		refs = append(refs, item.Ref)
		refs = append(refs, item.Criteria...)
	}

	for _, p := range paths {
		if !strings.HasPrefix(p, prefix) || !strings.HasSuffix(p, ".md") {
			continue
		}
		// PRD.md is a document of kind prd: it has no id by contract.
		if path.Base(p) == "PRD.md" {
			continue
		}
		data, err := src.Read(p)
		if err != nil {
			return DoctorReport{}, fmt.Errorf("read %s: %w", p, err)
		}
		doc, err := yamlio.Split(data)
		if err != nil {
			return DoctorReport{}, fmt.Errorf("split %s: %w", p, err)
		}
		var front struct {
			ID string `yaml:"id"`
		}
		if doc.HasFront {
			// A malformed front matter has no usable id either; it is still
			// unmanaged, and doctor only advises.
			_ = yaml.Unmarshal(doc.Front, &front)
		}
		if front.ID != "" {
			continue
		}
		kind := kindForMarkdown(p)
		id := idForMarkdown(p, kind, refs)
		refs = append(refs, id)
		rep.Unmanaged = append(rep.Unmanaged, UnmanagedMarkdown{Path: p, ID: id, Kind: kind})
	}
	sort.Slice(rep.Unmanaged, func(i, j int) bool { return rep.Unmanaged[i].Path < rep.Unmanaged[j].Path })

	_, findings := BuildIndex(idx.Items)
	for _, f := range findings {
		if f.Code != "duplicate_id" {
			continue
		}
		rep.Duplicates = append(rep.Duplicates, DuplicateID{ID: f.Ref, Files: strings.Split(f.Message, ", ")})
	}
	sort.Slice(rep.Duplicates, func(i, j int) bool { return rep.Duplicates[i].ID < rep.Duplicates[j].ID })
	return rep, nil
}

// kindForMarkdown takes the id kind from a leading id in the filename, or
// from the docs subdirectory. A file outside the five kind directories is
// advice for a supporting document.
func kindForMarkdown(p string) string {
	candidate := filenameID(p)
	if id, err := model.ParseID(candidate); err == nil && id.M == 0 {
		if k := idPrefix(id.Kind); k != "" {
			return k
		}
	}
	switch path.Base(path.Dir(p)) {
	case "requirements":
		return "R"
	case "features":
		return "F"
	case "specs":
		return "S"
	case "reviews":
		return "REV"
	default:
		return "DOC"
	}
}

// idForMarkdown uses a valid id at the start of the filename when there is
// one; otherwise it allocates the next free id for the kind.
func idForMarkdown(p, kind string, refs []string) string {
	candidate := filenameID(p)
	if id, err := model.ParseID(candidate); err == nil && id.M == 0 && idPrefix(id.Kind) == kind {
		return candidate
	}
	next, err := ids.NextFree(kind, refs)
	if err != nil {
		// kindForMarkdown only returns the five kinds NextFree accepts.
		return "DOC1"
	}
	return next
}

// filenameID is the part of the stem before the first dash or dot.
func filenameID(p string) string {
	base := path.Base(p)
	stem := strings.TrimSuffix(base, path.Ext(base))
	return strings.SplitN(stem, "-", 2)[0]
}

func idPrefix(kind model.Kind) string {
	switch kind {
	case model.KindRequirement:
		return "R"
	case model.KindFeature:
		return "F"
	case model.KindSpec:
		return "S"
	case model.KindReview:
		return "REV"
	case model.KindDocument:
		return "DOC"
	}
	return ""
}

// RenderDoctorText is the compact surface: one line per check, then one line
// per unmanaged file and one per duplicate id, in a fixed order.
func RenderDoctorText(rep DoctorReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "workspace: found  %s\n", rep.Root)
	fmt.Fprintf(&b, "schema_version: %d\n", rep.SchemaVersion)
	fmt.Fprintf(&b, "docs_root: %s\n", rep.DocsRoot)
	fmt.Fprintf(&b, "agents_block: %s\n", rep.AgentsBlock)
	remote := "no"
	if rep.GitRemote {
		remote = "yes"
	}
	fmt.Fprintf(&b, "git_remote: %s\n", remote)
	for _, u := range rep.Unmanaged {
		fmt.Fprintf(&b, "unmanaged: %s  front matter: id: %s  kind: %s\n", u.Path, u.ID, u.Kind)
	}
	for _, d := range rep.Duplicates {
		fmt.Fprintf(&b, "duplicate_id: %s  %s\n", d.ID, strings.Join(d.Files, ", "))
	}
	return b.String()
}

// doctorJSON fixes the field order of the versioned --json envelope (A8).
type doctorJSON struct {
	Schema         int                   `json:"schema"`
	Command        string                `json:"command"`
	OK             bool                  `json:"ok"`
	WorkspaceFound bool                  `json:"workspace_found"`
	Root           string                `json:"root"`
	SchemaVersion  int                   `json:"schema_version"`
	DocsRoot       string                `json:"docs_root"`
	AgentsBlock    string                `json:"agents_block"`
	GitRemote      bool                  `json:"git_remote"`
	Unmanaged      []doctorUnmanagedJSON `json:"unmanaged"`
	Duplicates     []doctorDuplicateJSON `json:"duplicates"`
}

type doctorUnmanagedJSON struct {
	Path        string `json:"path"`
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	FrontMatter string `json:"front_matter"`
}

type doctorDuplicateJSON struct {
	ID    string   `json:"id"`
	Files []string `json:"files"`
}

// RenderDoctorJSON renders one schema:1 envelope. The bytes carry no trailing
// newline; the command layer adds one.
func RenderDoctorJSON(rep DoctorReport) ([]byte, error) {
	unmanaged := make([]doctorUnmanagedJSON, 0, len(rep.Unmanaged))
	for _, u := range rep.Unmanaged {
		unmanaged = append(unmanaged, doctorUnmanagedJSON{
			Path: u.Path, ID: u.ID, Kind: u.Kind, FrontMatter: u.FrontMatter(),
		})
	}
	dupes := make([]doctorDuplicateJSON, 0, len(rep.Duplicates))
	for _, d := range rep.Duplicates {
		dupes = append(dupes, doctorDuplicateJSON{ID: d.ID, Files: append([]string(nil), d.Files...)})
	}
	return json.Marshal(doctorJSON{
		Schema: 1, Command: "doctor", OK: true,
		WorkspaceFound: rep.WorkspaceFound,
		Root:           rep.Root,
		SchemaVersion:  rep.SchemaVersion,
		DocsRoot:       rep.DocsRoot,
		AgentsBlock:    rep.AgentsBlock,
		GitRemote:      rep.GitRemote,
		Unmanaged:      unmanaged,
		Duplicates:     dupes,
	})
}
