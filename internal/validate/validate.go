// Package validate checks one item file at a time against the schema for its
// kind. It is pure: Validate takes bytes, never a path on disk, so an editor, a
// hook or an agent loop can run it without a workspace. It returns every
// problem it finds, never only the first.
package validate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
	"go.yaml.in/yaml/v3"
)

// File is one item file's bytes plus the path it was read from.
type File struct {
	Path string // repo-relative, already cleaned
	Data []byte
}

// Result is one file's outcome.
type Result struct {
	Path     string
	Problems model.Problems
}

// KindFor infers the schema kind from a repo-relative path: requirements/R14-x.yaml
// -> KindRequirement, features/F8-x.md -> KindFeature, specs/, reviews/, supporting/,
// PRD.md -> KindPRD, .david/config.yaml -> KindConfig. Unknown paths return ok=false.
//
// The directory names are the ones PRD section 6 fixes, so the docs root being
// configurable does not change them: the parent directory of the file is what
// decides the kind.
func KindFor(p string) (schema.Kind, bool) {
	clean := path.Clean(p)
	dir, base := path.Split(clean)
	if base == "PRD.md" {
		return schema.KindPRD, true
	}
	switch path.Base(path.Clean(dir)) {
	case "requirements":
		return schema.KindRequirement, true
	case "features":
		return schema.KindFeature, true
	case "specs":
		return schema.KindSpec, true
	case "reviews":
		return schema.KindReview, true
	case "supporting":
		return schema.KindDocument, true
	}
	if base == "config.yaml" && path.Base(path.Clean(dir)) == ".david" {
		return schema.KindConfig, true
	}
	return "", false
}

// markdownKind reports whether a kind's files use YAML front matter and a
// Markdown body. Requirements and the PRD are whole-file YAML/Markdown and are
// not front-matter items.
func markdownKind(k schema.Kind) bool {
	switch k {
	case schema.KindFeature, schema.KindSpec, schema.KindReview, schema.KindDocument:
		return true
	}
	return false
}

// unterminatedFrontMatter reports a file that opens a front-matter block with
// an exact --- line and never closes it with another. The body of such a file
// is swallowed by the YAML front matter, which is why the typed decode sees a
// valid document and set refuses to edit it.
func unterminatedFrontMatter(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	first, rest, ok := bytes.Cut(data, []byte("\n"))
	if !ok || strings.TrimSuffix(string(first), "\r") != "---" {
		return false
	}
	for {
		line, tail, hasNext := bytes.Cut(rest, []byte("\n"))
		if strings.TrimSuffix(string(line), "\r") == "---" {
			return false
		}
		if !hasNext {
			return true
		}
		rest = tail
	}
}

// Validate checks one file against its kind's schema rules and returns every
// problem, sorted by field then message. It never stops at the first.
//
// The rules are: the YAML/front-matter decode (yamlio.Load, whose problems are
// passed through unchanged), the id against the pattern the schema declares and
// the file stem against the id, every enum the schema declares, the schema's
// required fields, its additionalProperties: false, and — for a requirement —
// that criteria are nested under the requirement's own id and that a passed or
// waived criterion carries evidence.
func Validate(f File) Result {
	res := Result{Path: f.Path}
	kind, known := KindFor(f.Path)
	if !known {
		res.Problems.Add(f.Path, "", fmt.Sprintf("no schema is defined for %q", f.Path),
			"move the file under requirements/, features/, specs/, reviews/ or supporting/, or name it PRD.md or .david/config.yaml")
		return res
	}
	sc, err := loadSchema(kind)
	if err != nil {
		res.Problems.Add(f.Path, "", fmt.Sprintf("schema %s is unreadable: %v", schema.Name(kind), err),
			"reinstall david: the schema ships inside the binary")
		return res
	}

	// A Markdown item that opens a front-matter block and never closes it
	// decodes as valid YAML — the body becomes part of the front matter — so
	// the schema pass cannot see the defect. set refuses to edit the file, and
	// this is the normal gate that must report it first. Requirements are
	// whole-file YAML and may legally start with a --- document marker, so
	// they are excluded.
	if markdownKind(kind) && unterminatedFrontMatter(f.Data) {
		res.Problems.Add(f.Path, "front matter", "no closing --- line",
			"close the front matter with a line that is exactly ---")
	}

	// The typed decode is what names an unknown key, a duplicate key, a tab and
	// a non-mapping file. Its problems are the file's, so only Path is filled in.
	doc, loadProbs := yamlio.Load(f.Data, newItem(kind))
	fromLoad := make(map[string]bool, len(loadProbs))
	for _, p := range loadProbs {
		fromLoad[p.Field] = true
		res.Problems = append(res.Problems, model.Problem{Path: f.Path, Field: p.Field, Message: p.Message, Fix: p.Fix})
	}

	root := strictMapping(doc.Front)
	if root == nil {
		sort.Sort(res.Problems)
		return res
	}
	v := &fileValidator{path: f.Path, kind: kind, schema: sc, problems: &res.Problems, fromLoad: fromLoad}
	v.walkObject(sc, root, "")
	v.checkID(root)
	if kind == schema.KindRequirement {
		v.checkCriteria(root)
	}
	sort.Sort(res.Problems)
	return res
}

// ValidateAll validates every file, sorted by path, and returns the results plus
// the number of files that failed.
func ValidateAll(files []File) ([]Result, int) {
	results := make([]Result, 0, len(files))
	failed := 0
	for _, f := range files {
		r := Validate(f)
		if len(r.Problems) > 0 {
			failed++
		}
		results = append(results, r)
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].Path < results[j].Path })
	return results, failed
}

// Text renders the text output of one run: one line per problem in the
// collection's stable order, then the summary line. It is pure so the golden
// files can compare it byte for byte.
func Text(results []Result) string {
	var b strings.Builder
	problems := 0
	for _, r := range results {
		for _, p := range r.Problems {
			b.WriteString(p.String())
			b.WriteByte('\n')
			problems++
		}
	}
	fmt.Fprintf(&b, "%d files, %d problems\n", len(results), problems)
	return b.String()
}

// jsonResult is one file in the --json results array.
type jsonResult struct {
	Path     string          `json:"path"`
	Problems []model.Problem `json:"problems"`
}

// jsonEnvelope is the schema:1 shape validate --json prints.
type jsonEnvelope struct {
	Schema   int          `json:"schema"`
	Command  string       `json:"command"`
	OK       bool         `json:"ok"`
	Files    int          `json:"files"`
	Problems int          `json:"problems"`
	Results  []jsonResult `json:"results"`
}

// JSON renders the schema:1 envelope for one run. The bytes carry no trailing
// newline; the command layer adds one.
func JSON(results []Result) ([]byte, error) {
	problems := 0
	out := make([]jsonResult, 0, len(results))
	for _, r := range results {
		probs := make([]model.Problem, 0, len(r.Problems))
		for _, p := range r.Problems {
			probs = append(probs, p)
			problems++
		}
		out = append(out, jsonResult{Path: r.Path, Problems: probs})
	}
	return json.Marshal(jsonEnvelope{
		Schema:   1,
		Command:  "validate",
		OK:       problems == 0,
		Files:    len(results),
		Problems: problems,
		Results:  out,
	})
}

// newItem returns the struct the kind's schema describes, so the typed decode
// rejects exactly the fields that schema declares.
func newItem(k schema.Kind) any {
	switch k {
	case schema.KindRequirement:
		return &model.Requirement{}
	case schema.KindFeature:
		return &model.Feature{}
	case schema.KindSpec:
		return &model.Spec{}
	case schema.KindReview:
		return &model.ReviewItem{}
	case schema.KindDocument, schema.KindPRD:
		return &model.Document{}
	case schema.KindConfig:
		return &model.Config{}
	}
	return &model.Document{}
}

// schemaNode is the part of a Draft 2020-12 schema the runtime validator reads:
// the same keys the drift test compares, taken from the embedded bytes so no
// enum, pattern or required list is hard-coded here.
type schemaNode struct {
	Type                 string                 `json:"type"`
	Enum                 []string               `json:"enum"`
	Pattern              string                 `json:"pattern"`
	Required             []string               `json:"required"`
	Properties           map[string]*schemaNode `json:"properties"`
	Items                *schemaNode            `json:"items"`
	AdditionalProperties json.RawMessage        `json:"additionalProperties"`
}

// loadSchema parses the embedded schema for k. The bytes are parsed, never
// copied: GD-4's drift test keeps them equal to the Go tables in internal/model.
func loadSchema(k schema.Kind) (*schemaNode, error) {
	raw := schema.Get(k)
	if len(raw) == 0 {
		return nil, fmt.Errorf("no embedded bytes")
	}
	var n schemaNode
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, err
	}
	return &n, nil
}

// fileValidator carries the per-file state of one Validate call.
type fileValidator struct {
	path     string
	kind     schema.Kind
	schema   *schemaNode
	problems *model.Problems
	fromLoad map[string]bool // fields yamlio.Load already named
}

// add records one problem, naming the schema file in the fix so a reader can
// open the rule that was broken.
func (v *fileValidator) add(field, message, fix string) {
	// Problem.String already renders "path: field: message | fix: <fix>", so the
	// fix text must be the remedy alone plus the schema that states the rule.
	// Passing schema.FixText here would re-emit the field and the message.
	v.problems.Add(v.path, field, message, fix+" | schema: "+schema.Name(v.kind))
}

// walkObject applies required, additionalProperties and enum from one schema
// object node to one YAML mapping, and recurses into nested objects and arrays
// of objects. at is the dotted field path that prefixes every finding.
func (v *fileValidator) walkObject(sc *schemaNode, n *yaml.Node, at string) {
	if sc == nil || n == nil || n.Kind != yaml.MappingNode {
		return
	}
	present := make(map[string]*yaml.Node, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		present[key.Value] = val
	}

	keys := make([]string, 0, len(present))
	for key := range present {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, name := range sc.Required {
		if _, ok := present[name]; ok {
			continue
		}
		v.add(joinPath(at, name), "required field is missing", fmt.Sprintf("add a %s: line", name))
	}

	if len(sc.Properties) > 0 && !allowsAdditional(sc) {
		for _, key := range keys {
			if _, ok := sc.Properties[key]; ok {
				continue
			}
			if v.fromLoad[key] {
				// yamlio.Load's typed decode already named this key and its fix.
				continue
			}
			v.add(joinPath(at, key),
				fmt.Sprintf("%q is not a field of the %s schema", key, v.kind),
				fmt.Sprintf("remove or rename %q", key))
		}
	}

	for _, key := range keys {
		prop := sc.Properties[key]
		val := present[key]
		if prop == nil || val == nil {
			continue
		}
		field := joinPath(at, key)
		if len(prop.Enum) > 0 && val.Kind == yaml.ScalarNode && val.Tag == "!!str" {
			if !contains(prop.Enum, val.Value) {
				v.add(field, fmt.Sprintf("value %q not allowed", val.Value),
					"use one of "+strings.Join(prop.Enum, ", "))
			}
			continue
		}
		switch {
		case prop.Type == "object":
			v.walkObject(prop, val, field)
		case prop.Type == "array" && prop.Items != nil && prop.Items.Type == "object" && val.Kind == yaml.SequenceNode:
			for i, item := range val.Content {
				v.walkObject(prop.Items, item, fmt.Sprintf("%s.%d", field, i))
			}
		}
	}
}

// checkID checks the id against the schema's pattern and against the file stem
// (the stem must equal the id or start with "<ID>-"; PRD.md is exempt).
func (v *fileValidator) checkID(root *yaml.Node) {
	id, ok := scalarAt(root, "id")
	if !ok || id == "" {
		return
	}
	if prop := v.schema.Properties["id"]; prop != nil && prop.Pattern != "" {
		re, err := regexp.Compile(prop.Pattern)
		if err == nil && !re.MatchString(id) {
			v.add("id", fmt.Sprintf("id %q does not match the id pattern", id),
				"use an id such as R14, F8, S4, REV3 or DOC5")
			return
		}
	}
	stem, ext, exempt := fileStem(v.path)
	if exempt {
		return
	}
	if stem == id || strings.HasPrefix(stem, id+"-") {
		return
	}
	want := stem
	if i := strings.IndexByte(stem, '-'); i > 0 {
		want = stem[:i]
	}
	v.add("id",
		fmt.Sprintf("id %q does not match the file name %q: the file's id must be %s", id, path.Base(v.path), want),
		fmt.Sprintf("set id: %s, or rename the file to %s-<slug>%s", want, id, ext))
}

// checkCriteria enforces the nested shape: every criterion id is <R>.<n> under
// the requirement's own id, and a passed or waived criterion carries evidence.
func (v *fileValidator) checkCriteria(root *yaml.Node) {
	crit := mappingValue(root, "criteria")
	if crit == nil || crit.Kind != yaml.SequenceNode {
		return
	}
	reqID, _ := scalarAt(root, "id")
	for i, item := range crit.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		cid, _ := scalarAt(item, "id")
		label := cid
		if label == "" {
			label = fmt.Sprintf("criteria.%d", i)
		}
		if cid != "" && reqID != "" {
			if dot := strings.IndexByte(cid, '.'); dot > 0 && cid[:dot] != reqID {
				v.add(fmt.Sprintf("criteria.%d.id", i),
					fmt.Sprintf("%q is not nested under %s", cid, reqID),
					fmt.Sprintf("name criteria %s.<n>", reqID))
			}
		}
		state, _ := scalarAt(item, "state")
		if state != "passed" && state != "waived" {
			continue
		}
		evidence, _ := scalarAt(item, "evidence")
		if strings.TrimSpace(evidence) == "" {
			v.add(fmt.Sprintf("criteria.%d.evidence", i),
				fmt.Sprintf("%s is %s with no evidence", label, state),
				`add evidence: '"quoted line" -- path:line'`)
		}
	}
}

// allowsAdditional reports whether the schema object leaves unknown keys open.
func allowsAdditional(sc *schemaNode) bool {
	return strings.TrimSpace(string(sc.AdditionalProperties)) != "false"
}

// strictMapping returns the mapping node of the strict part, or nil when the
// strict part is absent or is not a mapping (yamlio.Load has already reported
// that as a problem).
func strictMapping(front []byte) *yaml.Node {
	if len(front) == 0 {
		return nil
	}
	var node yaml.Node
	if err := yaml.Unmarshal(front, &node); err != nil {
		return nil
	}
	root := &node
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 {
			return nil
		}
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil
	}
	return root
}

// mappingValue returns the value node of key in a mapping node, or nil.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i]; k.Kind == yaml.ScalarNode && k.Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// scalarAt returns the string value of key in a mapping node, and whether the
// key is present with a plain or quoted string scalar.
func scalarAt(n *yaml.Node, key string) (string, bool) {
	val := mappingValue(n, key)
	if val == nil || val.Kind != yaml.ScalarNode || val.Tag != "!!str" {
		return "", false
	}
	return val.Value, true
}

// fileStem returns the file name without its extension and that extension.
// PRD.md is the single exemption from the stem rule.
func fileStem(p string) (stem, ext string, exempt bool) {
	base := path.Base(p)
	if base == "PRD.md" {
		return "", "", true
	}
	ext = path.Ext(base)
	return strings.TrimSuffix(base, ext), ext, false
}

// joinPath extends a dotted field path.
func joinPath(at, key string) string {
	if at == "" {
		return key
	}
	return at + "." + key
}

// contains reports whether list holds want.
func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
