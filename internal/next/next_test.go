package next

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

func criterion(id string, state model.CriterionState) model.Criterion {
	return model.Criterion{ID: id, State: state}
}

func req(id, title, priority, state, phase string, features, needs []string, criteria ...model.Criterion) model.Requirement {
	return model.Requirement{
		ID: id, Title: title, Priority: model.Priority(priority),
		State: model.ReqState(state), Phase: phase,
		Features: features, Needs: needs, Criteria: criteria,
	}
}

func review(id, severity, state string, approval bool, blocks ...string) model.ReviewItem {
	return model.ReviewItem{
		ID: id, Title: "Scope change", Type: model.RevScopeChange,
		Severity: model.Severity(severity), State: model.ReviewState(state),
		RequiresUserApproval: approval, Blocks: blocks,
	}
}

// base is the PRD's example workspace: R14 is must, approved and linked to the
// approved S4, and F3 (its feature) is shipped. Nothing is held by a review.
func base() Input {
	return Input{
		Requirements: []model.Requirement{
			req("R14", "Reconnect on feed drop", "must", "approved", "v0.1", []string{"F3"}, nil),
			req("R20", "Audit trail", "should", "approved", "v0.1", nil, nil),
			req("R21", "Later idea", "could", "draft", "v0.2", nil, nil),
		},
		Features: []model.Feature{{ID: "F3", Title: "Feed reconnect", State: model.FeatShipped}},
		Specs: []model.Spec{{
			ID: "S4", Title: "Reconnect contract", State: model.SpecApproved,
			Requirements: []string{"R14"},
		}},
		Paths: []string{
			".david/config.yaml",
			"docs/features/F3-feed-reconnect.md",
			"docs/reviews/REV3-scope-change.md",
			"docs/requirements/R14-reconnect-on-feed-drop.yaml",
			"docs/requirements/R20-audit-trail.yaml",
			"docs/requirements/R21-later-idea.yaml",
			"docs/specs/S4-reconnect-contract.md",
		},
		DocsRoot: "docs",
	}
}

func decide(t *testing.T, in Input, opt Options) []Result {
	t.Helper()
	if opt.Limit == 0 {
		opt.Limit = 1
	}
	got, err := Decide(in, opt)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	return got
}

// TestRuleOrder pins priority before id, and the situation order for one item.
func TestRuleOrder(t *testing.T) {
	t.Run("priority beats numeric id", func(t *testing.T) {
		in := base()
		in.Requirements = []model.Requirement{
			req("R14", "Should first numerically", "should", "draft", "v0.1", nil, nil),
			req("R20", "Must higher id", "must", "draft", "v0.1", nil, nil),
		}
		in.Specs = nil
		got := decide(t, in, Options{})
		if got[0].Action != ActionDefine || !strings.Contains(got[0].Item, "R20") {
			t.Fatalf("want the must R20 first, got %+v", got[0])
		}
	})
	t.Run("lowest numeric id breaks equal priority", func(t *testing.T) {
		in := base()
		for i := range in.Requirements {
			in.Requirements[i].Priority = model.PriorityMust
			in.Requirements[i].State = model.ReqDraft
		}
		in.Specs = nil
		got := decide(t, in, Options{})
		if !strings.Contains(got[0].Item, "R14") {
			t.Fatalf("want R14 before R20 and R21, got %+v", got[0])
		}
	})
	t.Run("verify precedes close in the table", func(t *testing.T) {
		in := base()
		in.Requirements = []model.Requirement{req("R14", "Mixed", "must", "in_progress", "v0.1", nil, nil,
			criterion("R14.1", model.CritPassed), criterion("R14.2", model.CritNotRun))}
		got := decide(t, in, Options{})
		if got[0].Action != ActionVerify {
			t.Fatalf("want verify, got %q", got[0].Action)
		}
	})
	t.Run("phase filters requirements", func(t *testing.T) {
		in := base()
		got := decide(t, in, Options{Phase: "v0.2"})
		if got[0].Action != ActionDefine || !strings.Contains(got[0].Item, "R21") {
			t.Fatalf("want the v0.2 draft, got %+v", got[0])
		}
	})
	t.Run("limit orders several actions", func(t *testing.T) {
		got := decide(t, base(), Options{Limit: 3})
		if len(got) != 3 || !strings.Contains(got[0].Item, "R14") || !strings.Contains(got[1].Item, "R20") || !strings.Contains(got[2].Item, "R21") {
			t.Fatalf("want R14, R20, R21 in that order, got %+v", got)
		}
	})
}

// TestReviewSuppression pins rule 1: a pending approval review holding the
// top candidate forces user_review and the held item is never offered.
func TestReviewSuppression(t *testing.T) {
	t.Run("pending approval review holds the top candidate", func(t *testing.T) {
		in := base()
		in.Reviews = []model.ReviewItem{review("REV3", "high", "pending", true, "R14")}
		got := decide(t, in, Options{Limit: 3})
		if len(got) == 0 || got[0].Action != ActionUserReview {
			t.Fatalf("want user_review first, got %+v", got)
		}
		if !got[0].RequiresApproval || !strings.Contains(got[0].Item, "REV3") || !strings.Contains(got[0].Why, "blocks R14") {
			t.Fatalf("user_review fields = %+v", got[0])
		}
		for _, r := range got {
			if strings.Contains(r.Item, "R14") && !strings.Contains(r.Item, "blocks R14") {
				t.Fatalf("held R14 was offered: %+v", r)
			}
		}
		if len(got) < 2 || !strings.Contains(got[1].Item, "R20") {
			t.Fatalf("want the next eligible item after the review, got %+v", got)
		}
		if !strings.Contains(strings.Join(got[0].Blocked, " "), "R14 (held by REV3, pending, high)") {
			t.Fatalf("blocked list = %q", got[0].Blocked)
		}
	})
	for _, tc := range []struct {
		name     string
		state    string
		approval bool
	}{
		{name: "approved review does not hold", state: "approved", approval: true},
		{name: "pending review without approval does not hold", state: "pending", approval: false},
		{name: "deferred review does not hold", state: "deferred", approval: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base()
			in.Reviews = []model.ReviewItem{review("REV3", "high", tc.state, tc.approval, "R14")}
			got := decide(t, in, Options{})
			if got[0].Action != ActionImplement || got[0].RequiresApproval {
				t.Fatalf("want implement without approval, got %+v", got[0])
			}
		})
	}
}

// TestIneligible pins blocked flags and unmet needs, including a blocked must
// item that must not hide a lower-priority eligible one.
func TestIneligible(t *testing.T) {
	t.Run("blocked must item is skipped", func(t *testing.T) {
		in := base()
		in.Requirements[0].Blocked = true
		in.Requirements[0].BlockedReason = "waiting on vendor"
		got := decide(t, in, Options{})
		if !strings.Contains(got[0].Item, "R20") {
			t.Fatalf("want R20 after the blocked must item, got %+v", got[0])
		}
		if !strings.Contains(strings.Join(got[0].Blocked, " "), "R14 (blocked: waiting on vendor)") {
			t.Fatalf("blocked list = %q", got[0].Blocked)
		}
	})
	t.Run("unmet needs are skipped", func(t *testing.T) {
		in := base()
		in.Requirements[0].Needs = []string{"R99"}
		got := decide(t, in, Options{})
		if !strings.Contains(got[0].Item, "R20") {
			t.Fatalf("want R20 after unmet needs, got %+v", got[0])
		}
		if !strings.Contains(strings.Join(got[0].Blocked, " "), "R14 (needs R99 is missing)") {
			t.Fatalf("blocked list = %q", got[0].Blocked)
		}
	})
	t.Run("nothing eligible is blocked, not done", func(t *testing.T) {
		in := base()
		in.Requirements = []model.Requirement{{
			ID: "R14", Title: "Held", State: model.ReqDraft, Priority: model.PriorityMust,
			Blocked: true, BlockedReason: "no owner",
		}}
		in.Specs = nil
		got := decide(t, in, Options{})
		if got[0].Action != ActionBlocked || got[0].Steps != stepBlocked || len(got[0].Blocked) == 0 {
			t.Fatalf("want blocked advice, got %+v", got[0])
		}
	})
	t.Run("empty workspace is done", func(t *testing.T) {
		got := decide(t, Input{}, Options{})
		if got[0].Action != ActionDone || got[0].Steps != stepDone || got[0].Item != "-" {
			t.Fatalf("want done advice, got %+v", got[0])
		}
	})
}

// TestStepTexts pins every fixed text of the A8 table verbatim for the PRD's
// example ids.
func TestStepTexts(t *testing.T) {
	cases := []struct {
		action string
		in     Input
		want   string
	}{
		{action: ActionUserReview, in: func() Input {
			in := base()
			in.Reviews = []model.ReviewItem{review("REV3", "high", "pending", true, "R14")}
			return in
		}(), want: stepReviewTemplate},
		{action: ActionDefine, in: func() Input {
			in := base()
			in.Requirements[0].State = model.ReqDraft
			return in
		}(), want: strings.Replace(strings.Replace(stepDefineTemplate, "<file>", "docs/requirements/R14-reconnect-on-feed-drop.yaml", 1), "R14", "R14", 1)},
		{action: ActionSpecify, in: func() Input {
			in := base()
			in.Specs = nil
			return in
		}(), want: strings.Replace(strings.Replace(stepSpecifyTemplate, "<file>", "docs/requirements/R14-reconnect-on-feed-drop.yaml", 1), "S4", "S4", 1)},
		{action: ActionImplement, in: base(), want: stepImplementTemplate},
		{action: ActionVerify, in: func() Input {
			in := base()
			in.Requirements[0].State = model.ReqInProgress
			in.Requirements[0].Criteria = []model.Criterion{criterion("R14.1", model.CritNotRun)}
			return in
		}(), want: stepVerify},
		{action: ActionClose, in: func() Input {
			in := base()
			in.Requirements[0].State = model.ReqInProgress
			in.Requirements[0].Criteria = []model.Criterion{criterion("R14.1", model.CritPassed)}
			return in
		}(), want: stepCloseTemplate},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			got := decide(t, tc.in, Options{})
			if got[0].Action != tc.action {
				t.Fatalf("action = %q, want %q", got[0].Action, tc.action)
			}
			if got[0].Steps != tc.want {
				t.Fatalf("steps:\n got %q\nwant %q", got[0].Steps, tc.want)
			}
		})
	}
}

// flatWorkspace is a workspace with one draft requirement, a statement, a
// rationale and one criterion, but no features and no specs at all.
func flatWorkspace() Input {
	in := base()
	in.Features = nil
	in.Specs = nil
	in.Reviews = nil
	in.Requirements = []model.Requirement{
		req("R14", "Reconnect on feed drop", "must", "draft", "v0.1", nil, nil,
			criterion("R14.1", model.CritNotRun)),
	}
	in.Paths = []string{
		".david/config.yaml",
		"docs/requirements/R14-reconnect-on-feed-drop.yaml",
	}
	return in
}

// TestDefineReadinessConditional pins the A8 draft rule in both workspace
// shapes. With no features the rule asks for statement, rationale and one
// criterion; with any feature it keeps today's text byte-for-byte.
func TestDefineReadinessConditional(t *testing.T) {
	const flatWhy = "a statement, rationale and criterion are needed"
	const linkedWhy = "a statement, rationale, criterion and feature link are needed"
	const flatStep = "Write the statement, rationale and one criterion in docs/requirements/R14-*.yaml; run david validate docs/requirements/R14-reconnect-on-feed-drop.yaml."
	const linkedStep = "Write the statement, rationale, one criterion and a feature link in docs/requirements/R14-*.yaml; run david validate docs/requirements/R14-reconnect-on-feed-drop.yaml."

	linked := base()
	linked.Specs = nil
	linked.Requirements[0].State = model.ReqDraft
	for _, tc := range []struct {
		name   string
		in     Input
		why    string
		step   string
		forbid string
	}{
		{name: "no features", in: flatWorkspace(), why: flatWhy, step: flatStep, forbid: "feature link"},
		{name: "with features", in: linked, why: linkedWhy, step: linkedStep},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := decide(t, tc.in, Options{})
			if got[0].Action != ActionDefine {
				t.Fatalf("action = %q, want define", got[0].Action)
			}
			if !strings.Contains(got[0].Why, tc.why) {
				t.Errorf("why = %q, want it to contain %q", got[0].Why, tc.why)
			}
			if tc.forbid != "" && strings.Contains(got[0].Why, tc.forbid) {
				t.Errorf("why = %q, must not contain %q", got[0].Why, tc.forbid)
			}
			if got[0].Steps != tc.step {
				t.Errorf("steps:\n got %q\nwant %q", got[0].Steps, tc.step)
			}
		})
	}
}

// TestDeterministic permutes every input slice and requires the same advice.
func TestDeterministic(t *testing.T) {
	in := base()
	in.Reviews = []model.ReviewItem{review("REV3", "high", "pending", true, "R14")}
	want := decide(t, in, Options{Limit: 3})
	reverse := func(in Input) Input {
		out := in
		out.Requirements = append([]model.Requirement{}, in.Requirements...)
		out.Features = append([]model.Feature{}, in.Features...)
		out.Specs = append([]model.Spec{}, in.Specs...)
		out.Reviews = append([]model.ReviewItem{}, in.Reviews...)
		out.Paths = append([]string{}, in.Paths...)
		for i, j := 0, len(out.Requirements)-1; i < j; i, j = i+1, j-1 {
			out.Requirements[i], out.Requirements[j] = out.Requirements[j], out.Requirements[i]
		}
		for i, j := 0, len(out.Specs)-1; i < j; i, j = i+1, j-1 {
			out.Specs[i], out.Specs[j] = out.Specs[j], out.Specs[i]
		}
		for i, j := 0, len(out.Reviews)-1; i < j; i, j = i+1, j-1 {
			out.Reviews[i], out.Reviews[j] = out.Reviews[j], out.Reviews[i]
		}
		for i, j := 0, len(out.Paths)-1; i < j; i, j = i+1, j-1 {
			out.Paths[i], out.Paths[j] = out.Paths[j], out.Paths[i]
		}
		return out
	}
	if got := decide(t, reverse(in), Options{Limit: 3}); !reflect.DeepEqual(got, want) {
		t.Fatalf("reversed input changed advice:\n got %+v\nwant %+v", got, want)
	}
}

func TestInvalidLimit(t *testing.T) {
	for _, limit := range []int{-1, 0, 101} {
		if _, err := Decide(base(), Options{Limit: limit}); err == nil {
			t.Errorf("limit %d: want an error", limit)
		}
	}
}

func TestJSONEnvelope(t *testing.T) {
	got := decide(t, base(), Options{})
	b, err := JSON(got, 1)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Schema           int      `json:"schema"`
		Command          string   `json:"command"`
		OK               bool     `json:"ok"`
		Count            int      `json:"count"`
		Action           string   `json:"action"`
		Item             string   `json:"item"`
		Why              string   `json:"why"`
		Read             []string `json:"read"`
		Steps            string   `json:"steps"`
		RequiresApproval bool     `json:"requires_approval"`
		Blocked          []string `json:"blocked"`
		Actions          []struct {
			Action string `json:"action"`
			Steps  string `json:"steps"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("not one JSON object: %v (%s)", err, b)
	}
	if env.Schema != 1 || env.Command != "next" || !env.OK || env.Count != 1 || env.Action != ActionImplement ||
		env.Item == "" || env.Why == "" || len(env.Read) == 0 || env.Steps != stepImplementTemplate ||
		env.RequiresApproval || len(env.Blocked) != 0 || len(env.Actions) != 1 || env.Actions[0].Action != ActionImplement {
		t.Fatalf("envelope = %+v (%s)", env, b)
	}
}

// goldenCase drives the byte-for-byte text and JSON comparisons.
type goldenCase struct {
	name string
	in   Input
	opt  Options
}

func goldenCases() []goldenCase {
	reviewed := base()
	reviewed.Reviews = []model.ReviewItem{review("REV3", "high", "pending", true, "R14")}
	blocked := base()
	blocked.Requirements[0].Blocked = true
	blocked.Requirements[0].BlockedReason = "waiting on vendor"
	blocked.Requirements[1].Blocked = true
	blocked.Requirements[1].BlockedReason = "awaiting scope decision"
	blocked.Requirements[2].Needs = []string{"R99"}
	blocked.Specs = nil
	done := base()
	done.Requirements = []model.Requirement{{ID: "R14", Title: "Finished", State: model.ReqDone, Priority: model.PriorityMust}}
	done.Specs = nil
	verify := base()
	verify.Requirements[0].State = model.ReqInProgress
	verify.Requirements[0].Criteria = []model.Criterion{
		criterion("R14.1", model.CritPassed), criterion("R14.2", model.CritNotRun),
	}
	closeCase := base()
	closeCase.Requirements[0].State = model.ReqInProgress
	closeCase.Requirements[0].Criteria = []model.Criterion{
		criterion("R14.1", model.CritPassed), criterion("R14.2", model.CritWaived),
	}
	specify := base()
	specify.Specs = nil
	define := specify
	define.Requirements[0].State = model.ReqDraft
	defineFlat := flatWorkspace()
	return []goldenCase{
		{name: "define", in: define, opt: Options{Limit: 1}},
		{name: "define-flat", in: defineFlat, opt: Options{Limit: 1}},
		{name: "specify", in: specify, opt: Options{Limit: 1}},
		{name: "implement", in: base(), opt: Options{Limit: 1}},
		{name: "verify", in: verify, opt: Options{Limit: 1}},
		{name: "close", in: closeCase, opt: Options{Limit: 1}},
		{name: "user_review", in: reviewed, opt: Options{Limit: 1}},
		{name: "mixed", in: reviewed, opt: Options{Limit: 2}},
		{name: "blocked", in: blocked, opt: Options{Limit: 1}},
		{name: "done", in: done, opt: Options{Limit: 1}},
	}
}

// TestGoldens compares advice with the checked-in golden files.
func TestGoldens(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "next"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range goldenCases() {
		t.Run(tc.name, func(t *testing.T) {
			results := decide(t, tc.in, tc.opt)
			text := Text(results)
			js, err := JSON(results, tc.opt.Limit)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{
				tc.name + ".txt":  text,
				tc.name + ".json": string(js) + "\n",
			}
			for name, got := range files {
				path := filepath.Join(dir, name)
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read golden %s: %v", name, err)
				}
				if got != string(want) {
					t.Errorf("%s:\n got %q\nwant %q", name, got, want)
				}
			}
		})
	}
}
