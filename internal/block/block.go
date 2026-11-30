// Package block is the pure state machine for the managed AGENTS.md block.
// It performs no I/O: the caller supplies the file bytes and the template body.
package block

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// State is what the marker pair says about the file.
type State string

const (
	StateAbsent   State = "absent"   // no marker pair
	StateOK       State = "ok"       // pair present, hash matches template 1
	StateOutdated State = "outdated" // pair present, hash matches an older template number
	StateEdited   State = "edited"   // hash differs from the marker's own text
	StateDamaged  State = "damaged"  // not exactly one begin and one end, or end before begin
)

// CurrentTemplate is the template number Locate compares against. Render and
// Refresh take the number explicitly so a caller can render an older block in
// a test; the shipped binary always passes CurrentTemplate.
const CurrentTemplate = 1

const (
	beginPrefix = "<!-- david:begin "
	endMarker   = "<!-- david:end -->"
	hashLength  = 16
)

// Begin renders the opening marker. hash is the first 16 lowercase hex
// characters of SHA-256 over the inner text (see hashBody).
func Begin(template int, hash string) string {
	return fmt.Sprintf("%s%d sha256=%s -->", beginPrefix+"template=", template, hash)
}

// End renders the closing marker.
func End() string { return endMarker }

// Block describes one located marker pair. Start/End delimit the inner text;
// SpanStart/SpanEnd delimit the whole pair, including both marker lines.
type Block struct {
	Template  int
	Hash      string
	Body      []byte
	Start     int // byte offset of the first byte of Body
	End       int // byte offset just past Body
	SpanStart int // byte offset of the begin marker line
	SpanEnd   int // byte offset just past the end marker line
	EOL       string
}

func emptyBlock() Block {
	return Block{Start: -1, End: -1, SpanStart: -1, SpanEnd: -1, EOL: "\n"}
}

// hashBody is SHA-256 over the inner text normalised to LF with exactly one
// final newline, truncated to 16 lowercase hex characters.
func hashBody(body []byte) string {
	sum := sha256.Sum256(normalise(body))
	return hex.EncodeToString(sum[:])[:hashLength]
}

// normalise converts CRLF and lone CR to LF and leaves exactly one final LF.
func normalise(body []byte) []byte {
	s := strings.ReplaceAll(string(body), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return append([]byte(strings.TrimRight(s, "\n")), '\n')
}

func validHash(s string) bool {
	if len(s) != hashLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !((s[i] >= '0' && s[i] <= '9') || (s[i] >= 'a' && s[i] <= 'f')) {
			return false
		}
	}
	return true
}

type span struct {
	start, end int // end includes the line ending
	text       string
}

// scanLines splits data into lines, keeping the line ending in end but not in
// text. A final line without a newline is still a line.
func scanLines(data []byte) []span {
	var lines []span
	for start := 0; start < len(data); {
		i := start
		for i < len(data) && data[i] != '\n' {
			i++
		}
		end := i
		if i < len(data) {
			end = i + 1
		}
		line := string(data[start:i])
		line = strings.TrimSuffix(line, "\r")
		lines = append(lines, span{start: start, end: end, text: line})
		start = end
	}
	return lines
}

// beginLike reports a line that starts like a begin marker even when its
// attributes are corrupt, and endLike the same for an end marker. Only exact
// parsing counts as a marker; these two turn a broken marker into "damaged"
// instead of "absent", so init cannot append a second block beside it.
func beginLike(line string) bool {
	return strings.HasPrefix(markerText(line), "<!-- david:begin")
}

func endLike(line string) bool { return strings.HasPrefix(markerText(line), "<!-- david:end") }

// markerText removes indentation and a UTF-8 BOM from the first line.
func markerText(line string) string {
	return strings.TrimPrefix(strings.TrimSpace(line), "\ufeff")
}

func parseBegin(line string) (template int, hash string, ok bool) {
	s := markerText(line)
	if !strings.HasPrefix(s, beginPrefix) || !strings.HasSuffix(s, " -->") {
		return 0, "", false
	}
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, beginPrefix), " -->"))
	fields := strings.Fields(inner)
	if len(fields) != 2 {
		return 0, "", false
	}
	t, okT := strings.CutPrefix(fields[0], "template=")
	h, okH := strings.CutPrefix(fields[1], "sha256=")
	if !okT || !okH || !validHash(h) {
		return 0, "", false
	}
	n, err := strconv.Atoi(t)
	if err != nil || n < 0 {
		return 0, "", false
	}
	return n, h, true
}

// fence reports a fence line: the fence byte and its run length. Marker lines
// on fence lines and inside fenced code blocks are not markers.
func fence(line string) (byte, int, bool) {
	s := strings.TrimLeft(line, " \t")
	if len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0, false
	}
	c := s[0]
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return c, n, true
}

// Locate finds the block in file and returns its state and byte ranges.
// Marker lines inside fenced code blocks are ignored.
func Locate(file []byte) (State, Block) {
	lines := scanLines(file)
	type marker struct {
		line   span
		begin  bool
		number int
		hash   string
	}
	var marks []marker
	fenceChar, fenceLen := byte(0), 0
	for _, ln := range lines {
		if c, n, ok := fence(ln.text); ok {
			if fenceChar == 0 {
				fenceChar, fenceLen = c, n
			} else if c == fenceChar && n >= fenceLen {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceChar != 0 {
			continue
		}
		if n, h, ok := parseBegin(ln.text); ok {
			marks = append(marks, marker{line: ln, begin: true, number: n, hash: h})
			continue
		}
		if markerText(ln.text) == endMarker {
			marks = append(marks, marker{line: ln})
			continue
		}
		// A line that is clearly meant to be a marker but does not parse is
		// damage, not absence. Reading it as absent made `init` append a SECOND
		// managed block beside the broken one — david damaging its own file.
		if beginLike(ln.text) || endLike(ln.text) {
			return StateDamaged, emptyBlock()
		}
	}

	var begin, end *marker
	for i := range marks {
		m := &marks[i]
		if m.begin {
			if begin != nil {
				return StateDamaged, emptyBlock()
			}
			begin = m
			continue
		}
		if end != nil {
			return StateDamaged, emptyBlock()
		}
		end = m
	}
	if begin == nil && end == nil {
		return StateAbsent, emptyBlock()
	}
	if begin == nil || end == nil || end.line.start < begin.line.start {
		return StateDamaged, emptyBlock()
	}

	eol := "\n"
	if strings.HasSuffix(string(file[begin.line.start:begin.line.end]), "\r\n") {
		eol = "\r\n"
	}
	b := Block{
		Template:  begin.number,
		Hash:      begin.hash,
		Body:      append([]byte(nil), file[begin.line.end:end.line.start]...),
		Start:     begin.line.end,
		End:       end.line.start,
		SpanStart: begin.line.start,
		SpanEnd:   end.line.end,
		EOL:       eol,
	}
	if hashBody(b.Body) != b.Hash {
		return StateEdited, b
	}
	switch {
	case b.Template == CurrentTemplate:
		return StateOK, b
	case b.Template < CurrentTemplate:
		return StateOutdated, b
	default:
		// A block from a newer template is intact but must not be downgraded.
		return StateEdited, b
	}
}

// Render wraps body in the current markers. The rendered text uses LF; Refresh
// converts it to the file's line ending when it writes a CRLF file.
func Render(template int, body []byte) []byte {
	var out bytes.Buffer
	fmt.Fprintln(&out, Begin(template, hashBody(body)))
	out.Write(normalise(body))
	fmt.Fprintln(&out, End())
	return out.Bytes()
}

func withEOL(text []byte, eol string) []byte {
	if eol == "\n" {
		return text
	}
	return []byte(strings.ReplaceAll(string(text), "\n", eol))
}

// endsWithBlankLine reports whether data already ends with an empty line.
func endsWithBlankLine(data []byte, eol string) bool {
	return bytes.HasSuffix(data, []byte(eol+eol))
}

// appendBlock implements the no-markers case: every byte of original remains
// an unchanged prefix; a separating blank line is added only when needed.
func appendBlock(original, body []byte, template int) []byte {
	eol := "\n"
	if bytes.Contains(original, []byte("\r\n")) {
		eol = "\r\n"
	}
	block := withEOL(Render(template, body), eol)
	out := append([]byte(nil), original...)
	if len(out) == 0 {
		return block
	}
	if !endsWithBlankLine(original, eol) {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, eol...)
		}
		out = append(out, eol...)
	}
	return append(out, block...)
}

// Preview returns what Refresh would write if the state guards were ignored.
// It is what the refusal diff shows: the block replaced in place, or appended
// when no usable marker pair was found.
func Preview(original, body []byte, template int) []byte {
	state, b := Locate(original)
	if state == StateDamaged {
		// A damaged file has no reliable span to replace, and appending a second
		// pair would corrupt it further. The preview is the file unchanged, so
		// the refusal diff says "nothing would change" instead of showing a
		// bogus append.
		return append([]byte(nil), original...)
	}
	if state != StateAbsent && b.SpanStart >= 0 && b.SpanEnd > b.SpanStart && b.SpanEnd <= len(original) {
		out := append([]byte(nil), original[:b.SpanStart]...)
		out = append(out, withEOL(Render(template, body), b.EOL)...)
		return append(out, original[b.SpanEnd:]...)
	}
	return appendBlock(original, body, template)
}

// Refresh returns the new file bytes for original and the template body. It
// refuses (with an error) when the block is edited or damaged: the caller
// prints the diff from Diff and writes nothing.
func Refresh(original, body []byte, template int) ([]byte, error) {
	state, b := Locate(original)
	if state == StateOK && b.Template != template {
		if b.Template > template {
			state = StateEdited
		} else {
			state = StateOutdated
		}
	}
	switch state {
	case StateEdited:
		return nil, fmt.Errorf("managed block was edited: locate the david markers and restore the block")
	case StateDamaged:
		return nil, fmt.Errorf("managed block is damaged: expected exactly one begin and one end marker, in order")
	case StateOK:
		return append([]byte(nil), original...), nil
	default:
		return Preview(original, body, template), nil
	}
}

func splitDiffLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	var out []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" && len(out) > 0 {
			continue
		}
		out = append(out, line)
	}
	return out
}

func diffLine(prefix, line string) string {
	if !strings.HasSuffix(line, "\n") {
		return prefix + line + "\n"
	}
	return prefix + line
}

// Diff is a unified diff between original and want, for the refusal message.
// The managed block is one contiguous change, so a single hunk with three
// context lines is sufficient.
func Diff(original, want []byte, name string) string {
	if bytes.Equal(original, want) {
		return ""
	}
	oldLines, newLines := splitDiffLines(original), splitDiffLines(want)
	pre := 0
	for pre < len(oldLines) && pre < len(newLines) && oldLines[pre] == newLines[pre] {
		pre++
	}
	suf := 0
	for suf < len(oldLines)-pre && suf < len(newLines)-pre &&
		oldLines[len(oldLines)-1-suf] == newLines[len(newLines)-1-suf] {
		suf++
	}
	const context = 3
	start := pre - context
	if start < 0 {
		start = 0
	}
	oldEnd := len(oldLines) - suf + context
	if oldEnd > len(oldLines) {
		oldEnd = len(oldLines)
	}
	newEnd := len(newLines) - suf + context
	if newEnd > len(newLines) {
		newEnd = len(newLines)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", name, name)
	fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", start+1, oldEnd-start, start+1, newEnd-start)
	for _, line := range oldLines[start:pre] {
		out.WriteString(diffLine(" ", line))
	}
	for _, line := range oldLines[pre : len(oldLines)-suf] {
		out.WriteString(diffLine("-", line))
	}
	for _, line := range newLines[pre : len(newLines)-suf] {
		out.WriteString(diffLine("+", line))
	}
	for _, line := range oldLines[len(oldLines)-suf : oldEnd] {
		out.WriteString(diffLine(" ", line))
	}
	return out.String()
}
