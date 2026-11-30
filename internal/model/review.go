package model

import "strings"

// Description returns one line naming what a review item of this type is
// about. The six values are the PRD section 8 type list; any other value has
// no description.
func (t ReviewType) Description() string {
	switch t {
	case RevQuestion:
		return "A question that needs a person to answer."
	case RevAssumption:
		return "An assumption that needs to be confirmed."
	case RevDecision:
		return "A decision that needs a person to choose."
	case RevScopeChange:
		return "A change to the agreed scope."
	case RevConflict:
		return "A conflict between requirements or contracts."
	case RevRisk:
		return "A risk that needs a judgement call."
	}
	return ""
}

// Rank orders severities high, medium, low. An unrecognised severity ranks
// after low so it never displaces a known one at the head of the queue.
func (s Severity) Rank() int {
	switch s {
	case SevHigh:
		return 0
	case SevMedium:
		return 1
	case SevLow:
		return 2
	}
	return 3
}

// ExitCondition reports what the item's state still needs, in the words of
// PRD section 8: approved needs a decision, rejected a reason, deferred a
// revisit, pending nothing. It returns "" when the condition is met (a
// whitespace-only value does not count) or the state needs nothing.
func (r ReviewItem) ExitCondition() string {
	switch r.State {
	case RevApproved:
		if strings.TrimSpace(r.Decision) == "" {
			return "a decision"
		}
	case RevRejected:
		if strings.TrimSpace(r.Reason) == "" {
			return "a reason"
		}
	case RevDeferred:
		if strings.TrimSpace(r.Revisit) == "" {
			return "a revisit"
		}
	}
	return ""
}

// BlocksWork reports whether this item, in its current state, holds back the
// work it names: only a pending item that requires user approval does.
func (r ReviewItem) BlocksWork() bool {
	return r.State == RevPending && r.RequiresUserApproval
}
