package yamlio

import (
	"bytes"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		front    string
		body     string
		hasFront bool
		wantErr  bool
	}{
		{
			name:  "no front matter",
			data:  []byte("id: R14\nphase: v0.2\n"),
			front: "id: R14\nphase: v0.2\n",
		},
		{
			name:     "front matter with body",
			data:     []byte("---\nid: R14\n---\nhello\n"),
			front:    "id: R14\n",
			body:     "hello\n",
			hasFront: true,
		},
		{
			name:     "front matter with empty body",
			data:     []byte("---\nid: R14\n---\n"),
			front:    "id: R14\n",
			hasFront: true,
		},
		{
			name:     "closing marker is the last line",
			data:     []byte("---\nid: R14\n---"),
			front:    "id: R14\n",
			hasFront: true,
		},
		{
			name:     "body contains a --- line",
			data:     []byte("---\nid: R14\n---\nintro\n---\nmore\n"),
			front:    "id: R14\n",
			body:     "intro\n---\nmore\n",
			hasFront: true,
		},
		{
			name:     "CRLF body preserved byte for byte",
			data:     []byte("---\r\nid: R14\r\n---\r\nline1\r\nline2\r\n"),
			front:    "id: R14\r\n",
			body:     "line1\r\nline2\r\n",
			hasFront: true,
		},
		{
			name:     "leading BOM stripped",
			data:     append([]byte{0xEF, 0xBB, 0xBF}, []byte("---\nid: R14\n---\nhello\n")...),
			front:    "id: R14\n",
			body:     "hello\n",
			hasFront: true,
		},
		{
			name:    "file cap breach",
			data:    append(append([]byte("id: R14\n"), bytes.Repeat([]byte("x"), MaxFileBytes)...), '\n'),
			wantErr: true,
		},
		{
			name:    "front matter cap breach",
			data:    append(append([]byte("---\n"), bytes.Repeat([]byte("x"), MaxFrontMatterBytes+1)...), []byte("\n---\n")...),
			wantErr: true,
		},
		{
			name:    "invalid UTF-8",
			data:    []byte{'i', 'd', ':', ' ', 0xff, '\n'},
			wantErr: true,
		},
		{
			name:    "NUL byte",
			data:    []byte{'i', 'd', ':', ' ', 0x00, '\n'},
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Split(tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Split() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Split() unexpected error: %v", err)
			}
			if string(got.Front) != tc.front {
				t.Errorf("Front = %q, want %q", got.Front, tc.front)
			}
			if got.Body != tc.body {
				t.Errorf("Body = %q, want %q", got.Body, tc.body)
			}
			if got.HasFront != tc.hasFront {
				t.Errorf("HasFront = %v, want %v", got.HasFront, tc.hasFront)
			}
		})
	}
}

type trapReq struct {
	ID        string `yaml:"id"`
	Phase     string `yaml:"phase"`
	Blocked   bool   `yaml:"blocked"`
	Statement string `yaml:"statement"`
}

func TestDecodeTraps(t *testing.T) {
	tests := []struct {
		name  string
		yaml  string
		check func(t *testing.T, p Problems, r trapReq)
	}{
		{
			name: "01-unknown-field",
			yaml: "id: R1\nstatment: hi\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				assertField(t, p, "statment")
				assertFix(t, p, "statment", `remove or rename "statment"`)
			},
		},
		{
			name: "02-duplicate-key",
			yaml: "id: R1\nid: R2\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				assertField(t, p, "id")
				assertFix(t, p, "id", `remove the duplicate key "id"`)
			},
		},
		{
			name: "03-unquoted-no",
			yaml: "id: R1\nblocked: no\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				assertField(t, p, "blocked")
				assertFix(t, p, "blocked", `quote "no" as "no"`)
				if r.Blocked {
					t.Errorf("Blocked = true, want the plain scalar to stay rejected")
				}
			},
		},
		{
			name: "04-tab-indent",
			yaml: "id: R1\n\tstatement: hi\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				if len(p) == 0 {
					t.Fatal("got no problems, want a tab-indentation problem")
				}
				assertFixFragment(t, p, "line 2")
			},
		},
		{
			name: "05-anchor-alias",
			yaml: "id: R1\nstatement: &a hi\nblocked: *a\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				if len(p) == 0 {
					t.Fatal("got no problems, want an alias/anchor problem")
				}
				var all strings.Builder
				for _, prob := range p {
					all.WriteString(prob.Message)
					all.WriteString(" ")
				}
				got := all.String()
				if !strings.Contains(got, `alias "a"`) {
					t.Errorf("no problem names the alias: problems = %v", p)
				}
				if !strings.Contains(got, `anchor "a"`) {
					t.Errorf("no problem names the anchor: problems = %v", p)
				}
			},
		},
		{
			name: "06-unquoted-1.10",
			yaml: "id: R1\nphase: 1.10\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				assertField(t, p, "phase")
				assertFix(t, p, "phase", `quote "1.10" so it stays a string`)
				if r.Phase != "1.10" {
					t.Errorf("Phase = %q, want %q (library value must be preserved)", r.Phase, "1.10")
				}
			},
		},
		{
			name: "07-date-like",
			yaml: "id: R1\nphase: 2026-11-30\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				if len(p) != 0 {
					t.Fatalf("got %d problems, want none: %v", len(p), p)
				}
				if r.Phase != "2026-11-30" {
					t.Errorf("Phase = %q, want %q", r.Phase, "2026-11-30")
				}
			},
		},
		{
			name: "08-top-level-list",
			yaml: "- id: R1\n",
			check: func(t *testing.T, p Problems, r trapReq) {
				if len(p) == 0 {
					t.Fatal("got no problems, want a non-mapping-root problem")
				}
				assertFixFragment(t, p, "the file must be a mapping")
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var r trapReq
			p := Decode(Doc{Front: []byte(tc.yaml)}, &r)
			tc.check(t, p, r)
		})
	}
}

func assertField(t *testing.T, p Problems, field string) {
	t.Helper()
	for _, prob := range p {
		if prob.Field == field {
			return
		}
	}
	t.Errorf("no problem names field %q: problems = %v", field, p)
}

func assertFix(t *testing.T, p Problems, field, fix string) {
	t.Helper()
	for _, prob := range p {
		if prob.Field == field && prob.Fix == fix {
			return
		}
	}
	t.Errorf("field %q has no fix %q: problems = %v", field, fix, p)
}

func assertFixFragment(t *testing.T, p Problems, fragment string) {
	t.Helper()
	for _, prob := range p {
		if strings.Contains(prob.Fix, fragment) {
			return
		}
	}
	t.Errorf("no fix contains %q: problems = %v", fragment, p)
}

func TestDecodeCollectsEveryProblem(t *testing.T) {
	doc := Doc{Front: []byte("id: R1\nstatment: oops\nblocked: no\nphase: 1.10\n")}
	var r trapReq
	p := Decode(doc, &r)
	sort.Stable(p)
	wantFields := []string{"blocked", "phase", "statment"}
	if len(p) != len(wantFields) {
		t.Fatalf("got %d problems, want %d: %v", len(p), len(wantFields), p)
	}
	for i, field := range wantFields {
		if p[i].Field != field {
			t.Errorf("problem %d field = %q, want %q (problems = %v)", i, p[i].Field, field, p)
		}
	}
}

func TestReservedWords(t *testing.T) {
	want := []string{"y", "yes", "n", "no", "on", "off"}
	got := ReservedWords()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReservedWords() = %v, want %v", got, want)
	}
	for _, s := range []string{"NO", "Yes", "y", "ON"} {
		if !IsReservedWord(s) {
			t.Errorf("IsReservedWord(%q) = false, want true", s)
		}
	}
	// "true" and "false" are real YAML booleans, not YAML-1.1 words: a bool
	// field must accept them. A3 names only the six words above.
	for _, s := range []string{"nope", "", "2026-11-30", "1.10", "true", "false", "TRUE"} {
		if IsReservedWord(s) {
			t.Errorf("IsReservedWord(%q) = true, want false", s)
		}
	}
}

// TestLoadMultiWordFields is the regression for the defect the parent found:
// every snake_case field must decode. The model structs carry json tags only,
// so without a matching yaml tag KnownFields rejects state_reason,
// blocked_reason, evidence_level and the rest.
func TestLoadMultiWordFields(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"state_reason", "id: R14\nstate: draft\nstate_reason: ok\n"},
		{"superseded_by", "id: R14\nstate: dropped\nsuperseded_by: R15\n"},
		{"blocked_reason", "id: R14\nblocked: false\nblocked_reason: later\n"},
		{"evidence_level", "id: R14\nstate: draft\ncriteria:\n  - id: R14.1\n    text: t\n    state: passed\n    evidence: x -- a.md:1\n    evidence_level: unit\n"},
		{"optional_needs", "id: F8\ntitle: t\nlayer: core\nstate: planned\nneeds: []\noptional_needs: [F5]\nspecs: []\nrequirements: []\npaths: []\nblocked: false\nbody: b\n"},
	}
	for _, tc := range cases {
		var r model.Requirement
		if strings.HasPrefix(tc.src, "id: F8") {
			var f model.Feature
			_, p := Load([]byte(tc.src), &f)
			if len(p) != 0 {
				t.Errorf("%s: %d problems, want 0: %v", tc.name, len(p), p)
			}
			continue
		}
		_, p := Load([]byte(tc.src), &r)
		if len(p) != 0 {
			t.Errorf("%s: %d problems, want 0: %v", tc.name, len(p), p)
		}
	}
}

// TestLoadTrueBoolean is the other half: `blocked: true` is valid YAML and
// must load. The reserved-word check applies to the six YAML-1.1 words only.
func TestLoadTrueBoolean(t *testing.T) {
	var r model.Requirement
	_, p := Load([]byte("id: R14\nblocked: true\n"), &r)
	if len(p) != 0 {
		t.Errorf("blocked: true gave %d problems, want 0: %v", len(p), p)
	}
	if !r.Blocked {
		t.Errorf("blocked = false, want true")
	}
	// A YAML-1.1 word in a string field is still rejected.
	var r2 model.Requirement
	_, p2 := Load([]byte("id: R14\nstate: draft\nstate_reason: y\n"), &r2)
	if len(p2) != 1 || p2[0].Field != "state_reason" {
		t.Errorf("state_reason: y gave %v, want one problem on state_reason", p2)
	}
}

// TestCapsArePinned pins the two safety caps to their specified numbers. The
// cap-breach cases in TestSplit build their over-limit data from the constants,
// so raising a constant would make those cases grow with it and never fail.
// A3 and PRD 14 fix the values: 1 MiB per file, 64 KiB of front matter.
func TestCapsArePinned(t *testing.T) {
	if MaxFileBytes != 1<<20 {
		t.Errorf("MaxFileBytes = %d, want %d (1 MiB)", MaxFileBytes, 1<<20)
	}
	if MaxFrontMatterBytes != 64<<10 {
		t.Errorf("MaxFrontMatterBytes = %d, want %d (64 KiB)", MaxFrontMatterBytes, 64<<10)
	}
	// A file one byte under the cap must load; one byte over must not.
	under := append(append([]byte("id: R1\n"), bytes.Repeat([]byte("x"), MaxFileBytes-8)...), '\n')
	if len(under) != MaxFileBytes {
		t.Fatalf("test data is %d bytes, want exactly MaxFileBytes", len(under))
	}
	if _, err := Split(under); err != nil {
		t.Errorf("Split(%d bytes) errored, want it to load: %v", len(under), err)
	}
	over := append(append([]byte("id: R1\n"), bytes.Repeat([]byte("x"), MaxFileBytes-7)...), '\n')
	if _, err := Split(over); err == nil {
		t.Errorf("Split(%d bytes) loaded, want a cap error", len(over))
	}
}

func TestLoadRoundTrip(t *testing.T) {
	const body = "## Notes\n\nByte-for-byte body.\n"
	src := "---\n" +
		"id: R14\n" +
		"title: Reconnect\n" +
		"priority: must\n" +
		"phase: 2026-11-30\n" +
		"state: approved\n" +
		"features:\n  - F8\n" +
		"criteria:\n  - id: R14.1\n    text: Reconnect works\n    state: not_run\n" +
		"---\n" + body

	var req model.Requirement
	d, problems := Load([]byte(src), &req)
	if len(problems) != 0 {
		t.Fatalf("Load() returned problems: %v", problems)
	}
	if !d.HasFront {
		t.Error("HasFront = false, want true")
	}
	if d.Body != body {
		t.Errorf("Doc.Body = %q, want %q", d.Body, body)
	}
	req.Body = d.Body
	if req.Body != body {
		t.Errorf("Requirement.Body = %q, want %q", req.Body, body)
	}
	if req.ID != "R14" || req.Title != "Reconnect" || req.Phase != "2026-11-30" || req.State != model.ReqApproved {
		t.Errorf("loaded requirement fields are wrong: %+v", req)
	}
	if len(req.Features) != 1 || req.Features[0] != "F8" {
		t.Errorf("Features = %v, want [F8]", req.Features)
	}
	if len(req.Criteria) != 1 || req.Criteria[0].ID != "R14.1" || req.Criteria[0].State != model.CritNotRun {
		t.Errorf("Criteria = %+v, want one R14.1 not_run criterion", req.Criteria)
	}

	// The loader must not need a new field on model.Requirement to work, and a
	// field added for another reason must still carry both tags or the loader
	// silently skips it. A pinned field COUNT only broke when legitimate fields
	// landed (the approval ref), so this checks the property instead.
	typ := reflect.TypeOf(model.Requirement{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Tag.Get("json") == "" || f.Tag.Get("yaml") == "" {
			t.Errorf("model.Requirement.%s is missing a json or yaml tag", f.Name)
		}
	}
}
