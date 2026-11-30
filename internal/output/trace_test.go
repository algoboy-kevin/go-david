package output

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// traceItems is the reference workspace for the trace tests: one requirement,
// its feature, its spec, one criterion with parseable evidence, and one path
// repeated on the feature and the spec.
func traceItems() Items {
	return Items{
		Requirements: []model.Requirement{{
			ID: "R14", Title: "Reconnect on feed drop",
			Priority: model.PriorityMust, Phase: "v0.2", State: model.ReqDraft,
			Features: []string{"F8"},
			Criteria: []model.Criterion{{
				ID: "R14.1", Text: "Reconnect within 5s", State: model.CritPassed,
				Evidence: `"x" -- internal/net/reconnect.go:41`,
			}},
		}},
		Features: []model.Feature{{
			ID: "F8", Title: "Feed reconnect", Layer: "core", State: model.FeatPlanned,
			Requirements: []string{"R14"}, Specs: []string{"S4"},
			Paths: []string{"internal/net/reconnect.go"},
		}},
		Specs: []model.Spec{{
			ID: "S4", Title: "Reconnect contract", State: model.SpecApproved,
			Requirements: []string{"R14"}, Paths: []string{"internal/net/reconnect.go"},
		}},
	}
}

func traceGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/golden/trace/" + name)
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(b)
}

// TestNestedCriteriaTree pins the exact indented tree, including the nested
// criterion, its evidence line and the two bottom sections.
func TestNestedCriteriaTree(t *testing.T) {
	nodes, ev, err := BuildTrace("R14", traceItems())
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	if got, want := RenderTrace(nodes), traceGolden(t, "nested.txt"); got != want {
		t.Fatalf("RenderTrace() =\n%s\nwant\n%s", got, want)
	}
	if len(ev) != 1 || ev[0].Path != "internal/net/reconnect.go" || ev[0].Line != 41 {
		t.Fatalf("evidence = %+v, want one location internal/net/reconnect.go:41", ev)
	}
}

// TestTraceFeatureDirection disambiguates the two directions: the requirement's
// own features field decides which features are shown. A feature that lists the
// requirement but is not listed by it must not appear, and a listed feature
// must appear even when it does not list the requirement back.
func TestTraceFeatureDirection(t *testing.T) {
	items := traceItems()
	items.Features = append(items.Features, model.Feature{
		ID: "F9", Title: "Reverse-only", State: model.FeatPlanned,
		Requirements: []string{"R14"},
	})
	nodes, _, err := BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	text := RenderTrace(nodes)
	if !strings.Contains(text, "feature: F8  planned  Feed reconnect") {
		t.Fatalf("trace omits the requirement's own feature F8:\n%s", text)
	}
	if strings.Contains(text, "F9") {
		t.Fatalf("trace used Feature.Requirements instead of Requirement.Features:\n%s", text)
	}

	// The listed feature wins even when its reverse link is empty.
	items.Features[0].Requirements = nil
	nodes, _, err = BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	if !strings.Contains(RenderTrace(nodes), "feature: F8  planned  Feed reconnect") {
		t.Fatalf("trace lost F8 when its reverse link was removed:\n%s", RenderTrace(nodes))
	}
}

// TestTraceMalformedEvidenceSkipped pins that a free-text evidence string is
// not guessed into a location; validate reports it, trace skips it silently.
func TestTraceMalformedEvidenceSkipped(t *testing.T) {
	items := traceItems()
	items.Requirements[0].Criteria = append(items.Requirements[0].Criteria, model.Criterion{
		ID: "R14.2", Text: "Logs the reason", State: model.CritPassed,
		Evidence: "see internal/net/reconnect.go:42",
	})
	nodes, ev, err := BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	if len(ev) != 1 {
		t.Fatalf("evidence = %+v, want exactly one parseable location", ev)
	}
	text := RenderTrace(nodes)
	if strings.Contains(text, "R14.2") && strings.Contains(text, "see internal/net/reconnect.go:42") {
		t.Fatalf("malformed evidence was printed as an evidence line:\n%s", text)
	}
	count := 0
	for _, n := range nodes {
		if n.Kind == "evidence" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("evidence nodes = %d, want 1", count)
	}
	if strings.Contains(text, "internal/net/reconnect.go:42") {
		t.Fatalf("malformed evidence leaked into the tree:\n%s", text)
	}
	if strings.Count(text, "  evidence locations:\n    internal/net/reconnect.go:41\n") != 1 {
		t.Fatalf("expected exactly one valid location section:\n%s", text)
	}
}

// TestTracePathDedup pins de-duplication and first-seen order of code paths.
func TestTracePathDedup(t *testing.T) {
	items := traceItems()
	items.Specs[0].Paths = []string{"internal/net/reconnect.go", "internal/net/spec.go"}
	nodes, _, err := BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	var paths []string
	inPaths := false
	for _, n := range nodes {
		if n.Kind == "section" && n.Ref == "paths" {
			inPaths = true
			continue
		}
		if inPaths && n.Kind != "path" {
			break
		}
		if n.Kind == "path" {
			paths = append(paths, n.Ref)
		}
	}
	want := []string{"internal/net/reconnect.go", "internal/net/spec.go"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}

// TestTraceDeterminismShuffled reverses every input slice. Reverse-index and
// de-duplicated output must be byte-identical to the ordered input.
func TestTraceDeterminismShuffled(t *testing.T) {
	ordered := traceItems()
	shuffled := traceItems()
	reverse(shuffled.Requirements)
	reverse(shuffled.Features)
	reverse(shuffled.Specs)

	wantNodes, wantEv, err := BuildTrace("R14", ordered)
	if err != nil {
		t.Fatalf("BuildTrace(ordered): %v", err)
	}
	gotNodes, gotEv, err := BuildTrace("R14", shuffled)
	if err != nil {
		t.Fatalf("BuildTrace(shuffled): %v", err)
	}
	if !reflect.DeepEqual(gotNodes, wantNodes) {
		t.Fatalf("nodes changed under shuffled input:\n got %+v\nwant %+v", gotNodes, wantNodes)
	}
	if !reflect.DeepEqual(gotEv, wantEv) {
		t.Fatalf("evidence changed under shuffled input: got %+v want %+v", gotEv, wantEv)
	}
	if got, want := RenderTrace(gotNodes), RenderTrace(wantNodes); got != want {
		t.Fatalf("text changed under shuffled input:\n got %q\nwant %q", got, want)
	}
	wantJSON, err := TraceJSON("R14", wantNodes, wantEv)
	if err != nil {
		t.Fatalf("TraceJSON(ordered): %v", err)
	}
	gotJSON, err := TraceJSON("R14", gotNodes, gotEv)
	if err != nil {
		t.Fatalf("TraceJSON(shuffled): %v", err)
	}
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("json changed under shuffled input:\n got %s\nwant %s", gotJSON, wantJSON)
	}
}

func reverse[T any](xs []T) {
	for i, j := 0, len(xs)-1; i < j; i, j = i+1, j-1 {
		xs[i], xs[j] = xs[j], xs[i]
	}
}

// TestTraceJSONEnvelope pins the A8 envelope and that one node object is
// emitted per printed line.
func TestTraceJSONEnvelope(t *testing.T) {
	nodes, ev, err := BuildTrace("R14", traceItems())
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	b, err := TraceJSON("R14", nodes, ev)
	if err != nil {
		t.Fatalf("TraceJSON: %v", err)
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Ref     string `json:"ref"`
		Nodes   []struct {
			Depth int    `json:"depth"`
			Kind  string `json:"kind"`
			Ref   string `json:"ref"`
			State string `json:"state"`
			Title string `json:"title"`
		} `json:"nodes"`
		Evidence []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("TraceJSON is not valid JSON: %v (%s)", err, b)
	}
	if env.Schema != 1 || env.Command != "trace" || !env.OK || env.Ref != "R14" {
		t.Fatalf("envelope = %+v, want schema 1 command trace ok true ref R14", env)
	}
	lines := strings.Count(RenderTrace(nodes), "\n")
	if len(env.Nodes) != lines {
		t.Fatalf("nodes = %d, printed lines = %d", len(env.Nodes), lines)
	}
	if len(env.Evidence) != 1 || env.Evidence[0].Path != "internal/net/reconnect.go" || env.Evidence[0].Line != 41 {
		t.Fatalf("evidence = %+v, want one location", env.Evidence)
	}
	for i, n := range env.Nodes {
		if n.Depth != nodes[i].Depth || n.Kind != nodes[i].Kind || n.Ref != nodes[i].Ref ||
			n.State != nodes[i].State || n.Title != nodes[i].Title {
			t.Fatalf("node %d = %+v, want %+v", i, n, nodes[i])
		}
	}
}

func TestBuildTraceUnknownRef(t *testing.T) {
	if _, _, err := BuildTrace("R99", traceItems()); err == nil {
		t.Fatal("BuildTrace(R99) = nil error, want an unresolved ref error")
	}
}

// TestPureImports proves the production file stays free of I/O imports. The
// test file itself may read source; the formatter may not.
func TestTracePureImports(t *testing.T) {
	data, err := os.ReadFile("trace.go")
	if err != nil {
		t.Fatalf("read trace.go: %v", err)
	}
	src := string(data)
	start := strings.Index(src, "import (")
	end := strings.Index(src[start:], "\n)")
	if start < 0 || end < 0 {
		t.Fatal("trace.go has no parenthesised import block")
	}
	block := src[start : start+end]
	for _, forbidden := range []string{`"os"`, `"io"`, `"net"`, `"os/exec"`, `"time"`} {
		if strings.Contains(block, forbidden) {
			t.Errorf("internal/output/trace.go imports forbidden package %s", forbidden)
		}
	}
}

// TestEvidenceLineZeroRejected pins the path:line grammar: a line number is a
// decimal >= 1, so ":0" and ":007" are not locations. Without this, a typo'd
// evidence string becomes a fake location.
func TestEvidenceLineZeroRejected(t *testing.T) {
	cases := []struct {
		evidence string
		ok       bool
	}{
		{`"x" -- a.go:1`, true},
		{`"x" -- internal/net/reconnect.go:41`, true},
		{`"x" -- a.go:0`, false},
		{`"x" -- a.go:007`, false},
		{`"x" -- a.go:`, false},
		{`x -- a.go:1`, false},
		{`"x" - a.go:1`, false},
	}
	for _, tc := range cases {
		if _, ok := parseEvidence(tc.evidence); ok != tc.ok {
			t.Errorf("parseEvidence(%q) ok = %v, want %v", tc.evidence, ok, tc.ok)
		}
	}

	items := traceItems()
	items.Requirements[0].Criteria[0].Evidence = `"x" -- a.go:0`
	nodes, ev, err := BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	if len(ev) != 0 {
		t.Fatalf("evidence = %+v, want none for a :0 location", ev)
	}
	for _, n := range nodes {
		if n.Kind == "evidence" {
			t.Fatalf("a :0 location produced an evidence line: %+v", n)
		}
	}
}

// TestRelationOrderIsNumeric pins the order of relation rows: the file order of
// a features/requirements list must not decide what the reader sees, so
// F9 listed before F8 still prints F8 first.
func TestRelationOrderIsNumeric(t *testing.T) {
	items := traceItems()
	items.Requirements[0].Features = []string{"F9", "F8", "F10"}
	items.Features = append(items.Features,
		model.Feature{ID: "F9", Title: "Ninth", State: model.FeatPlanned, Requirements: []string{"R14"}},
		model.Feature{ID: "F10", Title: "Tenth", State: model.FeatPlanned, Requirements: []string{"R14"}},
	)
	nodes, _, err := BuildTrace("R14", items)
	if err != nil {
		t.Fatalf("BuildTrace: %v", err)
	}
	var order []string
	for _, n := range nodes {
		if n.Kind == "F" {
			order = append(order, n.Ref)
		}
	}
	want := []string{"F8", "F9", "F10"}
	if len(order) != len(want) {
		t.Fatalf("feature rows = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("feature rows = %v, want %v", order, want)
		}
	}
}

// TestReviewAndDocRelationsAreSortedAndUnique pins the REV/DOC relation rows:
// a blocks/links list arrives in file order and may repeat a ref, so trace
// sorts it numerically and drops duplicates.
func TestReviewAndDocRelationsAreSortedAndUnique(t *testing.T) {
	items := traceItems()
	items.Reviews = []model.ReviewItem{{
		ID: "REV3", Title: "Scope change", Type: model.RevScopeChange,
		Severity: model.SevHigh, State: model.RevPending,
		Blocks: []string{"R20", "R14", "R20"},
	}}
	items.Documents = []model.Document{{
		ID: "DOC5", Title: "Report", Kind: "design", State: model.DocCurrent,
		Links: []string{"S9", "S4", "S9"},
	}}

	nodes, _, err := BuildTrace("REV3", items)
	if err != nil {
		t.Fatalf("BuildTrace(REV3): %v", err)
	}
	text := RenderTrace(nodes)
	if strings.Count(text, "R14") != 1 || strings.Count(text, "R20") != 1 {
		t.Fatalf("review relations are not sorted/unique:\n%s", text)
	}
	i14, i20 := strings.Index(text, "R14"), strings.Index(text, "R20")
	if i14 < 0 || i20 < 0 || i14 > i20 {
		t.Fatalf("review relations are not in numeric order:\n%s", text)
	}

	nodes, _, err = BuildTrace("DOC5", items)
	if err != nil {
		t.Fatalf("BuildTrace(DOC5): %v", err)
	}
	text = RenderTrace(nodes)
	if strings.Count(text, "S4") != 1 || strings.Count(text, "S9") != 1 {
		t.Fatalf("document links are not sorted/unique:\n%s", text)
	}
	if strings.Index(text, "S4") > strings.Index(text, "S9") {
		t.Fatalf("document links are not in numeric order:\n%s", text)
	}
}
