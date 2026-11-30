package workspace

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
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
  in_progress: active
  todo: active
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
				want := map[string]string{"in_progress": "active", "todo": "active"}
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

// TestLoadConfigRejectsUnknownKey pins KnownFields(true): the flat parser
// silently accepted extra keys, so a typo such as docs_rot changed nothing.
func TestLoadConfigRejectsUnknownKey(t *testing.T) {
	cfg, probs := LoadConfig([]byte("schema_version: 1\ndocs_rot: docs\n"))
	if len(probs) == 0 {
		t.Fatalf("LoadConfig with an unknown key: problems = %v, want one naming docs_rot", probs)
	}
	found := false
	for _, p := range probs {
		if p.Field == "docs_rot" && strings.Contains(p.Message, "docs_rot") && p.Fix != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("LoadConfig with an unknown key: problems = %v, want a fix-carrying problem on docs_rot", probs)
	}
	if cfg.SchemaVersion != 1 {
		t.Errorf("SchemaVersion = %d, want 1 even when another key is unknown", cfg.SchemaVersion)
	}
}

// TestLoadConfigDecodeText pins the wording chosen for each yaml.v3 failure:
// project wording for the three invariant keys and tabs, library wording for
// unknown keys, duplicates and generic syntax errors. Every problem still
// carries ConfigPath, a dotted key where one exists, and a fix.
func TestLoadConfigDecodeText(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		field   string
		want    string
		fixWant string // when set, the matching problem's Fix must contain this
	}{
		{"quoted version", "schema_version: \"1\"\n", "schema_version", `"1" is not an integer`, ""},
		{"version list", "schema_version: [1]\n", "schema_version", "is not an integer", ""},
		{"docs_root list", "schema_version: 1\ndocs_root:\n  - x\n", "docs_root", "must be a relative path string", ""},
		{"status int", "schema_version: 1\nactive_card_statuses:\n  todo: 3\n", "active_card_statuses.todo", "must be a non-empty string", "quote the status name"},
		{"status plain no", "schema_version: 1\nactive_card_statuses:\n  todo: no\n", "active_card_statuses.todo", "must be a non-empty string", "quote the status name"},
		{"status empty", "schema_version: 1\nactive_card_statuses:\n  todo: \"\"\n", "active_card_statuses.todo", "must be a non-empty string", "give the card status a name"},
		{"duplicate key", "schema_version: 1\nslug: a\nslug: b\n", "slug", `mapping key "slug" already defined`, "remove the duplicate key"},
		{"unknown key", "schema_version: 1\ndocs_rot: docs\n", "docs_rot", "docs_rot", "remove or rename"},
		{"tab indent", "schema_version: 1\nactive_card_statuses:\n	todo: Todo\n", "", "tab indentation is not allowed", ""},
		{"bad flow syntax", "schema_version: 1\nslug: [unclosed\n", "", "did not find expected ',' or ']'", ""},
		{"top-level list", "- a\n- b\n", "", "cannot unmarshal", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, probs := LoadConfig([]byte(tc.data))
			if len(probs) == 0 {
				t.Fatalf("LoadConfig problems = none, want a problem containing %q", tc.want)
			}
			found := false
			for _, p := range probs {
				if p.Path != ConfigPath || p.Fix == "" {
					t.Errorf("problem %+v: want Path %q and a non-empty Fix", p, ConfigPath)
				}
				if p.Field == tc.field && strings.Contains(p.Message, tc.want) {
					found = true
					if tc.fixWant != "" && !strings.Contains(p.Fix, tc.fixWant) {
						t.Errorf("problem %+v: Fix = %q, want it to contain %q", p, p.Fix, tc.fixWant)
					}
				}
			}
			if !found {
				t.Fatalf("LoadConfig problems = %v, want field %q with message containing %q", probs, tc.field, tc.want)
			}
		})
	}
}

// TestLoadConfigYAMLDecisions records the measured outcome for YAML structures
// the old flat parser handled by accident. Multi-document files are refused;
// an empty file is a missing schema_version (the "too old" refusal); anchors
// and aliases decode with the library's default behaviour.
func TestLoadConfigYAMLDecisions(t *testing.T) {
	const alias = "schema_version: 1\ndocs_root: &d docs\nslug: *d\n"
	if _, probs := LoadConfig([]byte(alias)); len(probs) != 0 {
		t.Errorf("anchor/alias config problems = %v, want none (yaml.v3 default)", probs)
	}

	const multi = "schema_version: 1\n---\nschema_version: 2\n"
	_, probs := LoadConfig([]byte(multi))
	if len(probs) == 0 {
		t.Fatalf("multi-document config problems = none, want a refusal")
	}
	if !strings.Contains(fmt.Sprint(probs), "one YAML document") {
		t.Errorf("multi-document config problems = %v, want the one-document message", probs)
	}

	_, probs = LoadConfig(nil)
	if len(probs) != 1 || probs[0].Field != "schema_version" || !strings.Contains(probs[0].Message, "too old") {
		t.Errorf("empty config problems = %v, want one schema_version too-old problem", probs)
	}
}

// active_card_statuses maps a tracker status to the word active or inactive.
// The vocabulary is enforced where the config is read, so `check`, `sync` and
// `next` cannot disagree about what "active" means; a display name is a config
// error with a fix, not a silently inactive card.
func TestLoadConfigRefusesAWordOutsideTheMappingVocabulary(t *testing.T) {
	cfg, probs := LoadConfig([]byte("schema_version: 1\nactive_card_statuses:\n  ready: \"In Progress\"\n  todo: active\n"))
	if len(probs) == 0 {
		t.Fatalf("LoadConfig accepted a display-name mapping; cfg.ActiveCardStatuses = %v", cfg.ActiveCardStatuses)
	}
	found := false
	for _, p := range probs {
		if p.Field == "active_card_statuses.ready" && strings.Contains(p.Message, "not a mapping word") && p.Fix != "" {
			found = true
		}
	}
	if !found {
		t.Errorf("problems = %v, want one on active_card_statuses.ready with a fix", probs)
	}
}
