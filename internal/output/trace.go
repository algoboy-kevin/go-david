// Package output holds the pure text and JSON formatters for the read verbs.
// This file is the trace half: it turns decoded items and one ref into an
// indented tree. It performs no I/O and holds no package-level mutable state.
package output

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// TraceNode is one printed line of the tree. Kind is one of:
//
//	"R","F","S","REV","DOC"  an item row ("feature:", "spec:", ... at Depth>0)
//	"criterion"              a criterion nested under its requirement
//	"section"                a "criteria:", "paths:" or "evidence locations:" heading
//	"evidence"               an evidence line below a criterion
//	"path"                   a code-path line
//	"location"               a "path:line" line below "evidence locations:"
//
// Ref is the ID for an item or criterion, the section name for a section, and
// the path for the other line kinds. State is the item/criterion state. Title
// is the human title for an item/criterion and the exact printed text for the
// remaining kinds. compact carries the extra columns of a root item row so a
// root is byte-identical to the compact line show prints for that item.
type TraceNode struct {
	Depth int
	Kind  string
	Ref   string
	State string
	Title string

	compact string
}

// Evidence is one parsed evidence location. A malformed evidence string is
// never guessed: BuildTrace silently skips it (validate reports it instead).
type Evidence struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// BuildTrace resolves ref and returns the tree in print order plus every
// evidence location found on the way. An unknown ref is an error from Resolve;
// the command layer turns it into an A8 finding.
func BuildTrace(ref string, items Items) ([]TraceNode, []Evidence, error) {
	it, err := Resolve(ref, items)
	if err != nil {
		return nil, nil, err
	}
	// Criteria are never top-level rows: tracing one shows its requirement.
	if it.Criterion != nil {
		it = ShowItem{Kind: "R", Requirement: it.Requirement}
	}

	var nodes []TraceNode
	var ev []Evidence
	seenPath := make(map[string]bool)
	seenEv := make(map[string]bool)

	switch {
	case it.Requirement != nil:
		r := it.Requirement
		nodes = append(nodes, rootNode("R", r.ID, string(r.State), r.Title,
			columns([]string{string(r.Priority), r.Phase})))

		// A requirement's features come from its own features field, not from
		// the reverse index over Feature.Requirements.
		features := featuresByIDs(items.Features, r.Features)
		for _, f := range features {
			nodes = append(nodes, relationNode("F", f.ID, string(f.State), f.Title))
		}
		if len(r.Criteria) > 0 {
			nodes = append(nodes, sectionNode("criteria"))
			for _, c := range r.Criteria {
				nodes = append(nodes, TraceNode{Depth: 2, Kind: "criterion",
					Ref: c.ID, State: string(c.State), Title: c.Text})
				if loc, ok := parseEvidence(c.Evidence); ok {
					nodes = append(nodes, TraceNode{Depth: 3, Kind: "evidence",
						Ref: loc.Path, State: "", Title: c.Evidence})
					ev = appendEvidence(ev, seenEv, loc)
				}
			}
		}
		// A requirement has no specs field: specs are the reverse index.
		specs := specsForRequirement(items.Specs, r.ID)
		for _, s := range specs {
			nodes = append(nodes, relationNode("S", s.ID, string(s.State), s.Title))
		}
		paths := make([]string, 0)
		for _, f := range features {
			paths = appendPaths(paths, seenPath, f.Paths)
		}
		for _, s := range specs {
			paths = appendPaths(paths, seenPath, s.Paths)
		}
		nodes = appendPathSection(nodes, paths)
		ev = appendEvidenceForRequirements(ev, seenEv, []model.Requirement{*r})
		nodes = appendEvidenceSection(nodes, ev)

	case it.Feature != nil:
		f := it.Feature
		nodes = append(nodes, rootNode("F", f.ID, string(f.State), f.Title, f.Layer))
		reqs := requirementsByIDs(items.Requirements, f.Requirements)
		for _, r := range reqs {
			nodes = append(nodes, relationNode("R", r.ID, string(r.State), r.Title))
		}
		specs := specsByIDs(items.Specs, f.Specs)
		for _, s := range specs {
			nodes = append(nodes, relationNode("S", s.ID, string(s.State), s.Title))
		}
		paths := appendPaths(make([]string, 0), seenPath, f.Paths)
		for _, s := range specs {
			paths = appendPaths(paths, seenPath, s.Paths)
		}
		nodes = appendPathSection(nodes, paths)
		ev = appendEvidenceForRequirements(ev, seenEv, reqs)
		nodes = appendEvidenceSection(nodes, ev)

	case it.Spec != nil:
		s := it.Spec
		nodes = append(nodes, rootNode("S", s.ID, string(s.State), s.Title, ""))
		reqs := requirementsByIDs(items.Requirements, s.Requirements)
		for _, r := range reqs {
			nodes = append(nodes, relationNode("R", r.ID, string(r.State), r.Title))
		}
		features := featuresForSpec(items.Features, s.ID)
		for _, f := range features {
			nodes = append(nodes, relationNode("F", f.ID, string(f.State), f.Title))
		}
		paths := appendPaths(make([]string, 0), seenPath, s.Paths)
		for _, f := range features {
			paths = appendPaths(paths, seenPath, f.Paths)
		}
		nodes = appendPathSection(nodes, paths)
		ev = appendEvidenceForRequirements(ev, seenEv, reqs)
		nodes = appendEvidenceSection(nodes, ev)

	case it.Review != nil:
		v := it.Review
		nodes = append(nodes, rootNode("REV", v.ID, string(v.State), v.Title, string(v.Severity)))
		for _, id := range sortedUnique(v.Blocks) {
			nodes = append(nodes, relationNode(relationKind(id), id, "", ""))
		}

	case it.Document != nil:
		d := it.Document
		nodes = append(nodes, rootNode("DOC", d.ID, string(d.State), d.Title, d.Kind))
		for _, id := range sortedUnique(d.Links) {
			nodes = append(nodes, relationNode(relationKind(id), id, "", ""))
		}
	}
	return nodes, ev, nil
}

// RenderTrace prints the tree, two spaces per level. Empty relations print no
// line; the root always prints. Output is "\\n"-terminated and carries no
// trailing spaces.
func RenderTrace(nodes []TraceNode) string {
	if len(nodes) == 0 {
		return ""
	}
	lines := make([]string, 0, len(nodes))
	for _, n := range nodes {
		var text string
		switch n.Kind {
		case "R", "F", "S", "REV", "DOC":
			text = columns([]string{n.Ref, n.State, n.compact, n.Title})
			if n.Depth > 0 && n.Kind != "" {
				text = relationLabel(n.Kind) + ": " + text
			}
		case "criterion":
			text = columns([]string{n.Ref, n.State, n.Title})
		case "evidence":
			text = "evidence: " + n.Title
		default:
			text = n.Title
		}
		lines = append(lines, strings.Repeat("  ", n.Depth)+text)
	}
	return strings.Join(lines, "\n") + "\n"
}

// TraceJSON renders the {"schema":1,"command":"trace",...} envelope. There is
// exactly one node object per printed line, so the JSON is derivable from the
// tree RenderTrace prints. The bytes carry no trailing newline; the command
// layer adds one.
func TraceJSON(ref string, nodes []TraceNode, ev []Evidence) ([]byte, error) {
	env := traceEnvelope{
		Schema:   1,
		Command:  "trace",
		OK:       true,
		Ref:      ref,
		Nodes:    make([]traceJSONNode, 0, len(nodes)),
		Evidence: ev,
	}
	for _, n := range nodes {
		env.Nodes = append(env.Nodes, traceJSONNode{
			Depth: n.Depth, Kind: n.Kind, Ref: n.Ref, State: n.State, Title: n.Title,
		})
	}
	return json.Marshal(env)
}

type traceJSONNode struct {
	Depth int    `json:"depth"`
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	State string `json:"state"`
	Title string `json:"title"`
}

type traceEnvelope struct {
	Schema   int             `json:"schema"`
	Command  string          `json:"command"`
	OK       bool            `json:"ok"`
	Ref      string          `json:"ref"`
	Nodes    []traceJSONNode `json:"nodes"`
	Evidence []Evidence      `json:"evidence"`
}

// rootNode is the first line: the same five-column compact line show prints
// for a requirement, four columns for a feature and three for the rest.
func rootNode(kind, id, state, title, extra string) TraceNode {
	return TraceNode{Depth: 0, Kind: kind, Ref: id, State: state, Title: title, compact: strings.TrimSpace(extra)}
}

// relationNode is a linked item one level below the root: three columns, with
// the relation word added by RenderTrace from the kind.
func relationNode(kind, id, state, title string) TraceNode {
	return TraceNode{Depth: 1, Kind: kind, Ref: id, State: state, Title: title}
}

func sectionNode(name string) TraceNode {
	return TraceNode{Depth: 1, Kind: "section", Ref: name, Title: name + ":"}
}

// relationKind names the kind from a ref prefix, so a review's blocks line says
// "requirement: R14" and a document's link to a spec says "spec: S4". A ref
// that is not a known ID falls back to a plain row with no relation word.
func relationKind(ref string) string {
	if id, err := model.ParseID(ref); err == nil {
		switch id.Kind {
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
	}
	return ""
}

func relationLabel(kind string) string {
	switch kind {
	case "R":
		return "requirement"
	case "F":
		return "feature"
	case "S":
		return "spec"
	case "REV":
		return "review"
	case "DOC":
		return "document"
	}
	return strings.ToLower(kind)
}

// sortByID returns a copy ordered by numeric ID then raw ref, so a tree built
// from a reverse index does not depend on the order of the input slices.
func sortByID[T any](values []T, id func(T) string) []T {
	out := append([]T(nil), values...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := id(out[i]), id(out[j])
		na, nb := number(a), number(b)
		if na != nb {
			return na < nb
		}
		return a < b
	})
	return out
}

func featuresByIDs(features []model.Feature, ids []string) []model.Feature {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []model.Feature
	for _, f := range sortByID(features, func(f model.Feature) string { return f.ID }) {
		if want[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

func specsByIDs(specs []model.Spec, ids []string) []model.Spec {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []model.Spec
	for _, s := range sortByID(specs, func(s model.Spec) string { return s.ID }) {
		if want[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

func requirementsByIDs(reqs []model.Requirement, ids []string) []model.Requirement {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []model.Requirement
	for _, r := range sortByID(reqs, func(r model.Requirement) string { return r.ID }) {
		if want[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

func specsForRequirement(specs []model.Spec, reqID string) []model.Spec {
	var out []model.Spec
	for _, s := range sortByID(specs, func(s model.Spec) string { return s.ID }) {
		for _, r := range s.Requirements {
			if r == reqID {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

func featuresForSpec(features []model.Feature, specID string) []model.Feature {
	var out []model.Feature
	for _, f := range sortByID(features, func(f model.Feature) string { return f.ID }) {
		for _, s := range f.Specs {
			if s == specID {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

func sortedUnique(refs []string) []string {
	seen := make(map[string]bool, len(refs))
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// appendPaths de-duplicates paths in first-seen order (A8 trace rule).
func appendPaths(dst []string, seen map[string]bool, paths []string) []string {
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		dst = append(dst, p)
	}
	return dst
}

func appendPathSection(nodes []TraceNode, paths []string) []TraceNode {
	if len(paths) == 0 {
		return nodes
	}
	nodes = append(nodes, sectionNode("paths"))
	for _, p := range paths {
		nodes = append(nodes, TraceNode{Depth: 2, Kind: "path", Ref: p, Title: p})
	}
	return nodes
}

// parseEvidence accepts only `"<quoted line>" -- <path>:<line>` with a
// non-empty quote, a non-empty path and a positive decimal line with no
// leading zero. Anything else is skipped silently by BuildTrace.
func parseEvidence(s string) (Evidence, bool) {
	const sep = `" -- `
	i := strings.LastIndex(s, sep)
	if i < 2 || s[0] != '"' {
		return Evidence{}, false
	}
	rest := s[i+len(sep):]
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 {
		return Evidence{}, false
	}
	path, digits := rest[:colon], rest[colon+1:]
	if len(digits) == 0 || digits[0] == '0' {
		return Evidence{}, false
	}
	for _, ch := range digits {
		if ch < '0' || ch > '9' {
			return Evidence{}, false
		}
	}
	line, err := strconv.Atoi(digits)
	if err != nil || line < 1 {
		return Evidence{}, false
	}
	return Evidence{Path: path, Line: line}, true
}

func appendEvidence(dst []Evidence, seen map[string]bool, loc Evidence) []Evidence {
	key := loc.Path + ":" + strconv.Itoa(loc.Line)
	if seen[key] {
		return dst
	}
	seen[key] = true
	return append(dst, loc)
}

func appendEvidenceForRequirements(dst []Evidence, seen map[string]bool, reqs []model.Requirement) []Evidence {
	for _, r := range reqs {
		for _, c := range r.Criteria {
			if loc, ok := parseEvidence(c.Evidence); ok {
				dst = appendEvidence(dst, seen, loc)
			}
		}
	}
	return dst
}

func appendEvidenceSection(nodes []TraceNode, ev []Evidence) []TraceNode {
	if len(ev) == 0 {
		return nodes
	}
	nodes = append(nodes, sectionNode("evidence locations"))
	for _, loc := range ev {
		text := loc.Path + ":" + strconv.Itoa(loc.Line)
		nodes = append(nodes, TraceNode{Depth: 2, Kind: "location", Ref: loc.Path,
			State: strconv.Itoa(loc.Line), Title: text})
	}
	return nodes
}
