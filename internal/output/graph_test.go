package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

func graphFeature(id, title string, needs, optional []string) model.Feature {
	return model.Feature{
		ID: id, Title: title, State: model.FeatPlanned,
		Needs: needs, OptionalNeeds: optional,
	}
}

func graphItems(features ...model.Feature) Items {
	return Items{Features: features}
}

func readGraphGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "graph", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

// referenceItems is the graph from the reference corpus, transcribed from its
// node and edge lines. It is used for format parity, not as a fixture of the
// product model.
func referenceItems() Items {
	titles := []string{
		"Projects and store", "Entities and validation", "Links and feature graph",
		"Trace, next, lint and PRD scan", "Supporting documents", "Text export and import",
		"External links (kanban)", "Agent guidance", "Code references and coverage",
		"Markdown documents (this repo)", "Desktop page",
		"Provenance of requirements, features and specs",
		"Lint a ready card that cites nothing", "Release scope by phase",
	}
	needs := [][]string{
		{}, {"F1"}, {"F2"}, {"F3"}, {"F2"}, {"F2"}, {"F3"}, {"F4"},
		{"F3"}, {}, {"F3", "F5"}, {}, {}, {},
	}
	features := make([]model.Feature, 0, len(titles))
	for i, title := range titles {
		features = append(features, graphFeature(fmt.Sprintf("F%d", i+1), title, needs[i], nil))
	}
	return graphItems(features...)
}

// TestReferenceCorpusFormat pins the Mermaid and critical-path bytes to the
// reference corpus: graph LR, one node per line, then one edge per line, with
// no blank line and stable numeric-ID ordering.
func TestReferenceCorpusFormat(t *testing.T) {
	items := referenceItems()
	g, err := BuildGraph(items)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	text, err := RenderMermaid(g, items)
	if err != nil {
		t.Fatalf("RenderMermaid: %v", err)
	}
	if want := readGraphGolden(t, "graph.txt"); text != want {
		t.Errorf("RenderMermaid:\n got %q\nwant %q", text, want)
	}
	path, err := CriticalPath(g)
	if err != nil {
		t.Fatalf("CriticalPath: %v", err)
	}
	line := fmt.Sprintf("critical path (%d): %s\n", len(path), strings.Join(path, " -> "))
	if want := readGraphGolden(t, "critical.txt"); line != want {
		t.Errorf("critical path:\n got %q\nwant %q", line, want)
	}
}

// TestBuildGraphShapes covers the four required shapes: a chain, a diamond,
// an isolated feature and an optional_needs that must not render an edge.
// Inputs are deliberately scrambled to prove output order does not depend on
// the order of features in the workspace.
func TestBuildGraphShapes(t *testing.T) {
	tests := []struct {
		name      string
		items     Items
		wantNodes []string
		wantEdges [][2]string
		wantText  string
		wantPath  []string
	}{
		{
			name:      "chain",
			items:     graphItems(graphFeature("F3", "Third", []string{"F2"}, nil), graphFeature("F1", "First", nil, nil), graphFeature("F2", "Second", []string{"F1"}, nil)),
			wantNodes: []string{"F1", "F2", "F3"},
			wantEdges: [][2]string{{"F1", "F2"}, {"F2", "F3"}},
			wantText:  "graph LR\n  F1[\"F1 First\"]\n  F2[\"F2 Second\"]\n  F3[\"F3 Third\"]\n  F1 --> F2\n  F2 --> F3\n",
			wantPath:  []string{"F1", "F2", "F3"},
		},
		{
			name: "diamond",
			items: graphItems(
				graphFeature("F4", "Fourth", []string{"F2", "F3"}, nil),
				graphFeature("F1", "First", nil, nil),
				graphFeature("F3", "Third", []string{"F1"}, nil),
				graphFeature("F2", "Second", []string{"F1"}, nil),
			),
			wantNodes: []string{"F1", "F2", "F3", "F4"},
			wantEdges: [][2]string{{"F1", "F2"}, {"F1", "F3"}, {"F2", "F4"}, {"F3", "F4"}},
			wantText:  "graph LR\n  F1[\"F1 First\"]\n  F2[\"F2 Second\"]\n  F3[\"F3 Third\"]\n  F4[\"F4 Fourth\"]\n  F1 --> F2\n  F1 --> F3\n  F2 --> F4\n  F3 --> F4\n",
			wantPath:  []string{"F1", "F2", "F4"},
		},
		{
			name: "isolated feature",
			items: graphItems(
				graphFeature("F5", "Isolated", nil, nil),
				graphFeature("F1", "First", nil, nil),
				graphFeature("F2", "Second", []string{"F1"}, nil),
			),
			wantNodes: []string{"F1", "F2", "F5"},
			wantEdges: [][2]string{{"F1", "F2"}},
			wantText:  "graph LR\n  F1[\"F1 First\"]\n  F2[\"F2 Second\"]\n  F5[\"F5 Isolated\"]\n  F1 --> F2\n",
			wantPath:  []string{"F1", "F2"},
		},
		{
			name: "optional needs creates no edge",
			items: graphItems(
				graphFeature("F2", "Second", nil, []string{"F1"}),
				graphFeature("F1", "First", nil, nil),
			),
			wantNodes: []string{"F1", "F2"},
			wantEdges: [][2]string{},
			wantText:  "graph LR\n  F1[\"F1 First\"]\n  F2[\"F2 Second\"]\n",
			wantPath:  []string{"F1"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, err := BuildGraph(tc.items)
			if err != nil {
				t.Fatalf("BuildGraph: %v", err)
			}
			if !reflect.DeepEqual(g.Nodes, tc.wantNodes) {
				t.Errorf("nodes = %v, want %v", g.Nodes, tc.wantNodes)
			}
			if len(g.Edges) != len(tc.wantEdges) || !reflect.DeepEqual(g.Edges, tc.wantEdges) {
				t.Errorf("edges = %v, want %v", g.Edges, tc.wantEdges)
			}
			text, err := RenderMermaid(g, tc.items)
			if err != nil {
				t.Fatalf("RenderMermaid: %v", err)
			}
			if text != tc.wantText {
				t.Errorf("mermaid:\n got %q\nwant %q", text, tc.wantText)
			}
			if strings.Contains(text, "-->") != (len(tc.wantEdges) > 0) {
				t.Errorf("mermaid edge presence disagrees with %v", tc.wantEdges)
			}
			path, err := CriticalPath(g)
			if err != nil {
				t.Fatalf("CriticalPath: %v", err)
			}
			if !reflect.DeepEqual(path, tc.wantPath) {
				t.Errorf("critical path = %v, want %v", path, tc.wantPath)
			}
		})
	}
}

// TestCycleIsData checks that a cycle is a Problem-bearing refusal naming the
// features involved, and never a crash or an infinite loop.
func TestCycleIsData(t *testing.T) {
	items := graphItems(
		graphFeature("F2", "Second", []string{"F1"}, nil),
		graphFeature("F1", "First", []string{"F2"}, nil),
	)
	g, err := BuildGraph(items)
	if err == nil {
		t.Fatalf("BuildGraph on a cycle = %v, want an error", g)
	}
	refusal, ok := err.(*Refusal)
	if !ok {
		t.Fatalf("cycle error type = %T, want *Refusal (%v)", err, err)
	}
	if refusal.Problem.Fix != "remove one edge in the cycle" {
		t.Errorf("cycle fix = %q", refusal.Problem.Fix)
	}
	if refusal.Problem.Field != "needs" {
		t.Errorf("cycle field = %q, want needs", refusal.Problem.Field)
	}
	for _, ref := range []string{"F1", "F2"} {
		if !strings.Contains(refusal.Problem.Message, ref) {
			t.Errorf("cycle message %q does not name %s", refusal.Problem.Message, ref)
		}
	}
	if !strings.HasPrefix(refusal.Problem.Message, "dependency cycle: ") {
		t.Errorf("cycle message = %q", refusal.Problem.Message)
	}

	// CriticalPath must also refuse a cycle handed to it directly.
	cyclic := Graph{Nodes: []string{"F1", "F2"}, Edges: [][2]string{{"F1", "F2"}, {"F2", "F1"}}}
	if _, err := CriticalPath(cyclic); err == nil {
		t.Error("CriticalPath on a cyclic Graph = nil error, want a refusal")
	}
}

// TestCriticalPathTieBreak pins the deterministic longest-path rule: longer
// wins over lexicographically smaller; equal lengths pick the smallest
// numeric-ID sequence. Input order is shuffled in every case.
func TestCriticalPathTieBreak(t *testing.T) {
	tests := []struct {
		name  string
		items Items
		want  []string
	}{
		{
			name: "two equal chains under one root",
			items: graphItems(
				graphFeature("F5", "Fifth", []string{"F3"}, nil),
				graphFeature("F3", "Third", []string{"F1"}, nil),
				graphFeature("F4", "Fourth", []string{"F2"}, nil),
				graphFeature("F2", "Second", []string{"F1"}, nil),
				graphFeature("F1", "First", nil, nil),
			),
			want: []string{"F1", "F2", "F4"},
		},
		{
			name: "equal chains from different roots",
			items: graphItems(
				graphFeature("F3", "Third", []string{"F2", "F1"}, nil),
				graphFeature("F2", "Second", nil, nil),
				graphFeature("F1", "First", nil, nil),
			),
			want: []string{"F1", "F3"},
		},
		{
			name: "longer chain wins over smaller first ID",
			items: graphItems(
				graphFeature("F9", "Ninth", []string{"F2"}, nil),
				graphFeature("F2", "Second", []string{"F1"}, nil),
				graphFeature("F10", "Tenth", []string{"F3"}, nil),
				graphFeature("F3", "Third", nil, nil),
				graphFeature("F1", "First", nil, nil),
			),
			want: []string{"F1", "F2", "F9"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g, err := BuildGraph(tc.items)
			if err != nil {
				t.Fatalf("BuildGraph: %v", err)
			}
			path, err := CriticalPath(g)
			if err != nil {
				t.Fatalf("CriticalPath: %v", err)
			}
			if !reflect.DeepEqual(path, tc.want) {
				t.Errorf("critical path = %v, want %v", path, tc.want)
			}
			if len(path) == 0 {
				t.Error("empty critical path on a non-empty graph")
			}
		})
	}
}

func TestCriticalPathEmpty(t *testing.T) {
	g, err := BuildGraph(Items{})
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	path, err := CriticalPath(g)
	if err != nil {
		t.Fatalf("CriticalPath: %v", err)
	}
	if len(path) != 0 {
		t.Errorf("empty graph path = %v, want []", path)
	}
}

// TestGraphJSON records optional_needs in the envelope even though Mermaid
// omits it, and keeps the critical path in the same machine-readable shape.
func TestGraphJSON(t *testing.T) {
	items := graphItems(
		graphFeature("F2", "Second", nil, []string{"F1"}),
		graphFeature("F1", "First", nil, nil),
	)
	g, err := BuildGraph(items)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	path, err := CriticalPath(g)
	if err != nil {
		t.Fatalf("CriticalPath: %v", err)
	}
	b, err := GraphJSON(g, path, items)
	if err != nil {
		t.Fatalf("GraphJSON: %v", err)
	}
	var env struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Nodes   []struct {
			Ref      string `json:"ref"`
			Title    string `json:"title"`
			Needs    []int  `json:"needs"`
			Optional []int  `json:"optional_needs"`
		} `json:"nodes"`
		Edges []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"edges"`
		Critical []string `json:"critical_path"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("GraphJSON is not JSON: %v (%s)", err, b)
	}
	if env.Schema != 1 || env.Command != "graph" || !env.OK {
		t.Errorf("envelope header = %+v", env)
	}
	if len(env.Nodes) != 2 || env.Nodes[1].Ref != "F2" || !reflect.DeepEqual(env.Nodes[1].Optional, []int{1}) {
		t.Errorf("optional_needs not recorded: %+v", env.Nodes)
	}
	if len(env.Edges) != 0 {
		t.Errorf("optional_needs rendered as an edge in JSON: %+v", env.Edges)
	}
	if !reflect.DeepEqual(env.Critical, []string{"F1"}) {
		t.Errorf("critical_path = %v", env.Critical)
	}
}

// TestGraphPureImports mirrors list_test.go: internal/output stays I/O free.
func TestGraphPureImports(t *testing.T) {
	data, err := os.ReadFile("graph.go")
	if err != nil {
		t.Fatalf("read graph.go: %v", err)
	}
	src := string(data)
	for _, forbidden := range []string{`"os"`, `"io"`, `"net"`, `"os/exec"`, `"time"`} {
		if strings.Contains(src, forbidden) {
			t.Errorf("internal/output/graph.go imports forbidden package %s", forbidden)
		}
	}
}

// TestDanglingNeedIsNotAnEdge pins the cross-boundary rule: a `needs` ref that
// names no feature in the workspace is GD-11's business, so graph must not
// invent a Mermaid node for it — but the declared value stays in the JSON,
// because that is what the file says.
func TestDanglingNeedIsNotAnEdge(t *testing.T) {
	items := graphItems(
		graphFeature("F1", "First", nil, nil),
		graphFeature("F8", "Eighth", []string{"F99"}, nil),
	)
	g, err := BuildGraph(items)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	if want := [][2]string{}; !reflect.DeepEqual(g.Edges, want) {
		t.Fatalf("edges = %v, want none (F99 is unknown)", g.Edges)
	}
	text, err := RenderMermaid(g, items)
	if err != nil {
		t.Fatalf("RenderMermaid: %v", err)
	}
	if strings.Contains(text, "F99") {
		t.Fatalf("Mermaid invented a node for an unknown feature:\n%s", text)
	}
	b, err := GraphJSON(g, nil, items)
	if err != nil {
		t.Fatalf("GraphJSON: %v", err)
	}
	var env struct {
		Nodes []struct {
			Ref   string `json:"ref"`
			Needs []int  `json:"needs"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("GraphJSON is not JSON: %v", err)
	}
	for _, n := range env.Nodes {
		if n.Ref == "F8" {
			if want := []int{99}; !reflect.DeepEqual(n.Needs, want) {
				t.Fatalf("F8 needs = %v, want %v (the declared ref stays in JSON)", n.Needs, want)
			}
		}
	}
}

// TestGraphJSONReportsOptionalNeeds pins the one field Mermaid deliberately
// cannot show: optional dependencies are data, not edges.
func TestGraphJSONReportsOptionalNeeds(t *testing.T) {
	items := graphItems(
		graphFeature("F3", "Third", nil, nil),
		graphFeature("F8", "Eighth", nil, []string{"F3"}),
	)
	g, err := BuildGraph(items)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	if len(g.Edges) != 0 {
		t.Fatalf("edges = %v, want none (optional_needs is not an edge)", g.Edges)
	}
	b, err := GraphJSON(g, nil, items)
	if err != nil {
		t.Fatalf("GraphJSON: %v", err)
	}
	var env struct {
		Nodes []struct {
			Ref           string `json:"ref"`
			OptionalNeeds []int  `json:"optional_needs"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("GraphJSON is not JSON: %v", err)
	}
	for _, n := range env.Nodes {
		if n.Ref == "F8" {
			if want := []int{3}; !reflect.DeepEqual(n.OptionalNeeds, want) {
				t.Fatalf("F8 optional_needs = %v, want %v", n.OptionalNeeds, want)
			}
			return
		}
	}
	t.Fatal("F8 is missing from the JSON nodes")
}
