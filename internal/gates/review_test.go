package gates

import (
	"reflect"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// ids extracts the ids of an ordered review slice.
func ids(items []model.ReviewItem) []string {
	out := make([]string, 0, len(items))
	for _, v := range items {
		out = append(out, v.ID)
	}
	return out
}

func TestSortReviews(t *testing.T) {
	// Deliberately out of order on all three keys: a high pending review sits
	// after a low pending one, and an approved review sits before both while
	// carrying the smallest numeric id.
	in := []model.ReviewItem{
		{ID: "REV2", State: model.RevApproved, Severity: model.SevHigh},
		{ID: "REV1", State: model.RevPending, Severity: model.SevLow},
		{ID: "REV3", State: model.RevPending, Severity: model.SevHigh},
		{ID: "REV4", State: model.RevPending, Severity: model.SevMedium},
		{ID: "REV5", State: model.RevDeferred, Severity: model.SevHigh},
	}
	want := []string{"REV3", "REV4", "REV1", "REV2", "REV5"}
	got := SortReviews(in)
	if !reflect.DeepEqual(ids(got), want) {
		t.Errorf("SortReviews ids = %v, want %v", ids(got), want)
	}
	// It returns a copy: neither the slice header order nor its contents move.
	if !reflect.DeepEqual(ids(in), []string{"REV2", "REV1", "REV3", "REV4", "REV5"}) {
		t.Errorf("SortReviews mutated its input: %v", ids(in))
	}
	in[0].Severity = model.SevLow
	if got[0].Severity != model.SevHigh || ids(got)[0] != "REV3" {
		t.Error("SortReviews result aliases the input slice")
	}
}

func TestSortReviewsNumericIDs(t *testing.T) {
	// Numeric, not lexical: REV10 follows REV9 even though "REV10" < "REV9".
	in := []model.ReviewItem{
		{ID: "REV10", State: model.RevPending, Severity: model.SevHigh},
		{ID: "REV9", State: model.RevPending, Severity: model.SevHigh},
		{ID: "REV2", State: model.RevPending, Severity: model.SevHigh},
	}
	if got := ids(SortReviews(in)); !reflect.DeepEqual(got, []string{"REV2", "REV9", "REV10"}) {
		t.Errorf("SortReviews numeric ids = %v, want REV2, REV9, REV10", got)
	}
}

func TestPendingBlocks(t *testing.T) {
	all := []model.ReviewItem{
		{ID: "REV1", State: model.RevPending, RequiresUserApproval: true, Blocks: []string{"R14"}},
		{ID: "REV2", State: model.RevApproved, RequiresUserApproval: true, Blocks: []string{"R20"}},
		{ID: "REV3", State: model.RevPending, RequiresUserApproval: true, Blocks: []string{"R20", "R21"}},
		{ID: "REV4", State: model.RevPending, RequiresUserApproval: false, Blocks: []string{"R20"}},
		{ID: "REV5", State: model.RevDeferred, RequiresUserApproval: true, Blocks: []string{"R20"}},
	}
	cases := []struct {
		ref  string
		want []string
	}{
		{"R20", []string{"REV3"}},
		{"R21", []string{"REV3"}},
		{"R14", []string{"REV1"}},
		{"R99", nil},
	}
	for _, tc := range cases {
		t.Run(tc.ref, func(t *testing.T) {
			got := PendingBlocks(all, tc.ref)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("PendingBlocks(%q) = %v, want %v", tc.ref, got, tc.want)
			}
		})
	}
}

// TestPendingBlocksIgnoresNonApproval pins the negative case behind the
// blocked-by line: a pending review that does not require user approval does
// not block the work it names, even though it is still pending.
func TestPendingBlocksIgnoresNonApproval(t *testing.T) {
	all := []model.ReviewItem{
		{ID: "REV7", State: model.RevPending, RequiresUserApproval: false, Blocks: []string{"R20"}},
	}
	if got := PendingBlocks(all, "R20"); len(got) != 0 {
		t.Errorf("PendingBlocks = %v, want no blockers for a pending review without approval", got)
	}
	// Order of all must not change the answer.
	reversed := []model.ReviewItem{
		{ID: "REV9", State: model.RevPending, RequiresUserApproval: true, Blocks: []string{"R20"}},
		{ID: "REV8", State: model.RevPending, RequiresUserApproval: true, Blocks: []string{"R20"}},
	}
	forward := []model.ReviewItem{reversed[1], reversed[0]}
	want := []string{"REV8", "REV9"}
	if got := PendingBlocks(reversed, "R20"); !reflect.DeepEqual(got, want) {
		t.Errorf("PendingBlocks(reversed) = %v, want %v", got, want)
	}
	if got := PendingBlocks(forward, "R20"); !reflect.DeepEqual(got, want) {
		t.Errorf("PendingBlocks(forward) = %v, want %v", got, want)
	}
}
