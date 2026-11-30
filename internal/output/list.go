// Package output renders the compact text and versioned JSON shapes of the
// read commands. It is pure: no filesystem, network, clock or process I/O, and
// no package-level mutable state. The command layer owns all I/O.
package output

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// Kind selects the item kind list prints. "" selects every kind.
type Kind string

const (
	KindAll         Kind = ""
	KindRequirement Kind = "R"
	KindFeature     Kind = "F"
	KindSpec        Kind = "S"
	KindReview      Kind = "REV"
	KindDocument    Kind = "DOC"
)

// Options are the list filters.
type Options struct {
	Kind   Kind
	Phase  string
	State  string
	NextID bool
}

// Items is every decoded item in the workspace.
type Items struct {
	Requirements []model.Requirement
	Features     []model.Feature
	Specs        []model.Spec
	Reviews      []model.ReviewItem
	Documents    []model.Document
}

// Refusal is an error that carries one model.Problem. Usage marks a bad flag
// or argument (exit 2); a plain refusal is a data error (exit 1).
type Refusal struct {
	Problem model.Problem
	Usage   bool
}

func (r *Refusal) Error() string { return r.Problem.String() }

func refuse(kind, field, message, fix string, usage bool) error {
	return &Refusal{
		Problem: model.Problem{Path: "david list", Field: field, Message: message, Fix: fix},
		Usage:   usage,
	}
}

func validKind(k Kind) bool {
	switch k {
	case KindAll, KindRequirement, KindFeature, KindSpec, KindReview, KindDocument:
		return true
	}
	return false
}

// statesFor returns the strict state enumeration for one kind. For all kinds
// it returns the union, so --state can be used without a kind argument.
func statesFor(k Kind) []string {
	switch k {
	case KindRequirement:
		return []string{"draft", "approved", "in_progress", "done", "dropped"}
	case KindFeature:
		return []string{"planned", "in_progress", "shipped", "cut"}
	case KindSpec:
		return []string{"draft", "approved", "implemented", "verified", "superseded"}
	case KindReview:
		return []string{"pending", "approved", "rejected", "deferred"}
	case KindDocument:
		return []string{"current", "superseded"}
	case KindAll:
		return []string{
			"draft", "approved", "in_progress", "done", "dropped",
			"planned", "shipped", "cut", "implemented", "verified", "superseded",
			"pending", "rejected", "deferred", "current",
		}
	}
	return nil
}

func validateOptions(opt Options) error {
	if !validKind(opt.Kind) {
		return refuse("", "kind", fmt.Sprintf("unknown kind %q", string(opt.Kind)),
			"use R, F, S, REV, DOC, or omit KIND for all", true)
	}
	if opt.State != "" {
		known := false
		for _, s := range statesFor(opt.Kind) {
			if s == opt.State {
				known = true
				break
			}
		}
		if !known {
			return refuse("", "state", fmt.Sprintf("unknown state %q for kind %s", opt.State, kindLabel(opt.Kind)),
				"use one of "+strings.Join(statesFor(opt.Kind), ", "), false)
		}
	}
	return nil
}

func kindLabel(k Kind) string {
	if k == KindAll {
		return "any kind"
	}
	return string(k)
}

// List renders the text lines (one per item, "\n"-terminated) in stable
// order: kind in R, F, S, REV, DOC order then numeric ID ascending.
func List(items Items, opt Options) (string, error) {
	if err := validateOptions(opt); err != nil {
		return "", err
	}
	if opt.NextID {
		id, err := NextID(items, opt.Kind)
		if err != nil {
			return "", err
		}
		return id + "\n", nil
	}
	lines := textLines(items, opt)
	if len(lines) == 0 {
		return "", nil
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// NextID returns the next free ID for one kind. A10 fixes the rule as
// max(n)+1 over the working tree: IDs are never reused, so a gap stays
// reserved and is not "free". An empty kind has no next ID (a refusal), and an
// empty workspace starts at 1.
func NextID(items Items, k Kind) (string, error) {
	if !validKind(k) {
		return "", refuse("", "kind", fmt.Sprintf("unknown kind %q", string(k)),
			"use R, F, S, REV or DOC", true)
	}
	if k == KindAll {
		return "", refuse("", "kind", "--next-id needs one KIND",
			"run david list R --next-id", true)
	}
	var ids []string
	switch k {
	case KindRequirement:
		for _, r := range items.Requirements {
			ids = append(ids, r.ID)
		}
	case KindFeature:
		for _, f := range items.Features {
			ids = append(ids, f.ID)
		}
	case KindSpec:
		for _, s := range items.Specs {
			ids = append(ids, s.ID)
		}
	case KindReview:
		for _, r := range items.Reviews {
			ids = append(ids, r.ID)
		}
	case KindDocument:
		for _, d := range items.Documents {
			ids = append(ids, d.ID)
		}
	}
	max := 0
	for _, raw := range ids {
		id, err := model.ParseID(raw)
		if err != nil || id.Kind != kindModel(k) || id.N <= 0 {
			continue
		}
		if id.N > max {
			max = id.N
		}
	}
	return fmt.Sprintf("%s%d", string(k), max+1), nil
}

func kindModel(k Kind) model.Kind {
	switch k {
	case KindRequirement:
		return model.KindRequirement
	case KindFeature:
		return model.KindFeature
	case KindSpec:
		return model.KindSpec
	case KindReview:
		return model.KindReview
	case KindDocument:
		return model.KindDocument
	}
	return ""
}

// numbered is one item with its parsed kind rank and number for sorting.
type numbered struct {
	rank int
	n    int
	raw  string
	line string
}

// rankOf maps a parsed model kind to the fixed display order R, F, S, REV, DOC.
func rankOf(k model.Kind) int {
	switch k {
	case model.KindRequirement:
		return 0
	case model.KindFeature:
		return 1
	case model.KindSpec:
		return 2
	case model.KindReview:
		return 3
	case model.KindDocument:
		return 4
	}
	return 99
}

func textLines(items Items, opt Options) []string {
	add := func(out *[]numbered, k Kind, raw, line string) {
		if opt.Kind != KindAll && opt.Kind != k {
			return
		}
		id, err := model.ParseID(raw)
		rank, n := 99, 0
		if err == nil {
			rank = rankOf(id.Kind)
			n = id.N
		}
		*out = append(*out, numbered{rank: rank, n: n, raw: raw, line: line})
	}

	var all []numbered
	for _, r := range items.Requirements {
		if opt.Phase != "" && r.Phase != opt.Phase {
			continue
		}
		if opt.State != "" && string(r.State) != opt.State {
			continue
		}
		passed, total := criteriaRatio(r.Criteria)
		add(&all, KindRequirement, r.ID, strings.Join([]string{
			r.ID,
			string(r.State),
			string(r.Priority),
			orDash(r.Phase),
			r.Title,
			"F:" + idListInt(numbersFor(r.Features)),
			"S:" + idListInt(reverseSpecs(items.Specs, r.ID)),
			fmt.Sprintf("A:%d/%d", passed, total),
		}, "  "))
	}
	for _, f := range items.Features {
		// The Go model has no feature phase: that column is always "-".
		if opt.Phase != "" {
			continue
		}
		if opt.State != "" && string(f.State) != opt.State {
			continue
		}
		add(&all, KindFeature, f.ID, strings.Join([]string{
			f.ID,
			string(f.State),
			orDash(f.Layer),
			"-",
			f.Title,
			"needs F:" + idListInt(numbersFor(f.Needs)),
			"R:" + idListInt(numbersFor(f.Requirements)),
			"S:" + idListInt(numbersFor(f.Specs)),
		}, "  "))
	}
	for _, s := range items.Specs {
		if opt.Phase != "" {
			continue
		}
		if opt.State != "" && string(s.State) != opt.State {
			continue
		}
		add(&all, KindSpec, s.ID, strings.Join([]string{
			s.ID,
			string(s.State),
			s.Title,
			"R:" + idListInt(numbersFor(s.Requirements)),
			"F:" + idListInt(reverseFeaturesBySpec(items.Features, s.ID)),
		}, "  "))
	}
	for _, r := range items.Reviews {
		if opt.Phase != "" {
			continue
		}
		if opt.State != "" && string(r.State) != opt.State {
			continue
		}
		add(&all, KindReview, r.ID, strings.Join([]string{
			r.ID,
			string(r.State),
			string(r.Severity),
			r.Title,
			"blocks " + idListStrings(r.Blocks),
		}, "  "))
	}
	for _, d := range items.Documents {
		if opt.Phase != "" {
			continue
		}
		if opt.State != "" && string(d.State) != opt.State {
			continue
		}
		add(&all, KindDocument, d.ID, strings.Join([]string{
			d.ID,
			orDash(d.Kind),
			string(d.State),
			d.Title,
			"links " + idListStrings(d.Links),
		}, "  "))
	}

	sort.SliceStable(all, func(i, j int) bool {
		if all[i].rank != all[j].rank {
			return all[i].rank < all[j].rank
		}
		if all[i].n != all[j].n {
			return all[i].n < all[j].n
		}
		return all[i].raw < all[j].raw
	})
	out := make([]string, 0, len(all))
	for _, v := range all {
		out = append(out, v.line)
	}
	return out
}

// criteriaRatio counts passed and waived criteria as passed: PRD section 7
// accepts either as proof that a requirement is done.
func criteriaRatio(criteria []model.Criterion) (int, int) {
	passed := 0
	for _, c := range criteria {
		if c.State == model.CritPassed || c.State == model.CritWaived {
			passed++
		}
	}
	return passed, len(criteria)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// numbersFor keeps only numeric IDs; a list of empty or unknown refs renders
// as "-", never as a trailing space.
func numbersFor(refs []string) []int {
	out := make([]int, 0, len(refs))
	for _, ref := range refs {
		id, err := model.ParseID(ref)
		if err == nil && id.N > 0 {
			out = append(out, id.N)
		}
	}
	return out
}

func reverseSpecs(specs []model.Spec, ref string) []int {
	out := make([]int, 0, 1)
	for _, s := range specs {
		for _, r := range s.Requirements {
			if r == ref {
				if id, err := model.ParseID(s.ID); err == nil && id.N > 0 {
					out = append(out, id.N)
				}
				break
			}
		}
	}
	return out
}

func reverseFeaturesBySpec(features []model.Feature, ref string) []int {
	out := make([]int, 0, 1)
	for _, f := range features {
		for _, s := range f.Specs {
			if s == ref {
				if id, err := model.ParseID(f.ID); err == nil && id.N > 0 {
					out = append(out, id.N)
				}
				break
			}
		}
	}
	return out
}

func idListInt(ids []int) string {
	if len(ids) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(ids))
	for _, n := range ids {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ",")
}

func idListStrings(refs []string) string {
	if len(refs) == 0 {
		return "-"
	}
	return strings.Join(refs, ",")
}

func number(raw string) int {
	id, err := model.ParseID(raw)
	if err != nil {
		return 0
	}
	return id.N
}

// itemJSON builds one object using the reference field names. Keys the model
// does not carry stay null, 0 or [] as the reference corpus shows.
func itemJSON(k Kind, id, title, state, stateReason, phase, priority, rationale, statement, body string,
	blocked bool, blockedReason, supersededBy string, links map[string]any, extra map[string]any) map[string]any {
	item := map[string]any{
		"blocked":        0,
		"blocked_reason": nil,
		"body_chars":     len(body),
		"hypothesis_ref": nil,
		"id":             number(id),
		"kind":           itemKind(k),
		"legacy":         0,
		"links":          links,
		"notes":          nil,
		"origin":         nil,
		"phase":          phase,
		"prd_ref":        nil,
		"priority":       priority,
		"project":        nil,
		"rationale":      rationale,
		"ref":            id,
		"statement":      statement,
		"status":         state,
		"status_reason":  nullable(stateReason),
		"superseded_by":  nullable(supersededBy),
		"title":          title,
		"updated_at":     nil,
	}
	if blocked {
		item["blocked"] = 1
	}
	item["blocked_reason"] = nullable(blockedReason)
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func itemKind(k Kind) string {
	switch k {
	case KindRequirement:
		return "requirement"
	case KindFeature:
		return "feature"
	case KindSpec:
		return "spec"
	case KindReview:
		return "review"
	case KindDocument:
		return "document"
	}
	return ""
}

// JSON renders the {"schema":1,"command":"list",...} envelope. The bytes carry
// no trailing newline; the command layer adds one, as it does for validate.
func JSON(items Items, opt Options) ([]byte, error) {
	if err := validateOptions(opt); err != nil {
		return nil, err
	}
	if opt.NextID {
		if _, err := NextID(items, opt.Kind); err != nil {
			return nil, err
		}
	}
	filtered := filterItems(items, opt)
	if opt.NextID {
		filtered = Items{}
	}
	rendered := make([]any, 0, countItems(filtered))
	for _, r := range filtered.Requirements {
		passed, total := criteriaRatio(r.Criteria)
		// Full criterion refs, not their numeric part: R20.1 and R20.2 both
		// reduce to 20, so a consumer could not say WHICH criterion passed.
		criteria := make([]string, 0, len(r.Criteria))
		for _, c := range r.Criteria {
			criteria = append(criteria, c.ID)
		}
		links := map[string]any{
			"criteria":        criteria,
			"criteria_passed": passed,
			"criteria_total":  total,
			"features":        numbersFor(r.Features),
			"specs":           reverseSpecs(items.Specs, r.ID),
		}
		rendered = append(rendered, itemJSON(KindRequirement, r.ID, r.Title, string(r.State), r.StateReason,
			r.Phase, string(r.Priority), r.Rationale, r.Statement, r.Body,
			r.Blocked, r.BlockedReason, r.SupersededBy, links, nil))
	}
	for _, f := range filtered.Features {
		links := map[string]any{
			"criteria":        []int{},
			"criteria_passed": 0,
			"criteria_total":  0,
			"features":        numbersFor(f.Needs),
			"specs":           numbersFor(f.Specs),
			"needs":           numbersFor(f.Needs),
			"requirements":    numbersFor(f.Requirements),
		}
		extra := map[string]any{
			"layer": f.Layer,
		}
		rendered = append(rendered, itemJSON(KindFeature, f.ID, f.Title, string(f.State), f.StateReason,
			"", "", "", "", f.Body, f.Blocked, f.BlockedReason, "", links, extra))
	}
	for _, s := range filtered.Specs {
		links := map[string]any{
			"criteria":        []int{},
			"criteria_passed": 0,
			"criteria_total":  0,
			"features":        reverseFeaturesBySpec(items.Features, s.ID),
			"specs":           []int{},
			"needs":           numbersFor(s.Needs),
			"requirements":    numbersFor(s.Requirements),
		}
		rendered = append(rendered, itemJSON(KindSpec, s.ID, s.Title, string(s.State), "",
			"", "", "", s.Summary, s.Body, s.Blocked, s.BlockedReason, s.SupersededBy, links, nil))
	}
	for _, r := range filtered.Reviews {
		links := map[string]any{
			"criteria":        []int{},
			"criteria_passed": 0,
			"criteria_total":  0,
			"features":        []int{},
			"specs":           []int{},
			"blocks":          numbersFor(r.Blocks),
			"related":         numbersFor(r.Related),
		}
		extra := map[string]any{
			"recommendation": r.Recommendation,
			"severity":       string(r.Severity),
			"type":           string(r.Type),
		}
		rendered = append(rendered, itemJSON(KindReview, r.ID, r.Title, string(r.State), "",
			"", "", "", r.Summary, r.Body, false, "", r.SupersededBy, links, extra))
	}
	for _, d := range filtered.Documents {
		links := map[string]any{
			"criteria":        []int{},
			"criteria_passed": 0,
			"criteria_total":  0,
			"features":        []int{},
			"specs":           []int{},
			"links":           d.Links,
		}
		extra := map[string]any{"doc_kind": d.Kind}
		rendered = append(rendered, itemJSON(KindDocument, d.ID, d.Title, string(d.State), "",
			"", "", "", d.Summary, d.Body, false, "", d.SupersededBy, links, extra))
	}

	envelope := map[string]any{
		"schema":  1,
		"command": "list",
		"ok":      true,
		"kind":    string(opt.Kind),
		"count":   len(rendered),
		"project": nil,
		"items":   rendered,
	}
	return json.Marshal(envelope)
}

func filterItems(items Items, opt Options) Items {
	out := Items{}
	keep := func(k Kind, state, phase string) bool {
		if opt.Kind != KindAll && opt.Kind != k {
			return false
		}
		if opt.Phase != "" && (k != KindRequirement || phase != opt.Phase) {
			return false
		}
		return opt.State == "" || state == opt.State
	}
	for _, r := range items.Requirements {
		if keep(KindRequirement, string(r.State), r.Phase) {
			out.Requirements = append(out.Requirements, r)
		}
	}
	for _, f := range items.Features {
		if keep(KindFeature, string(f.State), "") {
			out.Features = append(out.Features, f)
		}
	}
	for _, s := range items.Specs {
		if keep(KindSpec, string(s.State), "") {
			out.Specs = append(out.Specs, s)
		}
	}
	for _, r := range items.Reviews {
		if keep(KindReview, string(r.State), "") {
			out.Reviews = append(out.Reviews, r)
		}
	}
	for _, d := range items.Documents {
		if keep(KindDocument, string(d.State), "") {
			out.Documents = append(out.Documents, d)
		}
	}
	return out
}

func countItems(items Items) int {
	return len(items.Requirements) + len(items.Features) + len(items.Specs) + len(items.Reviews) + len(items.Documents)
}
