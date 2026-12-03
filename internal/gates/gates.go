// Package gates is the pure entry-condition table for item states (A7). It
// takes decoded values, returns findings, and performs no I/O of any kind.
// File paths are deliberately left empty: the shared loader carries values,
// not paths, and the command layer owns the file-to-item mapping.
package gates

import (
	"fmt"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

const (
	codeStateGate   = "state_gate_unmet"
	codeReviewGate  = "review_gate_unmet"
	codeBlockedWork = "blocked_work"
	codeFreeText    = "evidence_free_text"
)

// Check returns the state-gate findings for every item. Evidence RESOLUTION is
// GD-13: this pass judges the evidence FORM only. Approval gates (GD-17) and
// diff codes (GD-14) are separate cards. cfg is accepted so the signature is
// stable for the later config-driven gates; no gate in this card reads it.
//
// Findings are ordered by kind (R, F, S, REV, DOC), then numeric ref, then
// field, then message, independently of the order of items in the input.
func Check(items output.Items, cfg model.Config) []workspace.Finding {
	_ = cfg
	var out []workspace.Finding
	checkRequirements(items, &out)
	checkFeatures(items, &out)
	checkSpecs(items, &out)
	checkReviews(items, &out)
	checkDocuments(items, &out)
	checkBlockedWork(items, &out)
	return sortFindings(out)
}

func addFinding(out *[]workspace.Finding, code string, severity workspace.Severity, ref, field, message, fix string) {
	*out = append(*out, workspace.Finding{
		Code: code, Severity: severity, Ref: ref,
		File: "", Field: field, Message: message, Fix: fix,
	})
}

func stateUnmet(out *[]workspace.Finding, ref, field, message, fix string) {
	addFinding(out, codeStateGate, workspace.SevError, ref, field, message, fix)
}

// checkRequirements applies every R row and the nested C rows of A7.
func checkRequirements(items output.Items, out *[]workspace.Finding) {
	for _, r := range items.Requirements {
		switch r.State {
		case model.ReqApproved:
			if strings.TrimSpace(r.Rationale) == "" {
				stateUnmet(out, r.ID, "rationale", "approved requires a rationale",
					fmt.Sprintf("add rationale to %s", r.ID))
			}
			if len(r.Features) == 0 {
				// A workspace may hold requirements and no features: david's own
				// repository does, and the dogfood stops there if approval needs a
				// feature that does not exist. In that shape the feature link has no
				// target, so the criterion is what makes the requirement reviewable.
				if len(items.Features) == 0 {
					if len(r.Criteria) == 0 {
						stateUnmet(out, r.ID, "criteria",
							"approved requires a rationale and one criterion in a workspace with no features",
							fmt.Sprintf("add a criterion to %s", r.ID))
					}
				} else {
					stateUnmet(out, r.ID, "features", "approved requires at least one linked feature",
						fmt.Sprintf("link a feature in %s", r.ID))
				}
			}
		case model.ReqInProgress:
			// A spec describes how a feature is built; in a workspace with no
			// features there is nothing for it to describe, so in_progress rests on
			// the criteria alone (same shape as the approved rule above).
			if len(items.Features) != 0 && !hasApprovedSpec(items, r.ID) {
				stateUnmet(out, r.ID, "specs", "in_progress requires a spec at approved or later",
					fmt.Sprintf("link an approved spec to %s", r.ID))
			}
			if len(r.Criteria) == 0 {
				stateUnmet(out, r.ID, "criteria", "in_progress requires at least one criterion",
					fmt.Sprintf("add a criterion to %s", r.ID))
			}
		case model.ReqDone:
			for _, c := range r.Criteria {
				if criterionSatisfied(c) {
					continue
				}
				stateUnmet(out, r.ID, c.ID,
					fmt.Sprintf("%s is %s; done requires every criterion passed or waived", c.ID, c.State),
					fmt.Sprintf("pass or waive %s, or set %s back to in_progress", c.ID, r.ID))
			}
		case model.ReqDropped:
			if strings.TrimSpace(r.StateReason) == "" {
				stateUnmet(out, r.ID, "state_reason", "dropped requires a state_reason",
					fmt.Sprintf("add state_reason to %s", r.ID))
			}
		}
		if r.Blocked && strings.TrimSpace(r.BlockedReason) == "" {
			stateUnmet(out, r.ID, "blocked_reason", "blocked requires a blocked_reason",
				fmt.Sprintf("add blocked_reason to %s", r.ID))
		}
		for _, c := range r.Criteria {
			checkCriterion(c, out)
		}
	}
}

// hasApprovedSpec resolves the derived reverse link: a spec names its
// requirements, so a requirement's linked specs are all specs that name it.
// "approved or later" means approved, implemented or verified: PRD section 7
// lists superseded last, but a retired contract cannot justify work under way,
// so it does not satisfy the gate (PM ruling 2026-11-30, found in GD-12's
// deviation 4).
func hasApprovedSpec(items output.Items, ref string) bool {
	for _, s := range items.Specs {
		if !contains(s.Requirements, ref) {
			continue
		}
		switch s.State {
		case model.SpecApproved, model.SpecImplemented, model.SpecVerified:
			return true
		}
	}
	return false
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func criterionSatisfied(c model.Criterion) bool {
	return c.State == model.CritPassed || c.State == model.CritWaived
}

// checkCriterion applies only the local evidence state gate: a passed or
// waived criterion with EMPTY evidence has no form at all. Any non-empty
// evidence is judged by CheckEvidence against the source at the revision, so
// this pass must not judge its form or duplicate that finding.
func checkCriterion(c model.Criterion, out *[]workspace.Finding) {
	if c.Evidence == "" && (c.State == model.CritPassed || c.State == model.CritWaived) {
		stateUnmet(out, c.ID, "evidence",
			fmt.Sprintf("%s requires evidence in quoted form", c.State),
			fmt.Sprintf("add evidence to %s as \"text\" -- path:line", c.ID))
	}
}

// evidenceFormOK is the A7 form: ^"(.+)" -- ([^:]+):([1-9][0-9]*)$. It shares
// the parser with the resolver so the form test and the evidence gate cannot
// drift apart; it still reads no file.
func evidenceFormOK(s string) bool {
	_, ok := ParseEvidence(s)
	return ok
}

func checkFeatures(items output.Items, out *[]workspace.Finding) {
	for _, f := range items.Features {
		switch f.State {
		case model.FeatShipped:
			for _, ref := range f.Requirements {
				if requirementState(items, ref) == model.ReqDone {
					continue
				}
				stateUnmet(out, f.ID, "requirements",
					fmt.Sprintf("shipped requires every linked requirement done; %s is not done", ref),
					fmt.Sprintf("set %s to done, or set %s back to in_progress", ref, f.ID))
			}
		case model.FeatCut:
			if strings.TrimSpace(f.StateReason) == "" {
				stateUnmet(out, f.ID, "state_reason", "cut requires a state_reason",
					fmt.Sprintf("add state_reason to %s", f.ID))
			}
		}
		if f.Blocked && strings.TrimSpace(f.BlockedReason) == "" {
			stateUnmet(out, f.ID, "blocked_reason", "blocked requires a blocked_reason",
				fmt.Sprintf("add blocked_reason to %s", f.ID))
		}
	}
}

// requirementState returns the state of the first matching requirement. It
// returns an empty state for a missing ref: resolution is GD-11's ref pass.
func requirementState(items output.Items, ref string) model.ReqState {
	for _, r := range items.Requirements {
		if r.ID == ref {
			return r.State
		}
	}
	return ""
}

func checkSpecs(items output.Items, out *[]workspace.Finding) {
	for _, s := range items.Specs {
		switch s.State {
		case model.SpecApproved:
			if len(s.Requirements) == 0 {
				stateUnmet(out, s.ID, "requirements", "approved requires at least one linked requirement",
					fmt.Sprintf("link an approved requirement in %s", s.ID))
				break
			}
			for _, ref := range s.Requirements {
				// A requirement that reached in_progress or done was approved
				// first. Requiring the exact state made an approved spec
				// invalidate the moment its requirement advanced, which
				// deadlocked the documented next -> set sequence: next said
				// "implement" while set refused in_progress (GD-50).
				switch requirementState(items, ref) {
				case model.ReqApproved, model.ReqInProgress, model.ReqDone:
					continue
				}
				stateUnmet(out, s.ID, "requirements",
					fmt.Sprintf("approved requires a linked requirement at approved or later; %s is %s", ref, requirementState(items, ref)),
					fmt.Sprintf("set %s to approved, or set %s back to draft", ref, s.ID))
			}
		case model.SpecVerified:
			for _, ref := range s.Requirements {
				for _, r := range items.Requirements {
					if r.ID != ref {
						continue
					}
					for _, c := range r.Criteria {
						if criterionSatisfied(c) {
							continue
						}
						stateUnmet(out, s.ID, c.ID,
							fmt.Sprintf("%s is %s; verified requires every linked criterion passed or waived", c.ID, c.State),
							fmt.Sprintf("pass or waive %s, or set %s back to implemented", c.ID, s.ID))
					}
				}
			}
		case model.SpecSuperseded:
			if s.SupersededBy == "" {
				stateUnmet(out, s.ID, "superseded_by", "superseded requires superseded_by",
					fmt.Sprintf("name the replacement in %s superseded_by", s.ID))
			}
		}
		if s.Blocked && strings.TrimSpace(s.BlockedReason) == "" {
			stateUnmet(out, s.ID, "blocked_reason", "blocked requires a blocked_reason",
				fmt.Sprintf("add blocked_reason to %s", s.ID))
		}
	}
}

func checkReviews(items output.Items, out *[]workspace.Finding) {
	for _, v := range items.Reviews {
		var field, message, fix string
		switch v.State {
		case model.RevApproved:
			if strings.TrimSpace(v.Decision) != "" {
				continue
			}
			field = "decision"
			message = "approved requires a decision"
			fix = fmt.Sprintf("record the decision on %s", v.ID)
		case model.RevRejected:
			if strings.TrimSpace(v.Reason) != "" {
				continue
			}
			field = "reason"
			message = "rejected requires a reason"
			fix = fmt.Sprintf("record the reason on %s", v.ID)
		case model.RevDeferred:
			if strings.TrimSpace(v.Revisit) != "" {
				continue
			}
			field = "revisit"
			message = "deferred requires a revisit"
			fix = fmt.Sprintf("record the revisit trigger on %s", v.ID)
		default:
			continue
		}
		addFinding(out, codeReviewGate, workspace.SevError, v.ID, field, message, fix)
	}
}

func checkDocuments(items output.Items, out *[]workspace.Finding) {
	for _, d := range items.Documents {
		if d.State != model.DocSuperseded || d.SupersededBy != "" {
			continue
		}
		stateUnmet(out, d.ID, "superseded_by", "superseded requires superseded_by",
			fmt.Sprintf("name the replacement in %s superseded_by", d.ID))
	}
}

// checkBlockedWork implements PRD section 8: while a pending review that
// requires user approval blocks an item, that item must not be in_progress or
// beyond. Retired states (dropped, cut, superseded) are not work under way.
func checkBlockedWork(items output.Items, out *[]workspace.Finding) {
	for _, v := range items.Reviews {
		if v.State != model.RevPending || !v.RequiresUserApproval {
			continue
		}
		for _, ref := range v.Blocks {
			state, ok := activeState(items, ref)
			if !ok {
				continue
			}
			addFinding(out, codeBlockedWork, workspace.SevError, ref, "state",
				fmt.Sprintf("%s is pending and requires approval; %s is %s", v.ID, ref, state),
				fmt.Sprintf("wait for %s, or set %s back to an earlier state", v.ID, ref))
		}
	}
}

func activeState(items output.Items, ref string) (string, bool) {
	for _, r := range items.Requirements {
		if r.ID == ref && (r.State == model.ReqInProgress || r.State == model.ReqDone) {
			return string(r.State), true
		}
	}
	for _, f := range items.Features {
		if f.ID == ref && (f.State == model.FeatInProgress || f.State == model.FeatShipped) {
			return string(f.State), true
		}
	}
	for _, s := range items.Specs {
		if s.ID == ref && (s.State == model.SpecImplemented || s.State == model.SpecVerified) {
			return string(s.State), true
		}
	}
	return "", false
}

// refRank fixes the item order independently of model.ParseID: a nested
// criterion belongs with its parent requirement's rank.
func refRank(ref string) (int, int) {
	id, err := model.ParseID(ref)
	if err != nil {
		return 5, 0
	}
	rank := 5
	switch id.Kind {
	case model.KindRequirement, model.KindCriterion:
		rank = 0
	case model.KindFeature:
		rank = 1
	case model.KindSpec:
		rank = 2
	case model.KindReview:
		rank = 3
	case model.KindDocument:
		rank = 4
	}
	return rank, id.N
}

func sortFindings(findings []workspace.Finding) []workspace.Finding {
	out := append([]workspace.Finding(nil), findings...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, ni := refRank(out[i].Ref)
		rj, nj := refRank(out[j].Ref)
		if ri != rj {
			return ri < rj
		}
		if ni != nj {
			return ni < nj
		}
		if out[i].Ref != out[j].Ref {
			return out[i].Ref < out[j].Ref
		}
		if out[i].Field != out[j].Field {
			return out[i].Field < out[j].Field
		}
		return out[i].Message < out[j].Message
	})
	return out
}
