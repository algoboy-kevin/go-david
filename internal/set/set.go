// Package set edits scalar keys of one item file in place (GD-29, PRD D8), at
// the top level (Apply) or inside one criterion block (ApplyCriterion, GD-55).
// It is pure: bytes in, bytes out, no I/O. Every line that is not an edited
// key is copied byte for byte, including line endings, comments and the free
// body.
package set

import (
	"errors"
	"strings"
)

// CriterionEdit asks for one criterion block's state, evidence and evidence
// level to take new values. The rest of the requirement file is copied byte for
// byte, the same way Apply treats a top-level key.
type CriterionEdit struct {
	ID            string // such as R14.1
	State         string // such as passed
	Evidence      string // the canonical scalar's contents: "line" -- path:line
	EvidenceLevel string // such as unit
}

// ErrNoCriterion reports that the file has no criterion block with that id.
var ErrNoCriterion = errors.New("criterion not found")

// FindCriterion reports whether data holds a criterion block with id. It
// refuses a malformed criteria list the same way ApplyCriterion does, so the
// command can distinguish "unknown criterion" from "cannot read this file".
func FindCriterion(data []byte, id string) (bool, error) {
	lines := splitLines(string(data))
	start, end, err := scope(lines)
	if err != nil {
		return false, err
	}
	if _, _, _, _, _, err := locateCriterion(lines, start, end, id); err != nil {
		if errors.Is(err, ErrNoCriterion) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// ApplyCriterion rewrites the state, evidence and evidence_level keys of one
// criterion block and copies every other byte. A missing key is inserted in
// the criterion's canonical order; a key whose value is a block or nested node
// is refused rather than guessed at.
func ApplyCriterion(data []byte, e CriterionEdit) ([]byte, []Change, error) {
	if e.ID == "" {
		return nil, nil, &Error{Field: "id", Message: "no criterion id", Fix: "pass a criterion such as R14.1"}
	}
	for _, w := range criterionWrites(e) {
		if err := checkValue(Edit{Field: w.name, Value: w.value, Quote: w.single}); err != nil {
			return nil, nil, err
		}
	}
	lines := splitLines(string(data))
	var changes []Change
	for _, w := range criterionWrites(e) {
		var ch Change
		var err error
		lines, ch, err = applyCriterionKey(lines, e.ID, w)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, ch)
	}
	return []byte(strings.Join(lines, "")), changes, nil
}

// criterionWrite is one key of a criterion block: its rendered scalar and the
// key it follows when it has to be inserted.
type criterionWrite struct {
	name       string
	value      string // the logical value, reported in Change
	rendered   string // the YAML scalar as written
	single     bool   // write a single-quoted scalar
	afterField string // insert after this key when absent
}

// criterionWrites is the criterion block's canonical order: state, evidence,
// evidence_level. The evidence value is the canonical single-quoted YAML scalar
// that contains the double-quoted line, the form gates.ParseEvidence accepts.
func criterionWrites(e CriterionEdit) []criterionWrite {
	return []criterionWrite{
		{name: "state", value: e.State, rendered: e.State},
		{name: "evidence", value: e.Evidence, rendered: singleQuoted(e.Evidence), single: true, afterField: "state"},
		{name: "evidence_level", value: e.EvidenceLevel, rendered: e.EvidenceLevel, afterField: "evidence"},
	}
}

func applyCriterionKey(lines []string, id string, w criterionWrite) ([]string, Change, error) {
	_, _, itemStart, itemEnd, keyIndent, err := locateCriterion(lines, 0, len(lines), id)
	if err != nil {
		return nil, Change{}, err
	}
	found := -1
	for i := itemStart; i < itemEnd; i++ {
		if matchKey(lines[i], keyIndent, w.name) {
			if found >= 0 {
				return nil, Change{}, &Error{Field: w.name, Message: "the criterion has " + w.name + " more than once", Fix: "keep one " + w.name + ": line per criterion"}
			}
			found = i
		}
	}
	if found >= 0 {
		return replaceCriterionKey(lines, found, keyIndent, w)
	}
	return insertCriterionKey(lines, itemStart, itemEnd, keyIndent, w)
}

func replaceCriterionKey(lines []string, i, keyIndent int, w criterionWrite) ([]string, Change, error) {
	line := lines[i]
	eol := eolOf(line)
	body := trimEOL(line)
	rest := body[keyIndent+len(w.name)+1:]
	raw := strings.TrimLeft(rest, " \t")
	spacing := rest[:len(rest)-len(raw)]
	if raw == "" || raw[0] == '|' || raw[0] == '>' || raw[0] == '&' || raw[0] == '!' || startsIndented(lines, i+1, blockEnd(lines, i, keyIndent)) {
		return nil, Change{}, &Error{Field: w.name, Message: "the value is a block or nested node, not one line", Fix: "make " + w.name + " a one-line value"}
	}
	valuePart, comment := splitComment(raw)
	from := unquote(strings.TrimSpace(valuePart))
	if spacing == "" {
		spacing = " "
	}
	out := append([]string(nil), lines...)
	out[i] = strings.Repeat(" ", keyIndent) + w.name + ":" + spacing + w.rendered + comment + eol
	return out, Change{Field: w.name, From: from, To: w.value}, nil
}

// blockEnd bounds the search for a continued scalar: the criterion's own block.
func blockEnd(lines []string, i, keyIndent int) int {
	for j := i + 1; j < len(lines); j++ {
		l := trimEOL(lines[j])
		if strings.TrimSpace(l) == "" {
			continue
		}
		if indentOf(l) <= keyIndent {
			return j
		}
	}
	return len(lines)
}

func insertCriterionKey(lines []string, itemStart, itemEnd, keyIndent int, w criterionWrite) ([]string, Change, error) {
	anchor := itemStart
	if w.afterField != "" {
		for i := itemStart; i < itemEnd; i++ {
			if matchKey(lines[i], keyIndent, w.afterField) {
				anchor = i
				break
			}
		}
	}
	out := append([]string(nil), lines...)
	eol := eolOf(out[anchor])
	if eol == "" {
		out[anchor] += "\n"
		eol = ""
	}
	inserted := strings.Repeat(" ", keyIndent) + w.name + ": " + w.rendered + eol
	out = append(out[:anchor+1], append([]string{inserted}, out[anchor+1:]...)...)
	return out, Change{Field: w.name, To: w.value, Absent: true}, nil
}

// locateCriterion finds the lines of one criterion block: [itemStart, itemEnd)
// is the block, keyIndent the column its keys start at. A duplicate id is
// refused rather than guessed at.
func locateCriterion(lines []string, start, end int, id string) (critStart, critEnd, itemStart, itemEnd, keyIndent int, err error) {
	critStart, critEnd, err = criteriaBlock(lines, start, end)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	var found int
	for i := critStart + 1; i < critEnd; i++ {
		line := trimEOL(lines[i])
		indent := indentOf(line)
		body := line[indent:]
		if !strings.HasPrefix(body, "-") {
			continue
		}
		rest := strings.TrimLeft(strings.TrimPrefix(body, "-"), " \t")
		if !strings.HasPrefix(rest, "id:") {
			continue
		}
		if unquote(strings.TrimSpace(strings.TrimPrefix(rest, "id:"))) != id {
			continue
		}
		if found > 0 {
			return 0, 0, 0, 0, 0, &Error{Field: "id", Message: "criterion " + id + " appears more than once", Fix: "keep one " + id + " block in the requirement"}
		}
		found++
		itemStart = i
		// The key column is where "id" starts, not indent+2: a hand-written
		// block may put more than one space after the dash.
		dash := strings.Index(body, "-")
		afterDash := body[dash+1:]
		trimmedAfter := strings.TrimLeft(afterDash, " 	")
		keyIndent = indent + dash + 1 + len(afterDash) - len(trimmedAfter)
		itemEnd = i + 1
		for j := i + 1; j < critEnd; j++ {
			l := trimEOL(lines[j])
			if strings.TrimSpace(l) == "" {
				continue
			}
			if indentOf(l) <= indent {
				break
			}
			itemEnd = j + 1
		}
	}
	if found == 0 {
		return 0, 0, 0, 0, 0, &Error{Field: "id", Message: "no criterion " + id + " in this file", Fix: "run david show " + id + " to see the criteria this file holds", Cause: ErrNoCriterion}
	}
	return critStart, critEnd, itemStart, itemEnd, keyIndent, nil
}

// criteriaBlock finds the top-level criteria: list inside the YAML scope and
// returns the index range it occupies. An inline empty list has no blocks.
func criteriaBlock(lines []string, start, end int) (int, int, error) {
	for i := start; i < end; i++ {
		if !hasKey(lines[i], "criteria") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(trimEOL(lines[i]), "criteria:"))
		if raw == "[]" || (raw != "" && !strings.HasPrefix(raw, "#")) {
			return 0, 0, &Error{Field: "criteria", Message: "the criteria list is empty or inline", Fix: "add a criterion block to the requirement, then run david pass again"}
		}
		j := i + 1
		for ; j < end; j++ {
			l := trimEOL(lines[j])
			if strings.TrimSpace(l) == "" {
				continue
			}
			if indentOf(l) == 0 {
				break
			}
		}
		return i, j, nil
	}
	return 0, 0, &Error{Field: "criteria", Message: "the file has no criteria list", Fix: "add a criteria: list to the requirement, then run david pass again"}
}

func indentOf(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

// matchKey reports whether line is the key name at exactly indent.
func matchKey(line string, indent int, name string) bool {
	body := trimEOL(line)
	if len(body) < indent+len(name)+1 {
		return false
	}
	return strings.Repeat(" ", indent) == body[:indent] && body[indent:indent+len(name)+1] == name+":"
}

// singleQuoted renders value as a YAML single-quoted scalar; a quote inside is
// doubled, which is the YAML escape. The value is then the canonical evidence
// scalar, for example '"exact line" -- internal/x_test.go:42'.
func singleQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// Edit asks for one top-level key to take a new value.
type Edit struct {
	Field string // top-level key, such as state or state_reason
	Value string // new value, one line
	Quote bool   // write the value double-quoted (free text such as a reason)
}

// Change records one key's old and new value. Absent is true when the key
// did not exist and was inserted; From is then "".
type Change struct {
	Field  string
	From   string
	To     string
	Absent bool
}

// Error is one refusal: the field, what is wrong and the fix.
type Error struct {
	Field   string
	Message string
	Fix     string
	Cause   error // optional sentinel, so errors.Is can classify the refusal
}

func (e *Error) Error() string { return e.Field + ": " + e.Message }

func (e *Error) Unwrap() error { return e.Cause }

const utf8BOM = "\xef\xbb\xbf"

// Apply returns data with each edit applied in order. A file that opens with a
// `---` line is searched only between its front-matter markers; any other file
// is searched as a whole (requirements are whole-file YAML). Only top-level keys
// at column 0 are matched, so a nested `state:` such as a criterion's is never
// touched.
//
// A key that is present is replaced on its own line, keeping the original
// spacing and any trailing comment. A key that is absent is inserted on the
// line after `state:`. Block scalars, nested values and duplicate keys are
// refused rather than guessed at.
func Apply(data []byte, edits []Edit) ([]byte, []Change, error) {
	lines := splitLines(string(data))
	var changes []Change
	for _, e := range edits {
		if err := checkValue(e); err != nil {
			return nil, nil, err
		}
		var ch Change
		var err error
		lines, ch, err = applyOne(lines, e)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, ch)
	}
	return []byte(strings.Join(lines, "")), changes, nil
}

func checkValue(e Edit) error {
	if strings.ContainsAny(e.Value, "\r\n\x00") {
		return &Error{Field: e.Field, Message: "value spans more than one line", Fix: "give " + e.Field + " a one-line value"}
	}
	if !e.Quote && !plainSafe(e.Value) {
		return &Error{Field: e.Field, Message: "value " + e.Value + " is not a plain scalar", Fix: "use a word such as draft or approved"}
	}
	return nil
}

// plainSafe reports whether v can be written unquoted: letters, digits, '_',
// '-' and '.' only. Every state enumeration is of this shape.
func plainSafe(v string) bool {
	if v == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-', c == '.':
		default:
			return false
		}
	}
	return true
}

func applyOne(lines []string, e Edit) ([]string, Change, error) {
	start, end, err := scope(lines)
	if err != nil {
		return nil, Change{}, err
	}
	var found []int
	for i := start; i < end; i++ {
		if hasKey(lines[i], e.Field) {
			found = append(found, i)
		}
	}
	switch len(found) {
	case 0:
		return insertKey(lines, start, end, e)
	case 1:
		return replaceKey(lines, start, end, found[0], e)
	default:
		return nil, Change{}, &Error{Field: e.Field, Message: "the key appears more than once", Fix: "keep one " + e.Field + ": line in the front matter"}
	}
}

func replaceKey(lines []string, start, end, i int, e Edit) ([]string, Change, error) {
	line := lines[i]
	eol := eolOf(line)
	body := trimEOL(line)
	rest := body[len(e.Field)+1:]
	raw := strings.TrimLeft(rest, " \t")
	spacing := rest[:len(rest)-len(raw)]
	if raw == "" || raw[0] == '|' || raw[0] == '>' || raw[0] == '&' || raw[0] == '!' || startsIndented(lines, i+1, end) {
		return nil, Change{}, &Error{Field: e.Field, Message: "the value is a block or nested node, not one line", Fix: "make " + e.Field + " a one-line value"}
	}
	valuePart, comment := splitComment(raw)
	from := unquote(strings.TrimSpace(valuePart))
	if spacing == "" {
		spacing = " "
	}
	out := append([]string(nil), lines...)
	out[i] = e.Field + ":" + spacing + render(e) + comment + eol
	return out, Change{Field: e.Field, From: from, To: e.Value}, nil
}

func insertKey(lines []string, start, end int, e Edit) ([]string, Change, error) {
	anchor := -1
	for i := start; i < end; i++ {
		if hasKey(lines[i], "state") {
			anchor = i
			break
		}
	}
	if anchor < 0 {
		return nil, Change{}, &Error{Field: e.Field, Message: "the item has no state line to insert " + e.Field + " after", Fix: "add a state: line to the front matter, then run david set again"}
	}
	out := append([]string(nil), lines...)
	eol := eolOf(out[anchor])
	if eol == "" {
		// The anchor is the last line with no newline: give it one, so the
		// inserted line can follow it.
		out[anchor] += "\n"
		eol = ""
	}
	inserted := e.Field + ": " + render(e) + eol
	out = append(out[:anchor+1], append([]string{inserted}, out[anchor+1:]...)...)
	return out, Change{Field: e.Field, To: e.Value, Absent: true}, nil
}

func render(e Edit) string {
	if !e.Quote {
		return e.Value
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(e.Value) + `"`
}

// scope returns the index range of the lines that hold top-level keys: the
// lines between the front-matter markers, or every line when there is none.
func scope(lines []string) (int, int, error) {
	if len(lines) == 0 {
		return 0, 0, nil
	}
	if trimEOL(strings.TrimPrefix(lines[0], utf8BOM)) != "---" {
		return 0, len(lines), nil
	}
	for j := 1; j < len(lines); j++ {
		if trimEOL(lines[j]) == "---" {
			return 1, j, nil
		}
	}
	return 0, 0, &Error{Field: "front matter", Message: "no closing --- line", Fix: "close the front matter with a line that is exactly ---"}
}

// splitLines keeps each line's terminator; the last line may have none.
func splitLines(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

func hasKey(line, field string) bool {
	return strings.HasPrefix(line, field+":")
}

func trimEOL(s string) string {
	return strings.TrimRight(s, "\r\n")
}

func eolOf(line string) string {
	switch {
	case strings.HasSuffix(line, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(line, "\n"):
		return "\n"
	}
	return ""
}

// startsIndented reports whether the next non-blank line in [i, end) is indented,
// which means the current scalar is continued by a nested value.
func startsIndented(lines []string, i, end int) bool {
	if i >= end {
		return false
	}
	l := trimEOL(lines[i])
	if strings.TrimSpace(l) == "" {
		return false
	}
	return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")
}

// splitComment separates a trailing " # comment" from a scalar. The comment
// keeps the whitespace before its '#'. A quoted value is scanned past its
// closing quote first, so a '#' inside quotes is part of the value. A doubled
// single quote inside a single-quoted scalar is an escaped quote, not its end.
func splitComment(raw string) (value, comment string) {
	head, tail := "", raw
	if len(raw) > 0 && (raw[0] == '"' || raw[0] == '\'') {
		q := raw[0]
		c := -1
		for j := 1; j < len(raw); j++ {
			if q == '"' && raw[j] == '\\' {
				j++
				continue
			}
			if q == '\'' && raw[j] == '\'' && j+1 < len(raw) && raw[j+1] == '\'' {
				j++
				continue
			}
			if raw[j] == q {
				c = j
				break
			}
		}
		if c < 0 {
			return raw, ""
		}
		head, tail = raw[:c+1], raw[c+1:]
	}
	for p := 1; p < len(tail); p++ {
		if tail[p] == '#' && (tail[p-1] == ' ' || tail[p-1] == '\t') {
			k := p - 1
			for k > 0 && (tail[k-1] == ' ' || tail[k-1] == '\t') {
				k--
			}
			return head + tail[:k], tail[k:]
		}
	}
	return raw, ""
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		inner := s[1 : len(s)-1]
		if s[0] == '\'' {
			return strings.ReplaceAll(inner, "''", "'")
		}
		return inner
	}
	return s
}
