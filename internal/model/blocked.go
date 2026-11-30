package model

import "strings"

// GatedItem is the strict part of a requirement, feature or spec that the
// blocked flag and the approval gate both consult. It is a pure value: no I/O,
// no state, and no assumption about where the item was loaded from. The blocked
// flag's reason rule is enforced by internal/gates; this projection exists so
// that every gate sees the same three kinds in the same order.
type GatedItem struct {
	Kind          Kind
	Ref           string
	State         string
	Approval      string // review id named by `approval:`, empty when absent
	Blocked       bool
	BlockedReason string
}

// HasBlockedReason reports whether a blocked item carries the reason A7
// requires. An item that is not blocked satisfies the rule trivially.
func (g GatedItem) HasBlockedReason() bool {
	return !g.Blocked || strings.TrimSpace(g.BlockedReason) != ""
}

// GatedItem projects the fields the gates share out of a requirement.
func (r Requirement) GatedItem() GatedItem {
	return GatedItem{
		Kind: KindRequirement, Ref: r.ID, State: string(r.State), Approval: r.Approval,
		Blocked: r.Blocked, BlockedReason: r.BlockedReason,
	}
}

// GatedItem projects the fields the gates share out of a feature.
func (f Feature) GatedItem() GatedItem {
	return GatedItem{
		Kind: KindFeature, Ref: f.ID, State: string(f.State), Approval: f.Approval,
		Blocked: f.Blocked, BlockedReason: f.BlockedReason,
	}
}

// GatedItem projects the fields the gates share out of a spec.
func (s Spec) GatedItem() GatedItem {
	return GatedItem{
		Kind: KindSpec, Ref: s.ID, State: string(s.State), Approval: s.Approval,
		Blocked: s.Blocked, BlockedReason: s.BlockedReason,
	}
}
