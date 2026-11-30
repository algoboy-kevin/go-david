// Package workspace is the pure workspace layer: it discovers a .david
// directory over a source.Source and builds the reference index. It never
// touches the filesystem, never creates anything and holds no package-level
// state.
package workspace

import (
	"fmt"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// Severity is error or warning.
type Severity string

const (
	SevError   Severity = "error"
	SevWarning Severity = "warning"
)

// Finding is one check result. Every finding has a stable code, the item it is
// about, the file it was read from, the field, a one-line message and a fix.
type Finding struct {
	Code     string // "duplicate_id", "unresolved_ref", "dependency_cycle"
	Severity Severity
	Ref      string // the id the finding is about ("" when unknown)
	File     string // repo-relative path ("" when not about one file)
	Field    string // the field name, e.g. "features"
	Message  string // one line, no trailing period
	Fix      string // one line, starts with a verb
}

// RefItem is the minimum one item must expose for the ref pass. It is a pure
// input: the command layer builds it from output.Items.
type RefItem struct {
	Ref          string
	Kind         string // "R","F","S","REV","DOC"
	File         string
	Features     []string
	Needs        []string
	Specs        []string
	Requirements []string
	Links        []string
	SupersededBy string
	Criteria     []string // criterion ids nested in this item
}

// Index is every item plus the ref table built from it.
type Index struct {
	Items []RefItem
	ByRef map[string][]RefItem // a slice because duplicates are exactly what the pass looks for
}

// kindRank fixes the item order independently of the input slice.
func kindRank(kind string) int {
	switch kind {
	case "R":
		return 0
	case "F":
		return 1
	case "S":
		return 2
	case "REV":
		return 3
	case "DOC":
		return 4
	}
	return 5
}

// sortKey is (kind, numeric ID); File and Ref break ties.
func sortKey(it RefItem) (int, int) {
	id, err := model.ParseID(it.Ref)
	if err != nil {
		return kindRank(it.Kind), 0
	}
	return kindRank(it.Kind), id.N
}

// BuildIndex sorts items by (Kind, numeric ID, File) and returns duplicate_id
// findings for any ref — item or criterion — claimed by more than one item.
// Two claims in one file are a duplicate too: a criterion may be numbered
// twice inside its requirement.
func BuildIndex(items []RefItem) (Index, []Finding) {
	sorted := append([]RefItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		ri, ni := sortKey(sorted[i])
		rj, nj := sortKey(sorted[j])
		if ri != rj {
			return ri < rj
		}
		if ni != nj {
			return ni < nj
		}
		if sorted[i].File != sorted[j].File {
			return sorted[i].File < sorted[j].File
		}
		return sorted[i].Ref < sorted[j].Ref
	})

	idx := Index{Items: sorted, ByRef: make(map[string][]RefItem, len(sorted))}
	for _, it := range sorted {
		idx.ByRef[it.Ref] = append(idx.ByRef[it.Ref], it)
	}

	claims := make(map[string][]string, len(sorted))
	for _, it := range sorted {
		claims[it.Ref] = append(claims[it.Ref], it.File)
		for _, criterion := range it.Criteria {
			claims[criterion] = append(claims[criterion], it.File)
		}
	}

	refs := make([]string, 0, len(claims))
	for ref := range claims {
		refs = append(refs, ref)
	}
	sort.Strings(refs)

	var findings []Finding
	for _, ref := range refs {
		files := claims[ref]
		if len(files) < 2 {
			continue
		}
		findings = append(findings, Finding{
			Code:     "duplicate_id",
			Severity: SevError,
			Ref:      ref,
			File:     files[0],
			Field:    "",
			Message:  strings.Join(uniqueStrings(files), ", "),
			Fix:      "delete or renumber the second item",
		})
	}
	return idx, findings
}

// uniqueStrings keeps first-occurrence order, which is already stable because
// BuildIndex sorts its items first.
func uniqueStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// refKind maps a parsed model kind to the RefItem kind spelling.
func refKind(kind model.Kind) string {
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

// expectedKind is the kind a field must name. An empty kind accepts any ID:
// links may point at any item and superseded_by resolves by ID only. A need
// binds to an item of its owner's own kind, which is also what the cycle pass
// walks (R over R, F over F, S over S).
func expectedKind(field, owner string) model.Kind {
	switch field {
	case "features":
		return model.KindFeature
	case "specs":
		return model.KindSpec
	case "requirements":
		return model.KindRequirement
	case "needs":
		switch owner {
		case "R":
			return model.KindRequirement
		case "F":
			return model.KindFeature
		case "S":
			return model.KindSpec
		}
	}
	return ""
}

// resolves reports whether ref names a known ID of the matching kind. A
// criterion resolves through its parent requirement's Criteria and satisfies
// an expectation of R. "By ID only" means no state is consulted: a superseded
// item is still a known ID.
func resolves(idx Index, ref string, want model.Kind) bool {
	id, err := model.ParseID(ref)
	if err != nil {
		return false
	}
	if want != "" && id.Kind != want {
		// A nested criterion is a requirement ref for link purposes.
		if !(want == model.KindRequirement && id.Kind == model.KindCriterion) {
			return false
		}
	}
	if id.Kind == model.KindCriterion {
		parent := fmt.Sprintf("R%d", id.N)
		for _, it := range idx.ByRef[parent] {
			if it.Kind != "R" {
				continue
			}
			for _, criterion := range it.Criteria {
				if criterion == ref {
					return true
				}
			}
		}
		return false
	}
	kind := refKind(id.Kind)
	for _, it := range idx.ByRef[ref] {
		if it.Kind == kind {
			return true
		}
	}
	return false
}

// CheckRefs resolves every ref in Features, Needs, Specs, Requirements, Links
// and SupersededBy, returning unresolved_ref (error) per missing ref.
func CheckRefs(idx Index) []Finding {
	fields := []struct {
		name string
		refs func(RefItem) []string
	}{
		{"features", func(it RefItem) []string { return it.Features }},
		{"needs", func(it RefItem) []string { return it.Needs }},
		{"specs", func(it RefItem) []string { return it.Specs }},
		{"requirements", func(it RefItem) []string { return it.Requirements }},
		{"links", func(it RefItem) []string { return it.Links }},
	}
	var out []Finding
	seen := make(map[string]bool)
	add := func(it RefItem, field, ref string) {
		if ref == "" || resolves(idx, ref, expectedKind(field, it.Kind)) {
			return
		}
		key := it.File + "\x00" + field + "\x00" + ref
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Finding{
			Code:     "unresolved_ref",
			Severity: SevError,
			Ref:      ref,
			File:     it.File,
			Field:    field,
			Message:  fmt.Sprintf("%s names %s, which does not exist", field, ref),
			Fix:      "add the missing item or remove the reference",
		})
	}
	for _, it := range idx.Items {
		for _, field := range fields {
			for _, ref := range field.refs(it) {
				add(it, field.name, ref)
			}
		}
		add(it, "superseded_by", it.SupersededBy)
	}
	return out
}

// CheckCycles finds cycles in Needs, separately per kind (R over R, F over F,
// S over S), returning one dependency_cycle finding per cycle naming the chain.
// Each simple cycle is emitted once, anchored at its lowest-numbered member.
// maxCycleFindings bounds the enumeration. Simple-cycle enumeration is
// exponential in the worst case (a dense dependency set has millions of simple
// cycles), so check lists the first N and one summary finding instead of
// hanging. The order is deterministic, so the same workspace always reports the
// same N.
const maxCycleFindings = 50

func CheckCycles(idx Index) []Finding {
	var out []Finding
	capped := false
	for _, kind := range []string{"R", "F", "S"} {
		nodes := make([]string, 0)
		seen := make(map[string]bool)
		for _, it := range idx.Items {
			if it.Kind != kind || seen[it.Ref] {
				continue
			}
			seen[it.Ref] = true
			nodes = append(nodes, it.Ref)
		}
		pos := make(map[string]int, len(nodes))
		for i, node := range nodes {
			pos[node] = i
		}

		edges := make([]map[string]bool, len(nodes))
		for _, it := range idx.Items {
			if it.Kind != kind {
				continue
			}
			i, ok := pos[it.Ref]
			if !ok {
				continue
			}
			if edges[i] == nil {
				edges[i] = make(map[string]bool)
			}
			for _, need := range it.Needs {
				if _, ok := pos[need]; ok {
					edges[i][need] = true
				}
			}
		}
		adj := make([][]string, len(nodes))
		for i, set := range edges {
			for target := range set {
				adj[i] = append(adj[i], target)
			}
			sort.Slice(adj[i], func(a, b int) bool { return pos[adj[i][a]] < pos[adj[i][b]] })
		}

		for start := range nodes {
			path := []string{nodes[start]}
			inPath := map[string]bool{nodes[start]: true}
			var walk func(int)
			walk = func(i int) {
				for _, target := range adj[i] {
					if capped {
						return
					}
					j := pos[target]
					if j == start {
						if len(out) >= maxCycleFindings {
							out = append(out, Finding{
								Code:     "dependency_cycle",
								Severity: SevError,
								Field:    "needs",
								Message:  fmt.Sprintf("more than %d cycles: only the first %d are listed", maxCycleFindings, maxCycleFindings),
								Fix:      "fix the cycles named above and run david check again",
							})
							capped = true
							return
						}
						chain := append(append([]string(nil), path...), target)
						out = append(out, Finding{
							Code:     "dependency_cycle",
							Severity: SevError,
							Ref:      nodes[start],
							File:     "",
							Field:    "needs",
							Message:  strings.Join(chain, " -> "),
							Fix:      "remove one edge in the cycle",
						})
						continue
					}
					if j < start || inPath[target] {
						continue
					}
					inPath[target] = true
					path = append(path, target)
					walk(j)
					path = path[:len(path)-1]
					delete(inPath, target)
				}
			}
			walk(start)
			if capped {
				return out
			}
		}
	}
	return out
}

// SortFindings returns a copy in the fixed print order: severity (error first),
// then code, then file, then ref, then message.
func SortFindings(findings []Finding) []Finding {
	out := append([]Finding(nil), findings...)
	rank := func(s Severity) int {
		switch s {
		case SevError:
			return 0
		case SevWarning:
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ra, rb := rank(a.Severity), rank(b.Severity); ra != rb {
			return ra < rb
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Ref != b.Ref {
			return a.Ref < b.Ref
		}
		return a.Message < b.Message
	})
	return out
}
