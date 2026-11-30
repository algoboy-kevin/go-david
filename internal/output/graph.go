package output

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// Graph is the rendered feature dependency graph. Nodes are feature refs in
// ascending numeric-ID order; Edges are [dependency, dependent] pairs sorted
// by source then target, so two workspaces with the same data print alike.
type Graph struct {
	Nodes []string    // "F8"
	Edges [][2]string // dependency, dependent
}

// graphRefusal builds the same Problem-bearing error shape list and show use,
// but names this verb as the path.
func graphRefusal(field, message, fix string, usage bool) error {
	return &Refusal{
		Problem: model.Problem{Path: "david graph", Field: field, Message: message, Fix: fix},
		Usage:   usage,
	}
}

// cycleError names every feature in the cycle, including the repeated start,
// so the finding is actionable without another command.
func cycleError(cycle []string) error {
	return graphRefusal("needs", "dependency cycle: "+strings.Join(cycle, " -> "),
		"remove one edge in the cycle", false)
}

// BuildGraph derives nodes and edges from the features. It returns a
// Problem-bearing error on a cycle (the refusal the command layer turns into
// exit 1). Only `needs` creates an edge, dependency first: `F8 needs [F3]`
// becomes `F3 --> F8`. `optional_needs` is deliberately excluded and is
// recorded in the JSON envelope only. A ref that does not name a known feature
// is left to the cross-file link rules (GD-11), so it creates no edge.
func BuildGraph(items Items) (Graph, error) {
	type ranked struct {
		id string
		n  int
	}
	known := make(map[string]bool, len(items.Features))
	rankedNodes := make([]ranked, 0, len(items.Features))
	byID := make(map[string]model.Feature, len(items.Features))
	for _, f := range items.Features {
		id, err := model.ParseID(f.ID)
		if err != nil || id.Kind != model.KindFeature || id.N < 1 || known[f.ID] {
			continue
		}
		known[f.ID] = true
		byID[f.ID] = f
		rankedNodes = append(rankedNodes, ranked{id: f.ID, n: id.N})
	}
	sort.Slice(rankedNodes, func(i, j int) bool {
		if rankedNodes[i].n != rankedNodes[j].n {
			return rankedNodes[i].n < rankedNodes[j].n
		}
		return rankedNodes[i].id < rankedNodes[j].id
	})

	g := Graph{Nodes: make([]string, 0, len(rankedNodes)), Edges: make([][2]string, 0)}
	for _, n := range rankedNodes {
		g.Nodes = append(g.Nodes, n.id)
	}
	seenEdge := make(map[[2]string]bool)
	for _, id := range g.Nodes {
		for _, ref := range byID[id].Needs {
			dep, err := model.ParseID(ref)
			if err != nil || dep.Kind != model.KindFeature || dep.N < 1 || !known[ref] {
				continue
			}
			edge := [2]string{ref, id}
			if seenEdge[edge] {
				continue
			}
			seenEdge[edge] = true
			g.Edges = append(g.Edges, edge)
		}
	}
	sort.Slice(g.Edges, func(i, j int) bool {
		a, b := g.Edges[i], g.Edges[j]
		if na, nb := number(a[0]), number(b[0]); na != nb {
			return na < nb
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if na, nb := number(a[1]), number(b[1]); na != nb {
			return na < nb
		}
		return a[1] < b[1]
	})

	// A cycle is data, not a crash: report the exact chain instead of looping.
	adj := make(map[string][]string, len(g.Nodes))
	for _, n := range g.Nodes {
		adj[n] = nil
	}
	for _, e := range g.Edges {
		adj[e[0]] = append(adj[e[0]], e[1])
	}
	state := make(map[string]int, len(g.Nodes)) // 0 unvisited, 1 on stack, 2 done
	var stack []string
	var visit func(string) error
	visit = func(n string) error {
		state[n] = 1
		stack = append(stack, n)
		for _, next := range adj[n] {
			switch state[next] {
			case 0:
				if err := visit(next); err != nil {
					return err
				}
			case 1:
				at := 0
				for i, s := range stack {
					if s == next {
						at = i
						break
					}
				}
				cycle := append(append([]string{}, stack[at:]...), next)
				return cycleError(cycle)
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = 2
		return nil
	}
	for _, n := range g.Nodes {
		if state[n] == 0 {
			if err := visit(n); err != nil {
				return Graph{}, err
			}
		}
	}
	return g, nil
}

// RenderMermaid prints "graph LR" plus one node and one edge line per line.
// Nodes keep the order BuildGraph gave them; no blank line separates the
// sections, matching the reference corpus byte for byte.
func RenderMermaid(g Graph, items Items) (string, error) {
	titles := make(map[string]string, len(items.Features))
	for _, f := range items.Features {
		titles[f.ID] = f.Title
	}
	known := make(map[string]bool, len(g.Nodes))
	for _, id := range g.Nodes {
		known[id] = true
	}
	var b strings.Builder
	b.WriteString("graph LR\n")
	for _, id := range g.Nodes {
		title, ok := titles[id]
		if !ok {
			return "", graphRefusal("nodes", "node "+id+" has no feature in the workspace",
				"run david validate and remove the stale node", false)
		}
		label := id
		if title != "" {
			label = id + " " + title
		}
		fmt.Fprintf(&b, "  %s[\"%s\"]\n", id, label)
	}
	for _, e := range g.Edges {
		if !known[e[0]] || !known[e[1]] {
			return "", graphRefusal("depends.needs", "edge "+e[0]+" -> "+e[1]+" has an undeclared node",
				"run david validate and remove the stale dependency", false)
		}
		fmt.Fprintf(&b, "  %s --> %s\n", e[0], e[1])
	}
	return b.String(), nil
}

// lexLess compares two feature paths by their numeric IDs, element by element.
func lexLess(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// betterPath implements the deterministic critical-path rule: the longest
// chain wins; on a tie the path whose sequence of numeric IDs is
// lexicographically smallest wins.
func betterPath(a, b []int) bool {
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return lexLess(a, b)
}

// CriticalPath returns the longest dependency chain as feature refs, and its
// length. The rule is fixed: walk only `needs` edges (never `optional_needs`);
// a path always starts at a feature with no unsatisfied needs, that is, a node
// with no incoming dependency edge; among equally long paths choose the one
// whose sequence of numeric feature IDs is lexicographically smallest. Ties
// are therefore decided without relying on file order. An empty graph has an
// empty path; a cycle is an error.
func CriticalPath(g Graph) ([]string, error) {
	adj := make(map[string][]string, len(g.Nodes))
	incoming := make(map[string]int, len(g.Nodes))
	for _, n := range g.Nodes {
		adj[n] = nil
		incoming[n] = 0
	}
	for _, e := range g.Edges {
		if _, ok := adj[e[0]]; !ok {
			continue
		}
		if _, ok := adj[e[1]]; !ok {
			continue
		}
		adj[e[0]] = append(adj[e[0]], e[1])
		incoming[e[1]]++
	}
	for n := range adj {
		sort.Slice(adj[n], func(i, j int) bool {
			return number(adj[n][i]) < number(adj[n][j])
		})
	}

	memo := make(map[string][]int, len(g.Nodes))
	visiting := make(map[string]bool, len(g.Nodes))
	var stack []string
	var best func(string) ([]int, error)
	best = func(n string) ([]int, error) {
		if cached, ok := memo[n]; ok {
			return cached, nil
		}
		if visiting[n] {
			at := 0
			for i, s := range stack {
				if s == n {
					at = i
					break
				}
			}
			return nil, cycleError(append(append([]string{}, stack[at:]...), n))
		}
		visiting[n] = true
		stack = append(stack, n)
		winner := []int{number(n)}
		for _, next := range adj[n] {
			sub, err := best(next)
			if err != nil {
				return nil, err
			}
			candidate := append([]int{number(n)}, sub...)
			if betterPath(candidate, winner) {
				winner = candidate
			}
		}
		stack = stack[:len(stack)-1]
		delete(visiting, n)
		memo[n] = winner
		return winner, nil
	}

	roots := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if incoming[n] == 0 {
			roots = append(roots, n)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return number(roots[i]) < number(roots[j]) })
	var winner []int
	for _, root := range roots {
		p, err := best(root)
		if err != nil {
			return nil, err
		}
		if betterPath(p, winner) {
			winner = p
		}
	}
	// Nodes with no root can only be part of a cycle; the DFS above finds one.
	if len(winner) == 0 && len(g.Nodes) > 0 {
		for _, n := range g.Nodes {
			if _, err := best(n); err != nil {
				return nil, err
			}
		}
	}
	path := make([]string, 0, len(winner))
	for _, n := range winner {
		path = append(path, fmt.Sprintf("F%d", n))
	}
	return path, nil
}

// GraphJSON renders the {"schema":1,"command":"graph",...} envelope. The
// optional needs are recorded here even though Mermaid omits them. The bytes
// carry no trailing newline; the command layer adds one, as it does for list.
func GraphJSON(g Graph, path []string, items Items) ([]byte, error) {
	titles := make(map[string]model.Feature, len(items.Features))
	for _, f := range items.Features {
		titles[f.ID] = f
	}
	nodes := make([]map[string]any, 0, len(g.Nodes))
	for _, id := range g.Nodes {
		f := titles[id]
		nodes = append(nodes, map[string]any{
			"ref":            id,
			"title":          f.Title,
			"needs":          numbersFor(f.Needs),
			"optional_needs": numbersFor(f.OptionalNeeds),
		})
	}
	edges := make([]map[string]any, 0, len(g.Edges))
	for _, e := range g.Edges {
		edges = append(edges, map[string]any{"from": e[0], "to": e[1]})
	}
	critical := make([]string, 0, len(path))
	critical = append(critical, path...)
	envelope := map[string]any{
		"schema":        1,
		"command":       "graph",
		"ok":            true,
		"nodes":         nodes,
		"edges":         edges,
		"critical_path": critical,
	}
	return json.Marshal(envelope)
}
