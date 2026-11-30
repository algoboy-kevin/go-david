// Package output holds the pure text and JSON formatters for the read verbs.
// This file is the show half: it takes decoded items and produces strings. It
// performs no I/O and holds no package-level mutable state.
package output

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// ShowOptions are the show filters. The name is prefixed because GD-7 owns a
// separate Options type in this same package; the parent unifies the two.
type ShowOptions struct {
	Ref      string
	Body     bool
	Section  string
	MaxChars int // 0 = no bound
}

// ShowItem is one decoded item plus the body text a document form has. Exactly
// one of Requirement, Feature, Spec, Review and Document is set; Criterion is
// additionally set only when the ref names a criterion inside its requirement.
type ShowItem struct {
	Kind        string // "R","F","S","REV","DOC"
	Requirement *model.Requirement
	Feature     *model.Feature
	Spec        *model.Spec
	Review      *model.ReviewItem
	Document    *model.Document
	Criterion   *model.Criterion
}

// Resolve finds one item (or one criterion inside its requirement) by ref,
// reading the same Items collection list renders. A bare number or an unknown
// id is an error; the command layer turns it into an A8 refusal (exit 1).
func Resolve(ref string, items Items) (ShowItem, error) {
	id, err := model.ParseID(ref)
	if err != nil {
		return ShowItem{}, fmt.Errorf("unresolved ref %q: %v", ref, err)
	}
	want := id.String()
	if id.Kind == model.KindCriterion {
		parent := "R" + strconv.Itoa(id.N)
		for i := range items.Requirements {
			r := &items.Requirements[i]
			if r.ID != parent {
				continue
			}
			for j := range r.Criteria {
				c := &r.Criteria[j]
				if c.ID == want {
					return ShowItem{Kind: "R", Requirement: r, Criterion: c}, nil
				}
			}
			return ShowItem{}, fmt.Errorf("unresolved ref %q: no criterion %s", ref, want)
		}
		return ShowItem{}, fmt.Errorf("unresolved ref %q: no requirement R%d", ref, id.N)
	}
	switch id.Kind {
	case model.KindRequirement:
		for i := range items.Requirements {
			if items.Requirements[i].ID == want {
				return ShowItem{Kind: "R", Requirement: &items.Requirements[i]}, nil
			}
		}
	case model.KindFeature:
		for i := range items.Features {
			if items.Features[i].ID == want {
				return ShowItem{Kind: "F", Feature: &items.Features[i]}, nil
			}
		}
	case model.KindSpec:
		for i := range items.Specs {
			if items.Specs[i].ID == want {
				return ShowItem{Kind: "S", Spec: &items.Specs[i]}, nil
			}
		}
	case model.KindReview:
		for i := range items.Reviews {
			if items.Reviews[i].ID == want {
				return ShowItem{Kind: "REV", Review: &items.Reviews[i]}, nil
			}
		}
	case model.KindDocument:
		for i := range items.Documents {
			if items.Documents[i].ID == want {
				return ShowItem{Kind: "DOC", Document: &items.Documents[i]}, nil
			}
		}
	}
	return ShowItem{}, fmt.Errorf("unresolved ref %q: no such item", ref)
}

// ID returns the reference of the resolved item.
func (it ShowItem) ID() string {
	if it.Criterion != nil {
		return it.Criterion.ID
	}
	switch {
	case it.Requirement != nil:
		return it.Requirement.ID
	case it.Feature != nil:
		return it.Feature.ID
	case it.Spec != nil:
		return it.Spec.ID
	case it.Review != nil:
		return it.Review.ID
	case it.Document != nil:
		return it.Document.ID
	}
	return ""
}

// Title returns the title (or criterion text) of the resolved item.
func (it ShowItem) Title() string {
	if it.Criterion != nil {
		return it.Criterion.Text
	}
	switch {
	case it.Requirement != nil:
		return it.Requirement.Title
	case it.Feature != nil:
		return it.Feature.Title
	case it.Spec != nil:
		return it.Spec.Title
	case it.Review != nil:
		return it.Review.Title
	case it.Document != nil:
		return it.Document.Title
	}
	return ""
}

// State returns the state of the resolved item.
func (it ShowItem) State() string {
	if it.Criterion != nil {
		return string(it.Criterion.State)
	}
	switch {
	case it.Requirement != nil:
		return string(it.Requirement.State)
	case it.Feature != nil:
		return string(it.Feature.State)
	case it.Spec != nil:
		return string(it.Spec.State)
	case it.Review != nil:
		return string(it.Review.State)
	case it.Document != nil:
		return string(it.Document.State)
	}
	return ""
}

// Show renders the text detail. With Body or Section it renders the Markdown
// body instead; a section is sliced before the character bound is applied.
func Show(it ShowItem, opt ShowOptions) (string, error) {
	if it.Requirement == nil && it.Feature == nil && it.Spec == nil && it.Review == nil && it.Document == nil {
		return "", fmt.Errorf("nothing to show: empty item")
	}
	if opt.Body || opt.Section != "" {
		s := body(it)
		if opt.Section != "" {
			var found bool
			s, found = Section(s, opt.Section)
			if !found {
				return "", fmt.Errorf("unresolved section %q: no heading matches it", opt.Section)
			}
		}
		if opt.MaxChars > 0 {
			s, _ = Truncate(s, opt.MaxChars)
		}
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		return s, nil
	}
	return detail(it), nil
}

// body returns the free Markdown of one item.
func body(it ShowItem) string {
	switch {
	case it.Requirement != nil:
		return it.Requirement.Body
	case it.Feature != nil:
		return it.Feature.Body
	case it.Spec != nil:
		return it.Spec.Body
	case it.Review != nil:
		return it.Review.Body
	case it.Document != nil:
		return it.Document.Body
	}
	return ""
}

// detail renders one compact line followed by labelled fields. Compact lines
// use two spaces between columns, and no line carries trailing whitespace.
func detail(it ShowItem) string {
	var lines []string
	if it.Criterion != nil {
		c := it.Criterion
		lines = append(lines, columns([]string{c.ID, string(c.State), c.Text}))
		lines = append(lines,
			field("requirement", it.Requirement.ID),
			field("evidence", c.Evidence),
			field("evidence_level", string(c.EvidenceLevel)))
		return finish(lines)
	}
	switch {
	case it.Requirement != nil:
		r := it.Requirement
		lines = append(lines, columns([]string{r.ID, string(r.State), string(r.Priority), r.Phase, r.Title}))
		lines = append(lines,
			field("statement", r.Statement),
			field("rationale", r.Rationale),
			field("features", strings.Join(r.Features, ", ")),
			field("needs", strings.Join(r.Needs, ", ")),
			field("blocked", strconv.FormatBool(r.Blocked)))
		if r.BlockedReason != "" {
			lines = append(lines, field("blocked_reason", r.BlockedReason))
		}
		lines = append(lines, "criteria:")
		if len(r.Criteria) == 0 {
			lines = append(lines, "  -")
		}
		for _, c := range r.Criteria {
			lines = append(lines, "  "+columns([]string{c.ID, string(c.State), c.Text}))
		}
	case it.Feature != nil:
		f := it.Feature
		lines = append(lines, columns([]string{f.ID, string(f.State), f.Layer, f.Title}))
		lines = append(lines,
			field("needs", strings.Join(f.Needs, ", ")),
			field("optional_needs", strings.Join(f.OptionalNeeds, ", ")),
			field("requirements", strings.Join(f.Requirements, ", ")),
			field("specs", strings.Join(f.Specs, ", ")),
			field("paths", strings.Join(f.Paths, ", ")),
			field("blocked", strconv.FormatBool(f.Blocked)))
		if f.BlockedReason != "" {
			lines = append(lines, field("blocked_reason", f.BlockedReason))
		}
	case it.Spec != nil:
		s := it.Spec
		lines = append(lines, columns([]string{s.ID, string(s.State), s.Title}))
		lines = append(lines,
			field("summary", s.Summary),
			field("requirements", strings.Join(s.Requirements, ", ")),
			field("needs", strings.Join(s.Needs, ", ")),
			field("paths", strings.Join(s.Paths, ", ")),
			field("blocked", strconv.FormatBool(s.Blocked)))
	case it.Review != nil:
		v := it.Review
		lines = append(lines, columns([]string{v.ID, string(v.State), string(v.Severity), v.Title}))
		lines = append(lines,
			field("type", string(v.Type)),
			field("recommendation", v.Recommendation),
			field("blocks", strings.Join(v.Blocks, ", ")),
			field("related", strings.Join(v.Related, ", ")),
			field("decision", v.Decision),
			field("reason", v.Reason),
			field("revisit", v.Revisit))
	case it.Document != nil:
		d := it.Document
		lines = append(lines, columns([]string{d.ID, string(d.State), d.Kind, d.Title}))
		lines = append(lines,
			field("summary", d.Summary),
			field("links", strings.Join(d.Links, ", ")),
			field("superseded_by", d.SupersededBy))
	}
	return finish(lines)
}

// columns joins non-empty cells with exactly two spaces.
func columns(cells []string) string {
	parts := make([]string, 0, len(cells))
	for _, c := range cells {
		if c = strings.TrimSpace(c); c != "" {
			parts = append(parts, c)
		}
	}
	return strings.Join(parts, "  ")
}

func field(name, value string) string {
	if value == "" {
		value = "-"
	}
	return name + ": " + value
}

func finish(lines []string) string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.TrimRight(l, " \t"))
	}
	return strings.Join(out, "\n") + "\n"
}

// Section returns the section of body whose heading text or anchor equals h,
// fence-aware. A '#' line inside a ``` or ~~~ fence is not a heading, so it can
// neither start nor end a section. The heading line is included; the next real
// heading is not.
func Section(body, h string) (string, bool) {
	if h == "" {
		return "", false
	}
	lines := strings.SplitAfter(body, "\n")
	var out strings.Builder
	inSection := false
	fence := ""
	for _, raw := range lines {
		text := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		trimmed := strings.TrimLeft(text, " \t")
		if fence != "" {
			if ch, n := fenceRun(trimmed); ch == fence[0] && n >= len(fence) {
				fence = ""
			}
			if inSection {
				out.WriteString(raw)
			}
			continue
		}
		if ch, n := fenceRun(trimmed); n >= 3 {
			fence = strings.Repeat(string(ch), n)
			if inSection {
				out.WriteString(raw)
			}
			continue
		}
		if title, ok := headingText(text); ok {
			if inSection {
				return out.String(), true
			}
			if title == h || anchor(title) == strings.ToLower(h) || strings.EqualFold(anchor(title), h) {
				inSection = true
				out.WriteString(raw)
			}
			continue
		}
		if inSection {
			out.WriteString(raw)
		}
	}
	return out.String(), inSection
}

// fenceRun reports the character and length of a leading ``` or ~~~ run.
func fenceRun(s string) (byte, int) {
	if len(s) == 0 || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	i := 0
	for i < len(s) && s[i] == s[0] {
		i++
	}
	return s[0], i
}

// headingText returns the text of an ATX heading without its marks.
func headingText(line string) (string, bool) {
	s := strings.TrimLeft(line, " \t")
	n := 0
	for n < len(s) && n < 6 && s[n] == '#' {
		n++
	}
	if n == 0 || n == len(s) || (s[n] != ' ' && s[n] != '\t') {
		return "", false
	}
	title := strings.TrimSpace(s[n:])
	title = strings.TrimRight(title, "# \t")
	return title, title != ""
}

// anchor is the GitHub-style heading slug: lower-case, spaces become hyphens,
// punctuation other than '-' and '_' is dropped.
func anchor(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '\t':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Truncate bounds s to n characters (runes, so a multibyte character is never
// split) and reports the original length in one trailing line.
func Truncate(s string, n int) (string, bool) {
	if n <= 0 {
		return s, false
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s, false
	}
	head := string(runes[:n])
	line := fmt.Sprintf("… truncated: %d of %d chars\n", n, len(runes))
	if strings.HasSuffix(head, "\n") {
		return head + line, true
	}
	return head + "\n" + line, true
}
