package gates

import (
	"fmt"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// Gate is one configured gated transition. Name is the exact config spelling
// (or "strict" when expanded); Kind and State are what an item is matched on.
type Gate struct {
	Name  string
	Kind  model.Kind
	State string
}

// strictGates is the preset written by `init --gates strict` (GD-19). PRD
// section 8 names a spec entering approved and a feature entering in_progress
// as the examples of transitions that may need a review behind them.
var strictGates = []Gate{
	{Name: "spec-approved", Kind: model.KindSpec, State: string(model.SpecApproved)},
	{Name: "feature-in_progress", Kind: model.KindFeature, State: string(model.FeatInProgress)},
}

// ParseGates turns cfg.ApprovalGates into transitions, in config order with
// duplicates removed. An unknown name is kept with an empty Kind so CheckApproval
// can report it: silently dropping it would quietly disable a gate the owner
// asked for. An empty name is ignored; an absent list means no gates (the light
// workflow of PRD section 8).
func ParseGates(names []string) []Gate {
	var out []Gate
	seen := make(map[[2]string]bool)
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if name == "strict" {
			for _, g := range strictGates {
				addGate(&out, seen, g)
			}
			continue
		}
		g, ok := parseGateName(name)
		if !ok {
			out = append(out, Gate{Name: name})
			continue
		}
		addGate(&out, seen, g)
	}
	return out
}

func addGate(out *[]Gate, seen map[[2]string]bool, g Gate) {
	key := [2]string{string(g.Kind), g.State}
	if seen[key] {
		return
	}
	seen[key] = true
	*out = append(*out, g)
}

// parseGateName accepts "<kind>-<state>", with a long or single-letter kind,
// for example spec-approved, feature-in_progress, S-approved or F-in_progress.
// The state must be a valid state of that kind; a typo is not a gate.
func parseGateName(name string) (Gate, bool) {
	i := strings.IndexByte(name, '-')
	if i <= 0 || i == len(name)-1 {
		return Gate{}, false
	}
	var kind model.Kind
	switch strings.ToLower(name[:i]) {
	case "requirement", "r":
		kind = model.KindRequirement
	case "feature", "f":
		kind = model.KindFeature
	case "spec", "s":
		kind = model.KindSpec
	default:
		return Gate{}, false
	}
	state := name[i+1:]
	switch kind {
	case model.KindRequirement:
		if !model.ReqState(state).Valid() {
			return Gate{}, false
		}
	case model.KindFeature:
		if !model.FeatureState(state).Valid() {
			return Gate{}, false
		}
	case model.KindSpec:
		if !model.SpecState(state).Valid() {
			return Gate{}, false
		}
	}
	return Gate{Name: name, Kind: kind, State: state}, true
}

// CheckApproval applies A7's approval_gate_unmet row: an item in a configured
// gated state needs an APPROVED review behind it. The item's `approval:` field
// is authoritative; a review that merely names the item in `blocks` or
// `related` does not approve it. A pending review behind an `approval:` ref is
// not enough, and a pending approval review in `blocks` is still reported as
// blocked_work by Check: the two rules are independent and may both fire.
//
// Unknown gate names are reported as errors so a config typo cannot turn a
// configured gate off. Findings carry no file path: the loader carries values,
// and the command layer owns the file-to-item mapping.
func CheckApproval(items output.Items, cfg model.Config) []workspace.Finding {
	gates := ParseGates(cfg.ApprovalGates)
	if len(gates) == 0 {
		return nil
	}
	var out []workspace.Finding
	for _, g := range gates {
		if g.Kind == "" {
			addFinding(&out, "approval_gate_unmet", workspace.SevError, g.Name, "approval_gates",
				fmt.Sprintf("approval gate %q names no known transition", g.Name),
				"name a transition such as spec-approved, or use strict in .david/config.yaml")
		}
	}

	states := make(map[string]string, len(items.Reviews))
	for _, v := range items.Reviews {
		states[v.ID] = string(v.State)
	}
	var gated []model.GatedItem
	for _, r := range items.Requirements {
		gated = append(gated, r.GatedItem())
	}
	for _, f := range items.Features {
		gated = append(gated, f.GatedItem())
	}
	for _, s := range items.Specs {
		gated = append(gated, s.GatedItem())
	}
	for _, item := range gated {
		if !isGated(item, gates) {
			continue
		}
		if item.Approval == "" {
			approvalUnmet(&out, item, "approval is empty",
				fmt.Sprintf("add approval to %s naming an approved review", item.Ref))
			continue
		}
		state, ok := states[item.Approval]
		if !ok {
			approvalUnmet(&out, item, fmt.Sprintf("no review %s", item.Approval),
				fmt.Sprintf("add %s as an approved review, or name an approved review in %s approval", item.Approval, item.Ref))
			continue
		}
		if state == string(model.RevApproved) {
			continue
		}
		approvalUnmet(&out, item, fmt.Sprintf("%s is %s", item.Approval, state),
			fmt.Sprintf("set %s to approved with a decision, or name an approved review in %s approval", item.Approval, item.Ref))
	}
	return sortGateFindings(out)
}

func approvalUnmet(out *[]workspace.Finding, item model.GatedItem, detail, fix string) {
	addFinding(out, "approval_gate_unmet", workspace.SevError, item.Ref, "approval",
		fmt.Sprintf("state %s requires an approved review behind it; %s", item.State, detail), fix)
}

func isGated(item model.GatedItem, gates []Gate) bool {
	for _, g := range gates {
		if g.Kind == item.Kind && g.State == item.State {
			return true
		}
	}
	return false
}

func sortGateFindings(findings []workspace.Finding) []workspace.Finding {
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
