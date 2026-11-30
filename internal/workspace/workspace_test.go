package workspace

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// fakeSource is an in-memory Source. It records reads but never mutates files.
type fakeSource struct {
	files map[string][]byte
	reads []string
}

func (f *fakeSource) List() ([]string, error) {
	paths := make([]string, 0, len(f.files))
	for p := range f.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}

func (f *fakeSource) Read(path string) ([]byte, error) {
	f.reads = append(f.reads, path)
	data, ok := f.files[path]
	if !ok {
		return nil, fmt.Errorf("read %s: no such file", path)
	}
	return data, nil
}

func (f *fakeSource) snapshot() map[string][]byte {
	out := make(map[string][]byte, len(f.files))
	for k, v := range f.files {
		out[k] = append([]byte(nil), v...)
	}
	return out
}

// TestFindRejectsBadDir is the regression for the parent's F3 mutant: Find must
// refuse a dir that Clean rejects, not silently fall back to the root.
func TestFindRejectsBadDir(t *testing.T) {
	src := &fakeSource{}
	for _, dir := range []string{"../x", "/etc", "a/../../x"} {
		_, err := Find(src, dir)
		if err == nil {
			t.Errorf("Find(src, %q) = nil error, want a refusal", dir)
			continue
		}
		// A bad dir must be refused as a bad dir, not reported as a missing
		// workspace: the caller needs a different fix for each.
		if errors.Is(err, ErrNotFound) {
			t.Errorf("Find(src, %q) = ErrNotFound, want a refusal naming the dir", dir)
		}
	}
}

// TestFindMissingConfigIsNotFound pins the not-found error for an empty source.
func TestFindMissingConfigIsNotFound(t *testing.T) {
	if _, err := Find(&fakeSource{}, "."); !errors.Is(err, ErrNotFound) {
		t.Errorf("Find(empty) error = %v, want ErrNotFound", err)
	}
}

func TestFindNearest(t *testing.T) {
	src := &fakeSource{files: map[string][]byte{
		".david/config.yaml":     []byte("schema_version: 1\nslug: root\ndocs_root: docs\n"),
		"sub/.david/config.yaml": []byte("schema_version: 1\nslug: sub\n"),
		"sub/deeper/x.md":        []byte("# x\n"),
	}}

	got, err := Find(src, "sub/deeper")
	if err != nil {
		t.Fatalf("Find(src, %q): error = %v, want the nested config", "sub/deeper", err)
	}
	if got.Root != "sub" {
		t.Errorf("Find(src, %q).Root = %q, want %q", "sub/deeper", got.Root, "sub")
	}
	if got.Config.Slug != "sub" {
		t.Errorf("Find(src, %q).Config.Slug = %q, want %q", "sub/deeper", got.Config.Slug, "sub")
	}

	got, err = Find(src, ".")
	if err != nil {
		t.Fatalf("Find(src, %q): error = %v, want the root config", ".", err)
	}
	if got.Root != "." {
		t.Errorf("Find(src, %q).Root = %q, want %q", ".", got.Root, ".")
	}
	if got.Config.Slug != "root" {
		t.Errorf("Find(src, %q).Config.Slug = %q, want %q", ".", got.Config.Slug, "root")
	}
}

func TestFindNotFound(t *testing.T) {
	src := &fakeSource{files: map[string][]byte{"README.md": []byte("no .david here\n")}}
	before := src.snapshot()

	got, err := Find(src, "a/b")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Find on a workspace without .david: error = %v, want ErrNotFound", err)
	}
	if got.Root != "" || !reflect.DeepEqual(got.Config, model.Config{}) {
		t.Errorf("Find on a workspace without .david returned %+v, want the zero Dir", got)
	}
	if !reflect.DeepEqual(before, src.files) {
		t.Errorf("Find wrote to the source: files changed from %v to %v", before, src.files)
	}
}

func TestFindDoesNotCreate(t *testing.T) {
	src := &fakeSource{files: map[string][]byte{"docs/PRD.md": []byte("# PRD\n")}}
	before := src.snapshot()

	if _, err := Find(src, "."); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Find on an empty source: error = %v, want ErrNotFound", err)
	}
	if !reflect.DeepEqual(before, src.files) {
		t.Errorf("Find changed the source: got %v, want %v", src.files, before)
	}
	if len(src.files) != len(before) {
		t.Errorf("Find changed the file count: got %d, want %d", len(src.files), len(before))
	}
}

func TestFindReportsConfigProblems(t *testing.T) {
	src := &fakeSource{files: map[string][]byte{
		"sub/.david/config.yaml": []byte("schema_version: 0\n"),
	}}
	got, err := Find(src, "sub")
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("Find over an invalid config: error = %v, want *ConfigError", err)
	}
	if len(ce.Problems) == 0 {
		t.Errorf("*ConfigError.Problems is empty, want the schema_version fault")
	}
	if got.Root != "sub" {
		t.Errorf("Find over an invalid config: Root = %q, want %q", got.Root, "sub")
	}
}

func TestLoadConfig(t *testing.T) {
	const valid = `schema_version: 1
slug: go-david
name: david
docs_root: docs
release_branch: development
active_card_statuses:
  todo: Todo
  in progress: "In Progress"
approval_gates:
  - owner
  - review
phases:
  - 1.0
agents_md: AGENTS.md
`

	tests := []struct {
		name string
		data string
		want []string // expected problem fields, sorted
	}{
		{
			name: "valid",
			data: valid,
		},
		{
			name: "default docs_root",
			data: "schema_version: 1\n",
		},
		{
			name: "schema_version zero",
			data: "schema_version: 0\ndocs_root: docs\n",
			want: []string{"schema_version"},
		},
		{
			name: "docs_root parent",
			data: "schema_version: 1\ndocs_root: ../x\n",
			want: []string{"docs_root"},
		},
		{
			name: "docs_root absolute",
			data: "schema_version: 1\ndocs_root: /etc\n",
			want: []string{"docs_root"},
		},
		{
			name: "status value not a string",
			data: "schema_version: 1\nactive_card_statuses:\n  todo: 3\n",
			want: []string{"active_card_statuses.todo"},
		},
		{
			name: "three faults",
			data: "schema_version: 0\ndocs_root: ../x\nactive_card_statuses:\n  todo: 3\n",
			want: []string{"active_card_statuses.todo", "docs_root", "schema_version"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, probs := LoadConfig([]byte(tc.data))
			var fields []string
			for _, p := range probs {
				if p.Path != ConfigPath {
					t.Errorf("problem path = %q, want %q", p.Path, ConfigPath)
				}
				if p.Message == "" || p.Fix == "" {
					t.Errorf("problem %+v: message and fix must both be set", p)
				}
				fields = append(fields, p.Field)
			}
			sort.Strings(fields)
			if !reflect.DeepEqual(fields, tc.want) {
				t.Fatalf("problem fields = %v, want %v (problems: %v)", fields, tc.want, probs)
			}
			if len(tc.want) > 0 {
				return
			}
			if cfg.SchemaVersion != 1 {
				t.Errorf("SchemaVersion = %d, want 1", cfg.SchemaVersion)
			}
			if cfg.DocsRoot != "docs" {
				t.Errorf("DocsRoot = %q, want %q", cfg.DocsRoot, "docs")
			}
			if tc.name == "valid" {
				if cfg.Slug != "go-david" || cfg.Name != "david" || cfg.ReleaseBranch != "development" || cfg.AgentsMD != "AGENTS.md" {
					t.Errorf("scalar fields = %+v, want the values from the config", cfg)
				}
				want := map[string]string{"todo": "Todo", "in progress": "In Progress"}
				if !reflect.DeepEqual(cfg.ActiveCardStatuses, want) {
					t.Errorf("ActiveCardStatuses = %v, want %v", cfg.ActiveCardStatuses, want)
				}
				if !reflect.DeepEqual(cfg.ApprovalGates, []string{"owner", "review"}) {
					t.Errorf("ApprovalGates = %v, want [owner review]", cfg.ApprovalGates)
				}
				if !reflect.DeepEqual(cfg.Phases, []string{"1.0"}) {
					t.Errorf("Phases = %v, want [1.0]", cfg.Phases)
				}
			}
		})
	}
}

// TestLoadConfigAcceptsRequiredSections pins that the config key added for PRD
// requirement 27 never makes the flat config parser refuse the file: block
// style, flow style and a nested list must all load with zero problems. A
// config validate accepts but Find refuses would make every verb exit 2 on a
// workspace whose only fault is an optional key.
func TestLoadConfigAcceptsRequiredSections(t *testing.T) {
	const base = `schema_version: 1
slug: demo
name: Demo
docs_root: docs
release_branch: main
active_card_statuses: {}
approval_gates: []
phases: []
agents_md: AGENTS.md
`
	cases := []struct {
		name string
		key  string
	}{
		{"block map", "required_sections:\n  R: [Statement]\n"},
		{"block map nested list", "required_sections:\n  R:\n    - Statement\n    - Rationale\n"},
		{"flow map", "required_sections: {R: [Statement], F: [Outcome]}\n"},
		{"two kinds nested", "required_sections:\n  R:\n    - Statement\n  F:\n    - Outcome\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, probs := LoadConfig([]byte(base + tc.key))
			if len(probs) != 0 {
				t.Fatalf("LoadConfig problems = %v, want none", probs)
			}
			if cfg.SchemaVersion != 1 {
				t.Errorf("SchemaVersion = %d, want 1", cfg.SchemaVersion)
			}
			if len(cfg.RequiredSections) == 0 {
				t.Fatalf("RequiredSections = %v, want the decoded map", cfg.RequiredSections)
			}
			if tc.name == "block map nested list" {
				want := map[string][]string{"R": {"Statement", "Rationale"}}
				if !reflect.DeepEqual(cfg.RequiredSections, want) {
					t.Errorf("RequiredSections = %v, want %v", cfg.RequiredSections, want)
				}
			}
		})
	}
}
