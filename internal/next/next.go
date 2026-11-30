// Package next is the pure action engine behind `david next`. It takes decoded
// items and a list of workspace paths, applies the rule order of A8 and returns
// advice: it never writes, calls a model or touches the filesystem. The command
// layer owns all I/O.
package next

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// Fixed step texts from the A8 action table. The four ids in that table (R14,
// S4, REV3) and <file> are the example's placeholders; everything else is
// public surface and is copied verbatim.
const (
	stepReviewTemplate    = "Read docs/reviews/REV3-*.md; decide; record the decision and edit the state; run david validate and david check."
	stepDefineTemplate    = "Write the statement, rationale, one criterion and a feature link in docs/requirements/R14-*.yaml; run david validate <file>."
	stepSpecifyTemplate   = "Write docs/specs/S4-*.md with requirements: [R14] and the contract body; run david validate <file>."
	stepImplementTemplate = "Implement S4; add tests; set criteria to passed with evidence only when checks pass; run david validate and david check."
	stepVerify            = "Run the checks for each not_run criterion; record evidence; run david validate and david check."
	stepCloseTemplate     = "Set R14 state to done only when every criterion is passed or waived; run david check."
	stepDone              = "All eligible items are done; review david status."
	stepBlocked           = "Resolve the listed pending reviews or dependency gaps."
)

// stepDefineFlatTemplate is the no-features variant of stepDefineTemplate. It
// is added beside it, never in place of it, so the with-features surface stays
// byte-identical.
const stepDefineFlatTemplate = "Write the statement, rationale and one criterion in docs/requirements/R14-*.yaml; run david validate <file>."

// Action names from the A8 table.
const (
	ActionUserReview = "user_review"
	ActionDefine     = "define"
	ActionSpecify    = "specify"
	ActionImplement  = "implement"
	ActionVerify     = "verify"
	ActionClose      = "close"
	ActionDone       = "done"
	ActionBlocked    = "blocked"
)

// Options are the two A8 flags that change advice. Limit is the number of
// ordered actions to return; it must be at least 1.
type Options struct {
	Phase string
	Limit int
}

// Input is every decoded value the rules consult. Paths is the sorted file
// list of the workspace; the engine uses it only to name files to read.
type Input struct {
	Requirements []model.Requirement
	Features     []model.Feature
	Specs        []model.Spec
	Reviews      []model.ReviewItem
	Paths        []string
	DocsRoot     string
}

// Result is one action in the A8 output shape.
type Result struct {
	Action           string   `json:"action"`
	Item             string   `json:"item"`
	Why              string   `json:"why"`
	Read             []string `json:"read"`
	Steps            string   `json:"steps"`
	RequiresApproval bool     `json:"requires_approval"`
	Blocked          []string `json:"blocked"`
}

// Envelope is the versioned --json shape. The seven fields of the first
// (top-priority) action are also top-level, so a consumer of one action never
// has to reach into the actions array.
type Envelope struct {
	Schema  int      `json:"schema"`
	Command string   `json:"command"`
	OK      bool     `json:"ok"`
	Limit   int      `json:"limit"`
	Count   int      `json:"count"`
	Actions []Result `json:"actions"`
	Result
}

func (e Envelope) JSON() ([]byte, error) { return json.Marshal(e) }

// candidate is one eligible requirement and the first situation that applies
// to it in A8 table order.
type candidate struct {
	req        model.Requirement
	num        int
	priority   int
	situation  string
	spec       *model.Spec
	heldBy     []model.ReviewItem
	unmetNeeds []string
}

func priorityRank(p model.Priority) int {
	switch p {
	case model.PriorityMust:
		return 0
	case model.PriorityShould:
		return 1
	case model.PriorityCould:
		return 2
	}
	return 3
}

func idNumber(ref string) int {
	id, err := model.ParseID(ref)
	if err != nil {
		return math.MaxInt
	}
	return id.N
}

func kindRank(ref string) int {
	id, err := model.ParseID(ref)
	if err != nil {
		return 99
	}
	switch id.Kind {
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

func sortRefs(refs []string) {
	sort.SliceStable(refs, func(i, j int) bool {
		ri, rj := kindRank(refs[i]), kindRank(refs[j])
		if ri != rj {
			return ri < rj
		}
		if ni, nj := idNumber(refs[i]), idNumber(refs[j]); ni != nj {
			return ni < nj
		}
		return refs[i] < refs[j]
	})
}

// blockers is the reverse lookup of A7's blocked-work rule: a pending review
// whose requires_user_approval is true holds back its blocks. A requirement is
// also held when the review names one of its linked features or specs.
func blockers(reviews []model.ReviewItem, req model.Requirement, specs []model.Spec) []model.ReviewItem {
	refs := map[string]bool{req.ID: true}
	for _, f := range req.Features {
		refs[f] = true
	}
	for _, s := range specs {
		for _, r := range s.Requirements {
			if r == req.ID {
				refs[s.ID] = true
			}
		}
	}
	var out []model.ReviewItem
	for _, v := range reviews {
		if v.State != model.RevPending || !v.RequiresUserApproval {
			continue
		}
		for _, b := range v.Blocks {
			if refs[b] {
				out = append(out, v)
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := out[i].Severity.Rank(), out[j].Severity.Rank(); ri != rj {
			return ri < rj
		}
		return idNumber(out[i].ID) < idNumber(out[j].ID)
	})
	return out
}

// needState returns the state of one need and whether it satisfies its owner.
// Needs bind to an item of the owner's own kind (A7); R needs done, F shipped,
// S verified. A missing or malformed need is unmet.
func needState(in Input, ref string) (string, bool) {
	id, err := model.ParseID(ref)
	if err != nil {
		return "missing", false
	}
	switch id.Kind {
	case model.KindRequirement:
		for _, r := range in.Requirements {
			if r.ID == ref {
				return string(r.State), r.State == model.ReqDone
			}
		}
	case model.KindFeature:
		for _, f := range in.Features {
			if f.ID == ref {
				return string(f.State), f.State == model.FeatShipped
			}
		}
	case model.KindSpec:
		for _, s := range in.Specs {
			if s.ID == ref {
				return string(s.State), s.State == model.SpecVerified
			}
		}
	}
	return "missing", false
}

func unmetNeeds(in Input, refs []string) []string {
	var out []string
	for _, ref := range refs {
		if state, ok := needState(in, ref); !ok {
			out = append(out, fmt.Sprintf("%s is %s", ref, state))
		}
	}
	return out
}

// linkedSpecs returns the specs that name this requirement, sorted by id.
func linkedSpecs(specs []model.Spec, ref string) []model.Spec {
	var out []model.Spec
	for _, s := range specs {
		for _, r := range s.Requirements {
			if r == ref {
				out = append(out, s)
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return idNumber(out[i].ID) < idNumber(out[j].ID) })
	return out
}

// situation applies the A8 table in row order to one requirement.
func situation(r model.Requirement, specs []model.Spec) (string, *model.Spec) {
	switch r.State {
	case model.ReqDraft:
		return ActionDefine, nil
	case model.ReqApproved:
		linked := linkedSpecs(specs, r.ID)
		for i := range linked {
			if linked[i].State == model.SpecApproved || linked[i].State == model.SpecImplemented || linked[i].State == model.SpecVerified {
				return ActionImplement, &linked[i]
			}
		}
		return ActionSpecify, nil
	case model.ReqInProgress:
		for _, c := range r.Criteria {
			if c.State == model.CritNotRun || c.State == model.CritFailed {
				return ActionVerify, nil
			}
		}
		return ActionClose, nil
	}
	return "", nil
}

// blockedLines lists every item that cannot be offered and why, in the stable
// (kind, numeric id) order used everywhere else in david.
func blockedLines(in Input, eligible map[string]bool, held map[string][]model.ReviewItem) []string {
	type entry struct {
		ref     string
		reasons []string
	}
	byRef := make(map[string]*entry)
	add := func(ref, reason string) {
		e := byRef[ref]
		if e == nil {
			e = &entry{ref: ref}
			byRef[ref] = e
		}
		for _, have := range e.reasons {
			if have == reason {
				return
			}
		}
		e.reasons = append(e.reasons, reason)
	}
	for _, r := range in.Requirements {
		if eligible[r.ID] {
			continue
		}
		if r.Blocked {
			add(r.ID, fmt.Sprintf("blocked: %s", orReason(r.BlockedReason, "no reason given")))
		}
		for _, n := range unmetNeeds(in, r.Needs) {
			add(r.ID, "needs "+n)
		}
		for _, v := range held[r.ID] {
			add(r.ID, fmt.Sprintf("held by %s, %s, %s", v.ID, v.State, v.Severity))
		}
	}
	for _, f := range in.Features {
		if f.Blocked {
			add(f.ID, fmt.Sprintf("blocked: %s", orReason(f.BlockedReason, "no reason given")))
		}
		for _, n := range unmetNeeds(in, f.Needs) {
			add(f.ID, "needs "+n)
		}
	}
	for _, s := range in.Specs {
		if s.Blocked {
			add(s.ID, fmt.Sprintf("blocked: %s", orReason(s.BlockedReason, "no reason given")))
		}
		for _, n := range unmetNeeds(in, s.Needs) {
			add(s.ID, "needs "+n)
		}
	}
	refs := make([]string, 0, len(byRef))
	for ref := range byRef {
		refs = append(refs, ref)
	}
	sortRefs(refs)
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		out = append(out, fmt.Sprintf("%s (%s)", ref, strings.Join(byRef[ref].reasons, "; ")))
	}
	return out
}

func orReason(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return strings.TrimSpace(s)
}

// Decide returns at most opt.Limit actions in rule order. It never mutates
// its input and never reads a map in output order.
func Decide(in Input, opt Options) ([]Result, error) {
	limit := opt.Limit
	if limit <= 0 {
		return nil, fmt.Errorf("limit %d: use a positive whole number", limit)
	}
	if limit > 100 {
		return nil, fmt.Errorf("limit %d: the maximum is 100", limit)
	}

	var candidates []candidate
	heldBy := make(map[string][]model.ReviewItem)
	for _, r := range in.Requirements {
		if opt.Phase != "" && r.Phase != opt.Phase {
			continue
		}
		act, spec := situation(r, in.Specs)
		if act == "" || r.Blocked {
			continue
		}
		needs := unmetNeeds(in, r.Needs)
		if len(needs) > 0 {
			continue
		}
		h := blockers(in.Reviews, r, in.Specs)
		if len(h) > 0 {
			heldBy[r.ID] = h
			continue
		}
		candidates = append(candidates, candidate{req: r, num: idNumber(r.ID), priority: priorityRank(r.Priority), situation: act, spec: spec})
	}
	// A8 order: priority, then lowest numeric id, then the table order encoded
	// in situation() (an item can only have one situation, so the third key is
	// the raw id, making ties total).
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.priority != b.priority {
			return a.priority < b.priority
		}
		if a.num != b.num {
			return a.num < b.num
		}
		return a.req.ID < b.req.ID
	})

	eligible := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		eligible[c.req.ID] = true
	}
	blocked := blockedLines(in, eligible, heldBy)

	// Rule 1: a pending approval review holding the top candidate wins over
	// every other action, including a lower-priority eligible item.
	var out []Result
	top := make([]string, 0, len(heldBy))
	for ref := range heldBy {
		top = append(top, ref)
	}
	sortRefs(top)
	for _, ref := range top {
		if len(out) >= limit {
			break
		}
		out = append(out, reviewResult(in, ref, heldBy[ref], blocked))
	}

	// A held item is never offered. Rule 1 consumes the review first; the
	// remaining slots go to the highest-priority eligible items.
	for _, c := range candidates {
		if len(out) >= limit {
			break
		}
		out = append(out, requirementResult(in, c, blocked))
	}
	if len(out) == 0 {
		act := ActionDone
		if len(blocked) > 0 {
			act = ActionBlocked
		}
		item := "-"
		why := "All eligible items are done; no eligible requirement remains."
		if act == ActionBlocked {
			why = "No eligible requirement: " + strings.Join(blocked, "; ") + "."
		}
		out = append(out, Result{
			Action: act, Item: item, Why: why,
			Read: []string{}, Steps: stepFor(act, "", "", "", len(in.Features) == 0),
			RequiresApproval: false, Blocked: blocked,
		})
	}
	return out, nil
}

func reviewResult(in Input, ref string, reviews []model.ReviewItem, blocked []string) Result {
	v := reviews[0]
	held := ref
	step := strings.Replace(stepReviewTemplate, "REV3", v.ID, 1)
	return Result{
		Action:           ActionUserReview,
		Item:             fmt.Sprintf("%s %s   (%s, %s, blocks %s)", v.ID, strings.TrimSpace(v.Title), v.State, v.Severity, held),
		Why:              fmt.Sprintf("%s is %s (%s), requires user approval and blocks %s.", v.ID, v.State, v.Severity, held),
		Read:             pathsFor(in, v.ID),
		Steps:            step,
		RequiresApproval: true,
		Blocked:          blocked,
	}
}

func requirementResult(in Input, c candidate, blocked []string) Result {
	r := c.req
	flat := len(in.Features) == 0
	reads := pathsFor(in, r.ID)
	if c.spec != nil {
		for _, p := range pathsFor(in, c.spec.ID) {
			dup := false
			for _, have := range reads {
				if have == p {
					dup = true
					break
				}
			}
			if !dup {
				reads = append(reads, p)
			}
		}
	}
	file := "<file>"
	if len(reads) > 0 {
		file = reads[0]
	}
	// With no linked spec the A8 text keeps the example's next spec id; the
	// command layer never invents an id for a file that does not exist yet.
	rid, sid := r.ID, "S4"
	if c.spec != nil {
		sid = c.spec.ID
	}
	step := stepFor(c.situation, rid, sid, file, flat)

	var why []string
	why = append(why, fmt.Sprintf("%s is %s", r.ID, r.State))
	switch c.situation {
	case ActionDefine:
		if flat {
			why = append(why, "a statement, rationale and criterion are needed")
		} else {
			why = append(why, "a statement, rationale, criterion and feature link are needed")
		}
	case ActionSpecify:
		why = append(why, "no approved spec is linked")
	case ActionImplement:
		why = append(why, fmt.Sprintf("%s is %s", sid, c.spec.State))
	case ActionVerify:
		why = append(why, "a criterion is not_run or failed")
	case ActionClose:
		why = append(why, "every criterion is passed or waived")
	}
	for _, f := range r.Features {
		state, ok := needState(in, f)
		if ok {
			why = append(why, fmt.Sprintf("%s (feature) is %s", f, state))
		}
	}
	for _, n := range r.Needs {
		state, _ := needState(in, n)
		why = append(why, fmt.Sprintf("%s (needs) is %s", n, state))
	}
	why = append(why, "no pending review blocks it")
	item := fmt.Sprintf("%s %s   (state %s, priority %s, phase %s)", r.ID, strings.TrimSpace(r.Title), r.State, orReason(string(r.Priority), "-"), orReason(r.Phase, "-"))
	if c.situation == ActionImplement {
		item = fmt.Sprintf("%s %s   (requirement %s, spec %s %s)", r.ID, strings.TrimSpace(r.Title), r.ID, sid, c.spec.State)
	}
	return Result{
		Action: c.situation, Item: item, Why: strings.Join(why, ", ") + ".",
		Read: reads, Steps: step, RequiresApproval: false, Blocked: blocked,
	}
}

// stepFor renders the fixed A8 step text. flat selects the draft variant for
// a workspace with no features; it has no effect on the other situations.
func stepFor(act, rid, sid, file string, flat bool) string {
	switch act {
	case ActionUserReview:
		return strings.Replace(stepReviewTemplate, "REV3", rid, 1)
	case ActionDefine:
		tmpl := stepDefineTemplate
		if flat {
			tmpl = stepDefineFlatTemplate
		}
		s := strings.Replace(tmpl, "R14", rid, 1)
		return strings.Replace(s, "<file>", file, 1)
	case ActionSpecify:
		s := strings.Replace(stepSpecifyTemplate, "S4", sid, 1)
		s = strings.Replace(s, "R14", rid, 1)
		return strings.Replace(s, "<file>", file, 1)
	case ActionImplement:
		return strings.Replace(stepImplementTemplate, "S4", sid, 1)
	case ActionVerify:
		return stepVerify
	case ActionClose:
		return strings.Replace(stepCloseTemplate, "R14", rid, 1)
	case ActionDone:
		return stepDone
	case ActionBlocked:
		return stepBlocked
	}
	return ""
}

// pathsFor resolves an id to the file that holds it. Only the sorted path list
// is used, so the answer does not depend on map iteration or the input order.
func pathsFor(in Input, ref string) []string {
	id, err := model.ParseID(ref)
	if err != nil {
		return []string{}
	}
	prefix := ref + "-"
	var found string
	for _, p := range in.Paths {
		base := p
		if slash := strings.LastIndexByte(base, '/'); slash >= 0 {
			base = base[slash+1:]
		}
		if base != ref && !strings.HasPrefix(base, prefix) {
			continue
		}
		if want, ok := dirFor(id.Kind); ok && !strings.Contains(p, want+"/") {
			continue
		}
		if found == "" || p < found {
			found = p
		}
	}
	if found != "" {
		return []string{found}
	}
	root := in.DocsRoot
	if root == "" {
		root = "docs"
	}
	if dir, ok := dirFor(id.Kind); ok {
		return []string{root + "/" + dir + "/" + ref + "-*.md"}
	}
	return []string{}
}

func dirFor(kind model.Kind) (string, bool) {
	switch kind {
	case model.KindRequirement:
		return "requirements", true
	case model.KindFeature:
		return "features", true
	case model.KindSpec:
		return "specs", true
	case model.KindReview:
		return "reviews", true
	case model.KindDocument:
		return "supporting", true
	}
	return "", false
}

// Text renders the A8 fields, one block per action, in a fixed order.
func Text(results []Result) string {
	blocks := make([]string, 0, len(results))
	for _, r := range results {
		reads := "-"
		if len(r.Read) > 0 {
			reads = strings.Join(r.Read, " ")
		}
		blocked := "-"
		if len(r.Blocked) > 0 {
			blocked = strings.Join(r.Blocked, ", ")
		}
		blocks = append(blocks, strings.Join([]string{
			"action: " + r.Action,
			"item: " + r.Item,
			"why: " + r.Why,
			"read: " + reads,
			"steps: " + r.Steps,
			"requires_approval: " + strconv.FormatBool(r.RequiresApproval),
			"blocked: " + blocked,
		}, "\n"))
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// JSON renders the versioned envelope for the same results.
func JSON(results []Result, limit int) ([]byte, error) {
	actions := make([]Result, len(results))
	copy(actions, results)
	env := Envelope{Schema: 1, Command: "next", OK: true, Limit: limit, Count: len(actions), Actions: actions}
	if len(actions) > 0 {
		env.Result = actions[0]
	}
	return env.JSON()
}
