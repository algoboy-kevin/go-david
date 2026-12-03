// Package gates stays I/O-free: this file resolves quoted evidence against a
// LineReader supplied by the command layer (working tree or git revision).
package gates

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const (
	codeEvidenceUnresolved = "evidence_unresolved"
	codeEvidenceLevelNone  = "evidence_level_none"
	codeEvidenceLevelLow   = "evidence_level_low"
)

// verbActions is the lexicon from R33's binding ruling: whole words, any case.
// A criterion whose text promises one of these actions cannot be proven by a
// test that injects a runner, so a unit level is a claim the model can see.
// "writes" is deliberately absent: file writes are ordinary unit-testable
// behaviour, and a negated "writes nothing" is not a verb-reachability claim.
var verbActions = regexp.MustCompile(`(?i)\b(runs|launches|prints|exits|installs|connects|serves|executes)\b`)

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
//
// It also judges the declared level, which needs no file read: a satisfied
// criterion cannot declare none (evidence_level_none, error), and a criterion
// whose text names a verb action cannot rest on unit alone
// (evidence_level_low, warning). The check stays read-only.
func CheckEvidence(items output.Items, read LineReader) []workspace.Finding {
	var out []workspace.Finding
	for _, r := range items.Requirements {
		for _, c := range r.Criteria {
			checkEvidenceLevel(c, &out)
			checkEvidenceCriterion(c, read, &out)
		}
	}
	return sortFindings(out)
}

// checkEvidenceLevel applies R33: the two level shapes check can see without
// reading a test. A warning is advisory; only --strict turns it into exit 1.
func checkEvidenceLevel(c model.Criterion, out *[]workspace.Finding) {
	if criterionSatisfied(c) && c.EvidenceLevel == model.EvNone {
		addFinding(out, codeEvidenceLevelNone, workspace.SevError, c.ID, "evidence_level",
			fmt.Sprintf("%s is %s but declares evidence_level none", c.ID, c.State),
			"set evidence_level to the level the proof actually has")
	}
	if criterionSatisfied(c) && c.EvidenceLevel == model.EvUnit {
		if verb := verbActions.FindString(c.Text); verb != "" {
			addFinding(out, codeEvidenceLevelLow, workspace.SevWarning, c.ID, "evidence_level",
				fmt.Sprintf("%s declares evidence_level unit but its text names the verb action %q", c.ID, verb),
				"prove the verb through the built binary or declare unit honestly")
		}
	}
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
		if line, count := UniqueQuoteLine(ref, read); count == 1 {
			// Propose, never write: check is a read verb (card ruling). The
			// moved line is named in the fix so the user can copy it.
			fix += fmt.Sprintf("; same quote is now at %s:%d", ref.Path, line)
		}
		addFinding(out, codeEvidenceUnresolved, workspace.SevError, c.ID, "evidence",
			fmt.Sprintf(`%s evidence does not resolve: %q is not at %s:%d`, c.ID, ref.Quote, ref.Path, ref.Line), fix)
	}
}

// QuoteLines returns every 1-based line number in body whose trimmed text is
// exactly quote. It is the one definition of "the quote occurs at line N", so
// check's proposal and evidence rebase cannot disagree about where a moved
// quote sits.
func QuoteLines(body []byte, quote string) []int {
	var out []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == quote {
			out = append(out, i+1)
		}
	}
	return out
}

// UniqueQuoteLine resolves ref's quote inside ref's file and reports the one
// line that holds it, with count saying how many lines do. A caller acts on
// the line only when count is exactly 1; zero and several are both refusals
// that must name the count.
func UniqueQuoteLine(ref EvidenceRef, read LineReader) (line, count int) {
	if read == nil {
		return 0, 0
	}
	body, ok := read(ref.Path)
	if !ok {
		return 0, 0
	}
	lines := QuoteLines(body, ref.Quote)
	if len(lines) == 1 {
		return lines[0], 1
	}
	return 0, len(lines)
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
