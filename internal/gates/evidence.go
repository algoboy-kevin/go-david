// Package gates stays I/O-free: this file resolves quoted evidence against a
// LineReader supplied by the command layer (working tree or git revision).
package gates

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const codeEvidenceUnresolved = "evidence_unresolved"

// EvidenceRef is one parsed evidence string.
type EvidenceRef struct {
	Quote string // the quoted text, without the surrounding quotes
	Path  string // repo-relative, cleaned with source.Clean's rules
	Line  int    // >= 1
}

// ParseEvidence parses ^"(.+)" -- ([^:]+):([1-9][0-9]*)$ and rejects an
// absolute path or any ".." segment (source.Clean's rules). A free-text
// evidence string is not an error here: ok=false lets the caller decide.
func ParseEvidence(s string) (EvidenceRef, bool) {
	const sep = `" -- `
	if !strings.HasPrefix(s, `"`) {
		return EvidenceRef{}, false
	}
	end := strings.LastIndex(s, sep)
	if end < 2 { // a non-empty quote needs at least one byte between the quotes
		return EvidenceRef{}, false
	}
	quote := s[1:end]
	if quote == "" || strings.ContainsRune(quote, '\n') {
		return EvidenceRef{}, false
	}
	rest := s[end+len(sep):]
	colon := strings.LastIndexByte(rest, ':')
	if colon <= 0 {
		return EvidenceRef{}, false
	}
	pathText, lineText := rest[:colon], rest[colon+1:]
	if pathText == "" || strings.ContainsRune(pathText, ':') {
		return EvidenceRef{}, false
	}
	if lineText == "" || lineText[0] < '1' || lineText[0] > '9' {
		return EvidenceRef{}, false
	}
	for _, d := range lineText[1:] {
		if d < '0' || d > '9' {
			return EvidenceRef{}, false
		}
	}
	line, err := strconv.Atoi(lineText)
	if err != nil || line < 1 {
		return EvidenceRef{}, false
	}
	cleaned, err := source.Clean(pathText)
	if err != nil {
		return EvidenceRef{}, false
	}
	return EvidenceRef{Quote: quote, Path: cleaned, Line: line}, true
}

// LineReader returns one repo-relative file's lines as they exist in the source
// being checked (working tree or a revision). implemented by the command layer.
type LineReader func(path string) ([]byte, bool)

// CheckEvidence walks every passed or waived criterion and returns one
// evidence_unresolved finding when the form is wrong or the quoted text is not
// at that line (trimmed, case-sensitive). A pass/waive with no evidence at all
// stays state_gate_unmet (form missing), a non-empty non-quoted string on a
// criterion that is NOT passed/waived stays evidence_free_text (warning).
func CheckEvidence(items output.Items, read LineReader) []workspace.Finding {
	var out []workspace.Finding
	for _, r := range items.Requirements {
		for _, c := range r.Criteria {
			checkEvidenceCriterion(c, read, &out)
		}
	}
	return sortFindings(out)
}

func checkEvidenceCriterion(c model.Criterion, read LineReader, out *[]workspace.Finding) {
	if c.Evidence == "" {
		// The empty-evidence state gate lives in Check; there is nothing to
		// resolve here.
		return
	}
	satisfied := criterionSatisfied(c)
	fix := fmt.Sprintf(`rewrite %s evidence as "exact line" -- path:line`, c.ID)
	ref, ok := ParseEvidence(c.Evidence)
	if !ok {
		if !satisfied {
			addFinding(out, codeFreeText, workspace.SevWarning, c.ID, "evidence",
				fmt.Sprintf(`%s evidence is free text; the YAML scalar is '"<line>" -- path:line'`, c.ID), fix)
			return
		}
		addFinding(out, codeEvidenceUnresolved, workspace.SevError, c.ID, "evidence",
			fmt.Sprintf(`%s evidence does not resolve: %q is not in the quoted form; the YAML scalar is '"<line>" -- path:line'`, c.ID, c.Evidence), fix)
		return
	}
	if !lineMatches(ref, read) {
		addFinding(out, codeEvidenceUnresolved, workspace.SevError, c.ID, "evidence",
			fmt.Sprintf(`%s evidence does not resolve: %q is not at %s:%d`, c.ID, ref.Quote, ref.Path, ref.Line), fix)
	}
}

// lineMatches reads one file and compares its exact cited line, trimmed, with
// the quote. A missing file or a line past the end is unresolved, never silent.
func lineMatches(ref EvidenceRef, read LineReader) bool {
	if read == nil {
		return false
	}
	body, ok := read(ref.Path)
	if !ok {
		return false
	}
	lines := strings.Split(string(body), "\n")
	if ref.Line > len(lines) {
		return false
	}
	return strings.TrimSpace(lines[ref.Line-1]) == ref.Quote
}
