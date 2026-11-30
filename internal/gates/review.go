package gates

import (
	"math"
	"sort"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// SortReviews returns a copy ordered the way the owner reads the queue:
// pending items first, then high/medium/low, then numeric id. It never mutates
// its argument. It performs no I/O.
func SortReviews(items []model.ReviewItem) []model.ReviewItem {
	out := append([]model.ReviewItem(nil), items...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		pa, pb := a.State == model.RevPending, b.State == model.RevPending
		if pa != pb {
			return pa
		}
		if ra, rb := a.Severity.Rank(), b.Severity.Rank(); ra != rb {
			return ra < rb
		}
		if na, nb := reviewNumber(a.ID), reviewNumber(b.ID); na != nb {
			return na < nb
		}
		return a.ID < b.ID
	})
	return out
}

// reviewNumber is the numeric part of a review id. An unparsable id sorts
// after every real one rather than jumping to the head of the queue.
func reviewNumber(id string) int {
	parsed, err := model.ParseID(id)
	if err != nil || parsed.Kind != model.KindReview {
		return math.MaxInt
	}
	return parsed.N
}

// PendingBlocks returns, for one ref, the ids of the pending approval reviews
// whose Blocks list names it. This is the reverse lookup behind the detail
// view's "blocked by" line. A pending review that does not require user
// approval does not block anything. The result is in SortReviews order, so it
// does not depend on the order of all.
func PendingBlocks(all []model.ReviewItem, ref string) []string {
	var out []string
	for _, v := range SortReviews(all) {
		if v.State != model.RevPending || !v.RequiresUserApproval {
			continue
		}
		if contains(v.Blocks, ref) {
			out = append(out, v.ID)
		}
	}
	return out
}
