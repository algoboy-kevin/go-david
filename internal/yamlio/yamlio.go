// Package yamlio turns raw item-file bytes into typed items. It splits the
// strict YAML part from the free Markdown body, runs a Node pre-pass over the
// strict part, and decodes the strict part into a Go struct. It performs no
// I/O: callers pass bytes, never paths.
package yamlio

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/algoboy-kevin/go-david/internal/model"
	"go.yaml.in/yaml/v3"
)

// Hard safety caps. Both are enforced by Split.
const (
	MaxFileBytes        = 1 << 20  // 1 MiB
	MaxFrontMatterBytes = 64 << 10 // 64 KiB
)

// Problem and Problems are aliases of the shared model shapes so that every
// validator in the project can return one collection type.
type Problem = model.Problem
type Problems = model.Problems

const utf8Fix = "the file must be UTF-8 without NUL bytes"

// ReservedWords returns the YAML-1.1 boolean words in the fixed order shared
// with the shipped schemas: the six words YAML 1.2 does NOT read as booleans.
// "true" and "false" are deliberately absent — they are real YAML booleans, so
// `blocked: true` must load. Returning a fresh slice keeps the package free of
// mutable package-level state.
func ReservedWords() []string {
	return []string{"y", "yes", "n", "no", "on", "off"}
}

// IsReservedWord reports whether s (compared case-insensitively) is one of
// the reserved words.
func IsReservedWord(s string) bool {
	for _, w := range ReservedWords() {
		if strings.EqualFold(s, w) {
			return true
		}
	}
	return false
}

// Doc is one item file split into its strict part and its free body.
type Doc struct {
	Front    []byte // the strict YAML bytes: the front matter, or the whole file when there is none
	Body     string // the free Markdown body, byte for byte after the closing marker's newline
	HasFront bool
}

// Split separates front matter from body. The opening line must be exactly
// "---" (a leading UTF-8 BOM is allowed and stripped); the closing line must
// be exactly "---". A file with no opening marker is a whole-file YAML
// document (HasFront false, Body ""). CRLF is preserved in Body. It returns
// an error only for a cap breach, invalid UTF-8 or a NUL byte.
func Split(data []byte) (Doc, error) {
	if len(data) > MaxFileBytes {
		return Doc{}, fmt.Errorf("yamlio: file is %d bytes, above MaxFileBytes (%d)", len(data), MaxFileBytes)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return Doc{}, fmt.Errorf("yamlio: NUL byte in file")
	}
	if !utf8.Valid(data) {
		return Doc{}, fmt.Errorf("yamlio: invalid UTF-8 in file")
	}

	rest := data
	if bytes.HasPrefix(rest, []byte{0xEF, 0xBB, 0xBF}) {
		rest = rest[3:]
	}

	frontStart := 0
	end, next := lineEnd(rest, 0)
	if bytes.Equal(lineContent(rest, 0, end), []byte("---")) {
		frontStart = next
	} else {
		// No opening marker: the whole (BOM-stripped) file is strict YAML. The
		// 64 KiB cap is a FRONT-MATTER cap; a whole-file document is a complete
		// item file and is bounded by MaxFileBytes alone, which Split already
		// enforced above. Applying the front-matter cap here would reject a
		// 1 MiB requirement file that is legal by PRD 14.
		return Doc{Front: rest, Body: "", HasFront: false}, nil
	}

	frontEnd, bodyStart := len(rest), len(rest)
	for s := frontStart; s < len(rest); {
		e, n := lineEnd(rest, s)
		if bytes.Equal(lineContent(rest, s, e), []byte("---")) {
			frontEnd, bodyStart = s, n
			break
		}
		s = n
	}
	front := rest[frontStart:frontEnd]
	if len(front) > MaxFrontMatterBytes {
		return Doc{}, fmt.Errorf("yamlio: front matter is %d bytes, above MaxFrontMatterBytes (%d)", len(front), MaxFrontMatterBytes)
	}
	return Doc{Front: front, Body: string(rest[bodyStart:]), HasFront: true}, nil
}

// lineEnd returns the index of the next '\n' and the index just after it, or
// len(data) for both when the last line has no newline.
func lineEnd(data []byte, start int) (end, next int) {
	for i := start; i < len(data); i++ {
		if data[i] == '\n' {
			return i, i + 1
		}
	}
	return len(data), len(data)
}

// lineContent returns the bytes of a line without its LF or CRLF terminator.
func lineContent(data []byte, start, end int) []byte {
	if end > start && data[end-1] == '\r' {
		end--
	}
	return data[start:end]
}

// Decode strictly decodes the strict part of an item file into out, which
// must be a non-nil pointer to a struct. Every problem found is returned,
// never just the first, sorted by field, message and fix.
func Decode(d Doc, out any) Problems {
	var problems Problems
	add := func(field, message, fix string) {
		problems.Add("", field, message, fix)
	}

	if len(d.Front) > MaxFrontMatterBytes {
		add("", fmt.Sprintf("strict part is %d bytes, above MaxFrontMatterBytes (%d)", len(d.Front), MaxFrontMatterBytes), "reduce the strict part below the limit")
		return problems
	}
	if bytes.IndexByte(d.Front, 0) >= 0 || bytes.IndexByte([]byte(d.Body), 0) >= 0 {
		add("", "NUL byte in file", utf8Fix)
		return problems
	}
	if !utf8.Valid(d.Front) || !utf8.ValidString(d.Body) {
		add("", "invalid UTF-8 in file", utf8Fix)
		return problems
	}

	v := reflect.ValueOf(out)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		add("", "out must be a non-nil pointer to a struct", "pass a non-nil pointer to a struct")
		return problems
	}
	t := v.Elem().Type()

	// Pre-pass: aliases, anchors and ambiguous plain scalars.
	var node yaml.Node
	if err := yaml.Unmarshal(d.Front, &node); err == nil {
		root := &node
		if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
			root = root.Content[0]
		}
		walkShape(root, "", t, &problems)
		checkNodes(root, &problems)
	}

	// Typed decode: unknown fields, duplicate keys, tabs and non-mapping roots.
	dec := yaml.NewDecoder(bytes.NewReader(d.Front))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		problems = append(problems, decodeProblems(err, t)...)
	}
	if len(problems) == 0 {
		return problems
	}

	// Deduplicate identical findings, then give validators a stable order.
	seen := make(map[[3]string]bool, len(problems))
	unique := make(Problems, 0, len(problems))
	for _, p := range problems {
		key := [3]string{p.Field, p.Message, p.Fix}
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, p)
	}
	sort.Stable(unique)
	return unique
}

// Load is Split followed by Decode: the whole pipeline for one file.
func Load(data []byte, out any) (Doc, Problems) {
	d, err := Split(data)
	if err != nil {
		var problems Problems
		fix := "reduce the file below the size limit"
		if strings.Contains(err.Error(), "NUL byte") || strings.Contains(err.Error(), "invalid UTF-8") {
			fix = utf8Fix
		}
		problems.Add("", "", err.Error(), fix)
		return Doc{}, problems
	}
	return d, Decode(d, out)
}

// checkNodes rejects aliases and non-empty anchors anywhere in the tree.
func checkNodes(n *yaml.Node, problems *Problems) {
	if n == nil {
		return
	}
	if n.Kind == yaml.AliasNode {
		name := n.Value
		problems.Add("", "", fmt.Sprintf("alias %q is not supported", name), "expand the alias; anchors are not supported")
	}
	if n.Anchor != "" {
		problems.Add("", "", fmt.Sprintf("anchor %q is not supported", n.Anchor), "expand the alias; anchors are not supported")
	}
	for _, child := range n.Content {
		checkNodes(child, problems)
	}
}

// walkShape checks plain scalars only where the target Go field is really a
// bool or a string. Unknown keys are left for the library to report.
func walkShape(n *yaml.Node, path string, t reflect.Type, problems *Problems) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			walkShape(c, path, t, problems)
		}
	case yaml.MappingNode:
		if t == nil || deref(t).Kind() != reflect.Struct {
			return
		}
		st := deref(t)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i], n.Content[i+1]
			if key.Kind != yaml.ScalarNode {
				continue
			}
			field, ok := structField(st, key.Value)
			if !ok {
				continue
			}
			sub := joinPath(path, key.Value)
			ft := field.Type
			switch {
			case val.Kind == yaml.MappingNode && deref(ft).Kind() == reflect.Struct:
				walkShape(val, sub, ft, problems)
			case val.Kind == yaml.SequenceNode && (deref(ft).Kind() == reflect.Slice || deref(ft).Kind() == reflect.Array):
				elem := deref(ft).Elem()
				for j, item := range val.Content {
					walkShape(item, fmt.Sprintf("%s.%d", sub, j), elem, problems)
				}
			case val.Kind == yaml.ScalarNode:
				checkScalar(val, sub, deref(ft), problems)
			}
		}
	case yaml.SequenceNode:
		if t == nil {
			return
		}
		et := deref(t)
		if et.Kind() == reflect.Slice || et.Kind() == reflect.Array {
			for i, item := range n.Content {
				walkShape(item, fmt.Sprintf("%s.%d", path, i), et.Elem(), problems)
			}
		}
	}
}

// checkScalar applies the reserved-word and decimal checks to one plain
// scalar. Quoted scalars are explicit strings and are always fine.
func checkScalar(n *yaml.Node, path string, t reflect.Type, problems *Problems) {
	if t == nil || n.Kind != yaml.ScalarNode || n.Style != 0 {
		return
	}
	kind := t.Kind()
	if kind != reflect.Bool && kind != reflect.String {
		return
	}
	value := n.Value
	if IsReservedWord(value) {
		problems.Add("", path, fmt.Sprintf("plain scalar %q is a YAML 1.1 reserved word", value),
			fmt.Sprintf("quote %q as %q", value, value))
		return
	}
	if kind == reflect.String && looksDecimal(value) {
		problems.Add("", path, fmt.Sprintf("plain scalar %q looks like a decimal number", value),
			fmt.Sprintf("quote %q so it stays a string", value))
	}
}

// looksDecimal recognises a decimal number such as 1.10, 1.0 or -3.5. A
// date-like value such as 2026-11-30 never matches, so it stays valid.
func looksDecimal(s string) bool {
	if s == "" || s == "-" || s == "+" {
		return false
	}
	i := 0
	if s[i] == '-' || s[i] == '+' {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if digits == 0 || i >= len(s) || s[i] != '.' {
		return false
	}
	i++
	digits = 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if digits == 0 || i != len(s) {
		return false
	}
	return true
}

func deref(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// structField matches a mapping key to a struct field by its yaml tag, or by
// the lower-cased field name when there is no yaml tag.
func structField(st reflect.Type, key string) (reflect.StructField, bool) {
	for i := 0; i < st.NumField(); i++ {
		f := st.Field(i)
		if f.PkgPath != "" { // unexported
			continue
		}
		name := f.Name
		if tag := f.Tag.Get("yaml"); tag != "" {
			parts := strings.Split(tag, ",")
			if parts[0] == "-" {
				continue
			}
			if parts[0] != "" {
				name = parts[0]
			}
		}
		if name == key || strings.EqualFold(name, key) {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// decodeProblems turns one library error (possibly a *yaml.TypeError holding
// several messages) into one finding per message, each with a fix.
func decodeProblems(err error, t reflect.Type) Problems {
	var problems Problems
	var typeErr *yaml.TypeError
	var messages []string
	if errors.As(err, &typeErr) {
		messages = typeErr.Errors
	} else {
		messages = []string{err.Error()}
	}
	for _, m := range messages {
		problems = append(problems, wrapLibraryMessage(m, t))
	}
	return problems
}

func wrapLibraryMessage(msg string, t reflect.Type) Problem {
	m := strings.TrimSpace(msg)
	field := ""
	fix := "fix the YAML syntax: " + m
	line := lineNumber(m)
	if name := between(m, "field ", " not found in type "); name != "" {
		field = name
		fix = fmt.Sprintf("remove or rename %q", name)
	} else if name := between(m, `mapping key "`, `" already defined`); name != "" {
		field = name
		fix = fmt.Sprintf("remove the duplicate key %q", name)
	} else if strings.Contains(strings.ToLower(m), "tab") {
		if line != "" {
			fix = "fix the tab indentation on line " + line
		} else {
			fix = "fix the tab indentation"
		}
	} else if strings.Contains(m, "cannot unmarshal") && t != nil &&
		strings.Contains(m, "into "+t.String()) {
		fix = "the file must be a mapping"
	}
	return Problem{Field: field, Message: m, Fix: fix}
}

func lineNumber(m string) string {
	i := strings.Index(m, "line ")
	if i < 0 {
		return ""
	}
	start := i + len("line ")
	j := start
	for j < len(m) && m[j] >= '0' && m[j] <= '9' {
		j++
	}
	if j == start {
		return ""
	}
	return m[start:j]
}

func between(m, start, end string) string {
	i := strings.Index(m, start)
	if i < 0 {
		return ""
	}
	i += len(start)
	j := strings.Index(m[i:], end)
	if j < 0 {
		return ""
	}
	return m[i : i+j]
}
