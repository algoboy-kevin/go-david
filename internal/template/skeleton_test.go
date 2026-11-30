package template

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/workspace"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// defaultSkeletonConfig is the config runInit builds in an ordinary repository.
func defaultSkeletonConfig() SkeletonConfig {
	return SkeletonConfig{
		Slug:          "go-david",
		Name:          "Go David",
		DocsRoot:      "docs",
		ReleaseBranch: "main",
		AgentsMD:      "AGENTS.md",
		Statuses:      map[string]string{"todo": "active", "in_progress": "active"},
	}
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "init", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestSkeletonConfigSchema pins the rendered config to both decoders: the
// strict typed loader and the config schema rules used by `david validate`.
func TestSkeletonConfigSchema(t *testing.T) {
	data := []byte(renderConfig(defaultSkeletonConfig()))

	var cfg model.Config
	if _, probs := yamlio.Load(data, &cfg); len(probs) > 0 {
		t.Fatalf("yamlio.Load returned problems: %v", probs)
	}
	if _, probs := workspace.LoadConfig(data); len(probs) > 0 {
		t.Fatalf("workspace.LoadConfig returned problems: %v", probs)
	}
	res := validate.Validate(validate.File{Path: workspace.ConfigPath, Data: data})
	if len(res.Problems) > 0 {
		t.Fatalf("validate.Validate returned problems: %v", res.Problems)
	}

	if cfg.SchemaVersion != 1 || cfg.Slug != "go-david" || cfg.Name != "Go David" ||
		cfg.DocsRoot != "docs" || cfg.ReleaseBranch != "main" || cfg.AgentsMD != "AGENTS.md" {
		t.Errorf("unexpected decoded config: %+v", cfg)
	}
	if len(cfg.ApprovalGates) != 0 || len(cfg.Phases) != 0 {
		t.Errorf("default gates/phases must be empty, got gates=%v phases=%v", cfg.ApprovalGates, cfg.Phases)
	}
	if want := map[string]string{"todo": "active", "in_progress": "active"}; !reflect.DeepEqual(cfg.ActiveCardStatuses, want) {
		t.Errorf("active_card_statuses = %v, want %v", cfg.ActiveCardStatuses, want)
	}
	if cfg.RequiredSections != nil {
		t.Errorf("required_sections must be absent in GD-19, got %v", cfg.RequiredSections)
	}
}

// TestSkeletonFileOrderAndBytes pins the fixed order, uniqueness and the exact
// embedded bytes of every schema file.
func TestSkeletonFileOrderAndBytes(t *testing.T) {
	got := Skeleton(defaultSkeletonConfig())
	kinds := append([]schema.Kind(nil), schema.All()...)
	sort.Slice(kinds, func(i, j int) bool { return schema.Name(kinds[i]) < schema.Name(kinds[j]) })

	want := make([]string, 0, 1+len(kinds))
	want = append(want, workspace.ConfigPath)
	for _, k := range kinds {
		want = append(want, ".david/schema/"+schema.Name(k))
	}
	if len(got) != len(want) {
		t.Fatalf("Skeleton returned %d files, want %d: %v", len(got), len(want), got)
	}

	embedded := make(map[string][]byte, len(kinds))
	for _, k := range kinds {
		embedded[schema.Name(k)] = schema.Get(k)
	}
	seen := make(map[string]bool, len(got))
	for i, f := range got {
		if f.Path != want[i] {
			t.Errorf("file %d path = %q, want %q", i, f.Path, want[i])
		}
		if seen[f.Path] {
			t.Errorf("duplicate skeleton path %q", f.Path)
		}
		seen[f.Path] = true
		if f.Mode != 0o644 {
			t.Errorf("%s mode = %o, want 644", f.Path, f.Mode)
		}
		if name, ok := strings.CutPrefix(f.Path, ".david/schema/"); ok {
			wantBytes, exists := embedded[name]
			if !exists {
				t.Errorf("%q is not an embedded schema name", name)
				continue
			}
			if !bytes.Equal(f.Data, wantBytes) {
				t.Errorf("%s bytes differ from schema.Get", f.Path)
			}
			delete(embedded, name)
		}
	}
	if len(embedded) != 0 {
		t.Errorf("schema files missing from Skeleton: %v", embedded)
	}
	if string(got[0].Data) != renderConfig(defaultSkeletonConfig()) {
		t.Error("first skeleton file must be the rendered config")
	}
}

// TestDirsOrder pins the docs directories and keeps them in step with
// template.For, which is what `david new` uses.
func TestDirsOrder(t *testing.T) {
	want := []string{"docs/requirements", "docs/features", "docs/specs", "docs/reviews", "docs/supporting"}
	if got := Dirs("docs"); !reflect.DeepEqual(got, want) {
		t.Errorf("Dirs(\"docs\") = %v, want %v", got, want)
	}
	for i, kind := range []string{"R", "F", "S", "REV", "DOC"} {
		tmpl, ok := For(kind)
		if !ok {
			t.Fatalf("For(%q) missing", kind)
		}
		if want := "docs/" + tmpl.Dir; Dirs("docs")[i] != want {
			t.Errorf("Dirs(%q)[%d] = %q, want template dir %q", "docs", i, Dirs("docs")[i], want)
		}
	}
}

// TestGatesStrictChangesOnlyApprovalGates proves the strict preset is a single
// field change, not a rewrite of the config.
func TestGatesStrictChangesOnlyApprovalGates(t *testing.T) {
	plain := defaultSkeletonConfig()
	strict := defaultSkeletonConfig()
	strict.Gates = []string{"strict"}

	var a, b model.Config
	if _, probs := yamlio.Load([]byte(renderConfig(plain)), &a); len(probs) > 0 {
		t.Fatal(probs)
	}
	if _, probs := yamlio.Load([]byte(renderConfig(strict)), &b); len(probs) > 0 {
		t.Fatal(probs)
	}
	if len(a.ApprovalGates) != 0 {
		t.Errorf("default approval_gates = %v, want none", a.ApprovalGates)
	}
	if len(b.ApprovalGates) != 1 || b.ApprovalGates[0] != "strict" {
		t.Errorf("strict approval_gates = %v, want [strict]", b.ApprovalGates)
	}
	a.ApprovalGates, b.ApprovalGates = nil, nil
	if !reflect.DeepEqual(a, b) {
		t.Errorf("--gates strict changed more than approval_gates: %+v vs %+v", a, b)
	}
}

// TestGoldenConfig pins the exact rendered bytes so a formatting change is a
// deliberate golden update.
func TestGoldenConfig(t *testing.T) {
	if got, want := renderConfig(defaultSkeletonConfig()), readGolden(t, "config.yaml"); got != want {
		t.Errorf("config golden mismatch:\n got:\n%s\nwant:\n%s", got, want)
	}
	strict := defaultSkeletonConfig()
	strict.Gates = []string{"strict"}
	if got, want := renderConfig(strict), readGolden(t, "config-strict.yaml"); got != want {
		t.Errorf("strict config golden mismatch:\n got:\n%s\nwant:\n%s", got, want)
	}
}
