package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/gates"
	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/workspace"
)

// newReviewFlagSet builds the flag set for `david review [REF] [--json]` (A8).
func newReviewFlagSet() (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	showJSON := fs.Bool("json", false, "print one schema:1 JSON object")
	return fs, showJSON
}

// runReview is the only I/O in this card: it finds the workspace, loads the
// items with the shared loader, then prints the pure ordering and rendering.
// Exit codes follow A8: 0 success, 1 an unknown ref or a loader finding, 2 a
// bad flag or no workspace. The parent registers runReviewExit with the
// dispatcher; this file registers nothing itself.
func runReview(args []string, stdout, stderr io.Writer) int {
	fs, showJSON := newReviewFlagSet()
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "-help" {
			fs.SetOutput(stdout)
			_ = fs.Parse([]string{"--help"})
			return exitOK
		}
	}

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintf(stderr, "david review: %v\nfix: pass --json, or one REF such as REV3\n", err)
		return exitUsage
	}
	if len(positional) > 1 {
		fmt.Fprintf(stderr, "david review: expected at most one REF, got %d\nfix: run david review [REV3]\n", len(positional))
		return exitUsage
	}

	src, err := NewSource(".")
	if err != nil {
		fmt.Fprintf(stderr, "david review: %v\nfix: run david review inside a git repository\n", err)
		return exitUsage
	}
	if _, err := workspace.Find(src, "."); err != nil {
		fmt.Fprintf(stderr, "david review: %v\nfix: run david init in this repository\n", err)
		return exitUsage
	}

	items, probs := loadItems(src)
	if len(probs) > 0 {
		for _, p := range probs {
			fmt.Fprintln(stderr, p.String())
		}
		return exitFindings
	}

	// One ordering for both forms: pending first, then severity, then numeric id.
	reviews := gates.SortReviews(items.Reviews)

	if len(positional) == 0 {
		var pending []model.ReviewItem
		for _, v := range reviews {
			if v.State == model.RevPending {
				pending = append(pending, v)
			}
		}
		if *showJSON {
			b, err := json.Marshal(reviewQueueEnvelope{
				Schema:  1,
				Command: "review",
				OK:      true,
				Count:   len(pending),
				Items:   reviewJSONItems(pending, items.Reviews),
			})
			if err != nil {
				fmt.Fprintf(stderr, "david review: render json: %v\n", err)
				return exitUsage
			}
			fmt.Fprintf(stdout, "%s\n", b)
			return exitOK
		}
		for _, v := range pending {
			fmt.Fprintln(stdout, reviewLine(v))
		}
		return exitOK
	}

	ref := positional[0]
	id, perr := model.ParseID(ref)
	if perr != nil || id.Kind != model.KindReview {
		reviewFailure(stdout, *showJSON, fmt.Sprintf("unresolved ref %q: no such review item", ref), "run david list REV to see valid ids")
		return exitFindings
	}
	want := id.String()
	var found *model.ReviewItem
	for i := range reviews {
		if reviews[i].ID == want {
			found = &reviews[i]
			break
		}
	}
	if found == nil {
		reviewFailure(stdout, *showJSON, fmt.Sprintf("unresolved ref %q: no such review item", ref), "run david list REV to see valid ids")
		return exitFindings
	}

	if *showJSON {
		b, err := json.Marshal(reviewDetailEnvelope{
			Schema:  1,
			Command: "review",
			OK:      true,
			Ref:     found.ID,
			Item:    reviewJSON(*found, items.Reviews),
		})
		if err != nil {
			fmt.Fprintf(stderr, "david review: render json: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return exitOK
	}
	fmt.Fprint(stdout, reviewDetail(*found, items.Reviews))
	return exitOK
}

// runReviewExit adapts review to the verb.RunExit signature in cli.go.
func runReviewExit(e env, args []string) int { return runReview(args, e.Stdout, e.Stderr) }

// reviewLine is the compact one-line form: two spaces between columns, and a
// dash where an optional column is empty. It is shared by the queue and the
// detail view.
func reviewLine(v model.ReviewItem) string {
	return strings.Join([]string{
		v.ID,
		string(v.State),
		string(v.Severity),
		strings.TrimSpace(v.Title),
		"blocks " + joinOrDash(v.Blocks, ","),
		"recommend: " + orDash(strings.TrimSpace(v.Recommendation)),
	}, "  ")
}

// reviewDetail is the full view: the compact line, the labelled fields in
// PRD section 8 order, the options block, the state's unmet condition, then
// the pending approval reviews that name this ref.
func reviewDetail(v model.ReviewItem, all []model.ReviewItem) string {
	lines := []string{reviewLine(v)}
	lines = append(lines,
		reviewField("type", string(v.Type)),
		reviewField("requires_user_approval", strconv.FormatBool(v.RequiresUserApproval)),
		reviewField("recommendation", v.Recommendation),
		reviewField("blocks", strings.Join(v.Blocks, ", ")),
		reviewField("related", strings.Join(v.Related, ", ")),
		reviewField("decision", v.Decision),
		reviewField("reason", v.Reason),
		reviewField("revisit", v.Revisit),
		reviewField("superseded_by", v.SupersededBy),
		"options:",
	)
	if len(v.Options) == 0 {
		lines = append(lines, "  -")
	}
	for _, o := range v.Options {
		cells := []string{}
		if label := strings.TrimSpace(o.Label); label != "" {
			cells = append(cells, label)
		}
		if summary := strings.TrimSpace(o.Summary); summary != "" {
			cells = append(cells, summary)
		}
		lines = append(lines, "  "+strings.Join(cells, "  "))
	}
	if cond := v.ExitCondition(); cond != "" {
		lines = append(lines, "needs: "+cond)
	}
	if blockers := gates.PendingBlocks(all, v.ID); len(blockers) > 0 {
		lines = append(lines, "blocked by:")
		for _, id := range blockers {
			lines = append(lines, "  "+id)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func reviewField(name, value string) string {
	if strings.TrimSpace(value) == "" {
		value = "-"
	}
	return name + ": " + value
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func joinOrDash(list []string, sep string) string {
	if len(list) == 0 {
		return "-"
	}
	return strings.Join(list, sep)
}

// reviewOptionJSON is one labelled choice in a JSON item.
type reviewOptionJSON struct {
	Label   string `json:"label"`
	Summary string `json:"summary"`
}

// reviewJSONItem is the review object carried by both JSON forms.
type reviewJSONItem struct {
	ID                   string             `json:"id"`
	Title                string             `json:"title"`
	Type                 string             `json:"type"`
	Severity             string             `json:"severity"`
	State                string             `json:"state"`
	RequiresUserApproval bool               `json:"requires_user_approval"`
	Options              []reviewOptionJSON `json:"options"`
	Recommendation       string             `json:"recommendation"`
	Blocks               []string           `json:"blocks"`
	Related              []string           `json:"related"`
	Decision             string             `json:"decision,omitempty"`
	Reason               string             `json:"reason,omitempty"`
	Revisit              string             `json:"revisit,omitempty"`
	SupersededBy         string             `json:"superseded_by,omitempty"`
	Summary              string             `json:"summary"`
	Needs                string             `json:"needs,omitempty"`
	BlockedBy            []string           `json:"blocked_by,omitempty"`
}

func reviewJSON(v model.ReviewItem, all []model.ReviewItem) reviewJSONItem {
	opts := make([]reviewOptionJSON, 0, len(v.Options))
	for _, o := range v.Options {
		opts = append(opts, reviewOptionJSON{Label: o.Label, Summary: o.Summary})
	}
	blocks := append([]string{}, v.Blocks...)
	related := append([]string{}, v.Related...)
	return reviewJSONItem{
		ID:                   v.ID,
		Title:                v.Title,
		Type:                 string(v.Type),
		Severity:             string(v.Severity),
		State:                string(v.State),
		RequiresUserApproval: v.RequiresUserApproval,
		Options:              opts,
		Recommendation:       v.Recommendation,
		Blocks:               blocks,
		Related:              related,
		Decision:             v.Decision,
		Reason:               v.Reason,
		Revisit:              v.Revisit,
		SupersededBy:         v.SupersededBy,
		Summary:              v.Summary,
		Needs:                v.ExitCondition(),
		BlockedBy:            gates.PendingBlocks(all, v.ID),
	}
}

func reviewJSONItems(items []model.ReviewItem, all []model.ReviewItem) []reviewJSONItem {
	out := make([]reviewJSONItem, 0, len(items))
	for _, v := range items {
		out = append(out, reviewJSON(v, all))
	}
	return out
}

type reviewQueueEnvelope struct {
	Schema  int              `json:"schema"`
	Command string           `json:"command"`
	OK      bool             `json:"ok"`
	Count   int              `json:"count"`
	Items   []reviewJSONItem `json:"items"`
}

type reviewDetailEnvelope struct {
	Schema  int            `json:"schema"`
	Command string         `json:"command"`
	OK      bool           `json:"ok"`
	Ref     string         `json:"ref"`
	Item    reviewJSONItem `json:"item"`
}

type reviewError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type reviewErrorEnvelope struct {
	Schema  int          `json:"schema"`
	Command string       `json:"command"`
	OK      bool         `json:"ok"`
	Error   *reviewError `json:"error"`
}

// reviewFailure writes one A8 finding: JSON to stdout for --json, compact
// text to stdout otherwise. "Cannot run" diagnostics go to stderr, not here.
func reviewFailure(stdout io.Writer, useJSON bool, message, fix string) {
	if useJSON {
		b, err := json.Marshal(reviewErrorEnvelope{
			Schema:  1,
			Command: "review",
			OK:      false,
			Error:   &reviewError{Code: "unresolved_ref", Message: strings.TrimSpace(message), Fix: fix},
		})
		if err != nil {
			return
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return
	}
	fmt.Fprintf(stdout, "error  unresolved_ref  %s  fix: %s\n", strings.TrimSpace(message), fix)
}
