package workspace

import (
	"fmt"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// CriterionChange is one criterion whose stored proof differs between two
// revisions of the same requirement.
type CriterionChange struct {
	Requirement string
	Criterion   string
	Field       string // "text", "state" or "evidence"
	Before      string
	After       string
	// PassedBefore and PassedAfter say what the criterion's state was on each
	// side of the diff. DiffFindings needs them: a text or evidence edit on a
	// criterion that is still passed is the tampering A7 flags, and the field
	// value alone cannot tell. (An earlier draft smuggled this in as a "state"
	// entry with equal Before and After; that made the data lie about a change.)
	PassedBefore bool
	PassedAfter  bool
}

// fieldRank fixes the print order of the three proof fields. It is also used
// to pick the field named by a finding when more than one field changed.
func fieldRank(field string) int {
	switch field {
	case "text":
		return 0
	case "state":
		return 1
	case "evidence":
		return 2
	}
	return 3
}

// criterionKey is (requirement number, criterion number, id). Numbers come
// from model.ParseID so R14.2 sorts before R14.10; an unparsable id sorts by
// its text after the parsable ones.
func criterionKey(requirement, criterion string) (int, int, string) {
	rn := 1 << 30
	if id, err := model.ParseID(requirement); err == nil {
		rn = id.N
	}
	cn := 1 << 30
	if id, err := model.ParseID(criterion); err == nil {
		cn = id.M
		if cn == 0 {
			cn = id.N
		}
	}
	return rn, cn, criterion
}

// DiffCriteria compares the same requirement's criteria in before and after
// and returns every change in a fixed order (requirement, then numeric
// criterion, then text/state/evidence).
//
// A criterion added in after is not a change. A criterion removed in after is
// reported as a text change with an empty After (the removal is the edit);
// when the removed criterion was passed, a state entry with equal Before and
// After is added so DiffFindings can apply the same rule as for a live
// criterion. For the same reason a state entry with equal Before and After is
// added when text or evidence changed on a criterion that is still passed.
// These entries carry no new information but make the pure data sufficient
// for DiffFindings: an unchanged requirement yields no entries at all.
func DiffCriteria(before, after model.Requirement) []CriterionChange {
	reqID := after.ID
	if reqID == "" {
		reqID = before.ID
	}
	beforeByID := make(map[string]model.Criterion, len(before.Criteria))
	for _, c := range before.Criteria {
		beforeByID[c.ID] = c
	}
	afterByID := make(map[string]model.Criterion, len(after.Criteria))
	for _, c := range after.Criteria {
		afterByID[c.ID] = c
	}

	ids := make([]string, 0, len(beforeByID)+len(afterByID))
	seen := make(map[string]bool, len(beforeByID)+len(afterByID))
	for id := range beforeByID {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for id := range afterByID {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	var out []CriterionChange
	add := func(criterion, field, was, now string, passedBefore, passedAfter bool) {
		out = append(out, CriterionChange{
			Requirement: reqID, Criterion: criterion, Field: field, Before: was, After: now,
			PassedBefore: passedBefore, PassedAfter: passedAfter,
		})
	}
	for _, id := range ids {
		b, hadBefore := beforeByID[id]
		a, hadAfter := afterByID[id]
		if !hadBefore {
			continue // a new criterion is not an edit to an existing proof
		}
		if !hadAfter {
			add(id, "text", b.Text, "", b.State == model.CritPassed, false)
			continue
		}
		passedBefore := b.State == model.CritPassed
		passedAfter := a.State == model.CritPassed
		if b.Text != a.Text {
			add(id, "text", b.Text, a.Text, passedBefore, passedAfter)
		}
		if b.State != a.State {
			add(id, "state", string(b.State), string(a.State), passedBefore, passedAfter)
		}
		if b.Evidence != a.Evidence {
			add(id, "evidence", b.Evidence, a.Evidence, passedBefore, passedAfter)
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := out[i], out[j]
		rn, cn, ci := criterionKey(ri.Requirement, ri.Criterion)
		rn2, cn2, cj := criterionKey(rj.Requirement, rj.Criterion)
		if rn != rn2 {
			return rn < rn2
		}
		if cn != cn2 {
			return cn < cn2
		}
		if ci != cj {
			return ci < cj
		}
		if fieldRank(ri.Field) != fieldRank(rj.Field) {
			return fieldRank(ri.Field) < fieldRank(rj.Field)
		}
		if ri.Before != rj.Before {
			return ri.Before < rj.Before
		}
		return ri.After < rj.After
	})
	return out
}

// DiffFindings turns the changes into findings. A criterion that moved to
// passed (or whose text or evidence changed while it stayed passed) is
// criterion_edited_to_pass, severity ERROR (A7: this code is an error, only
// under --diff). One finding per criterion, naming the field.
func DiffFindings(changes []CriterionChange) []Finding {
	type group struct {
		requirement  string
		criterion    string
		fields       []string
		passedBefore bool
		passedAfter  bool
		removed      bool
		primary      CriterionChange
	}
	order := make([]*group, 0, len(changes))
	byCriterion := make(map[string]*group, len(changes))
	for _, ch := range changes {
		key := ch.Requirement + "\x00" + ch.Criterion
		g := byCriterion[key]
		if g == nil {
			g = &group{requirement: ch.Requirement, criterion: ch.Criterion}
			byCriterion[key] = g
			order = append(order, g)
		}
		g.passedBefore = g.passedBefore || ch.PassedBefore
		g.passedAfter = g.passedAfter || ch.PassedAfter
		if ch.Field == "text" && ch.After == "" {
			g.removed = true
		}
		g.fields = append(g.fields, ch.Field)
		if fieldRank(ch.Field) < fieldRank(g.primary.Field) || g.primary.Field == "" {
			g.primary = ch
		}
	}

	var out []Finding
	for _, g := range order {
		// A7 flags a criterion whose stored PROOF was edited so it reads as
		// passed: any edit to a criterion that is passed after the diff (moved
		// to passed, or text/evidence rewritten while passed), and the removal of
		// a criterion that was passed before. An edit to a criterion that is not
		// passed proves nothing yet and is the normal way work progresses.
		if !(g.passedAfter || (g.removed && g.passedBefore)) {
			continue
		}
		fields := make([]string, 0, len(g.fields))
		seen := make(map[string]bool, len(g.fields))
		for _, f := range g.fields {
			if !seen[f] {
				seen[f] = true
				fields = append(fields, f)
			}
		}
		sort.SliceStable(fields, func(i, j int) bool { return fieldRank(fields[i]) < fieldRank(fields[j]) })

		var message string
		switch {
		case g.primary.Field == "state":
			message = fmt.Sprintf("criterion %s state changed from %s to %s", g.criterion, g.primary.Before, g.primary.After)
		case g.removed:
			message = fmt.Sprintf("criterion %s was removed while its proof was %q, which was passed", g.criterion, g.primary.Before)
		default:
			message = fmt.Sprintf("criterion %s %s changed from %q to %q", g.criterion, g.primary.Field, g.primary.Before, g.primary.After)
		}
		out = append(out, Finding{
			Code:     "criterion_edited_to_pass",
			Severity: SevError,
			Ref:      g.criterion,
			File:     "", // the command layer knows the file; this package is pure
			Field:    strings.Join(fields, ","),
			Message:  message,
			Fix:      "restore the previous proof or add a new criterion for the new claim",
		})
	}
	return out
}
