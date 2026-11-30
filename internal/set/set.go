// Package set edits top-level scalar keys of one item file in place (GD-29,
// PRD D8). It is pure: bytes in, bytes out, no I/O. Every line that is not
// the edited key is copied byte for byte, including line endings, comments
// and the free body.
package set

import (
	"strings"
)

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
}

func (e *Error) Error() string { return e.Field + ": " + e.Message }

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
// closing quote first, so a '#' inside quotes is part of the value.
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
		return s[1 : len(s)-1]
	}
	return s
}
