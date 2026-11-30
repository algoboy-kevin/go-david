package block

import (
	"bytes"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/template"
)

func testBody() []byte { return template.AgentsBlock() }

func currentFile() []byte { return Render(CurrentTemplate, testBody()) }

func crlf(data []byte) []byte {
	return []byte(strings.ReplaceAll(string(data), "\n", "\r\n"))
}

func editInside(file []byte) []byte {
	return []byte(strings.Replace(string(file), "# Working in this repository with david",
		"# Hand-edited heading", 1))
}

func TestLocateStates(t *testing.T) {
	fenced := func(fence string) []byte {
		return []byte(fence + "\n" + Begin(1, "0000000000000000") + "\n" +
			End() + "\n" + fence + "\nlocal text\n")
	}
	tests := []struct {
		name string
		file []byte
		want State
	}{
		{"absent", []byte("local instructions\n"), StateAbsent},
		{"ok", currentFile(), StateOK},
		{"outdated", Render(0, testBody()), StateOutdated},
		{"edited", editInside(currentFile()), StateEdited},
		{"damaged begin only", []byte(Begin(1, hashBody(testBody())) + "\n"), StateDamaged},
		{"damaged two blocks", append(currentFile(), currentFile()...), StateDamaged},
		{"damaged end first", []byte(End() + "\n" + Begin(1, hashBody(testBody())) + "\n"), StateDamaged},
		{"marker in backtick fence ignored", fenced("```"), StateAbsent},
		{"marker in tilde fence ignored", fenced("~~~"), StateAbsent},
		{"outside edit stays ok", append(append([]byte("hand written prefix\n"), currentFile()...), []byte("hand written suffix\n")...), StateOK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, b := Locate(tc.file)
			if got != tc.want {
				t.Fatalf("Locate = %q, want %q (block %+v)", got, tc.want, b)
			}
			if tc.want == StateOK && !bytes.Equal(b.Body, normalise(testBody())) {
				t.Errorf("inner text = %q, want the normalised template body", b.Body)
			}
			if tc.want == StateOK && (b.Start < 0 || b.End <= b.Start || b.SpanStart < 0 || b.SpanEnd <= b.SpanStart) {
				t.Errorf("byte ranges not positive: %+v", b)
			}
		})
	}
}

// TestRenderedBlockUnderBudget pins A11's 4,000-character budget.
func TestRenderedBlockUnderBudget(t *testing.T) {
	if n := len(testBody()); n >= 4000 {
		t.Errorf("template body = %d characters, want < 4000", n)
	}
	if n := len(currentFile()); n >= 4000 {
		t.Errorf("rendered block = %d characters, want < 4000", n)
	}
}

// TestHashIsInnerTextOnly is the discrimination test for hashing the whole
// file: edits above and below the markers must not change the state.
func TestHashIsInnerTextOnly(t *testing.T) {
	file := append(append([]byte("local preface\n"), currentFile()...), []byte("local epilogue\n")...)
	if state, _ := Locate(file); state != StateOK {
		t.Fatalf("outside edit changed state to %q, want ok", state)
	}
	if got, want := Begin(CurrentTemplate, hashBody(testBody())), string(currentFile()[:strings.IndexByte(string(currentFile()), '\n')]); got != want {
		t.Errorf("begin marker = %q, want %q", got, want)
	}
}

func TestRefreshAppendBytes(t *testing.T) {
	blockBytes := currentFile()
	tests := []struct {
		name     string
		original string
		want     string
	}{
		{"no trailing newline", "local text", "local text\n\n" + string(blockBytes)},
		{"one trailing newline", "local text\n", "local text\n\n" + string(blockBytes)},
		{"already a blank line", "local text\n\n", "local text\n\n" + string(blockBytes)},
		{"empty file", "", string(blockBytes)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Refresh([]byte(tc.original), testBody(), CurrentTemplate)
			if err != nil {
				t.Fatalf("Refresh: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("appended bytes:\n got: %q\nwant: %q", got, tc.want)
			}
			if len(tc.original) > 0 && !bytes.Equal(got[:len(tc.original)], []byte(tc.original)) {
				t.Errorf("original bytes were modified: %q", got[:len(tc.original)])
			}
		})
	}
}

func TestRefreshIdempotent(t *testing.T) {
	first, err := Refresh(nil, testBody(), CurrentTemplate)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Refresh(first, testBody(), CurrentTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("second Refresh changed the bytes:\nfirst: %q\nsecond: %q", first, second)
	}
	if _, b := Locate(second); b.Template != CurrentTemplate {
		t.Errorf("template = %d, want %d", b.Template, CurrentTemplate)
	}
}

func TestRefreshOutdatedPreservesOutside(t *testing.T) {
	before := []byte("hand written above\n")
	after := []byte("hand written below\n")
	original := append(append(append([]byte(nil), before...), Render(0, testBody())...), after...)
	got, err := Refresh(original, testBody(), CurrentTemplate)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if !bytes.Equal(got[:len(before)], before) || !bytes.HasSuffix(got, after) {
		t.Errorf("bytes outside the markers changed:\n got: %q\nwant prefix %q suffix %q", got, before, after)
	}
	if !bytes.Contains(got, []byte(Begin(CurrentTemplate, hashBody(testBody())))) {
		t.Errorf("refreshed block has no current begin marker: %q", got)
	}
	if state, _ := Locate(got); state != StateOK {
		t.Errorf("refreshed state = %q, want ok", state)
	}
}

func TestRefreshEditedRefuses(t *testing.T) {
	original := editInside(currentFile())
	got, err := Refresh(original, testBody(), CurrentTemplate)
	if err == nil {
		t.Fatalf("Refresh of an edited block succeeded: %q", got)
	}
	if !bytes.Equal(original, editInside(currentFile())) {
		t.Error("Refresh mutated its input")
	}
	diff := Diff(original, Preview(original, testBody(), CurrentTemplate), "AGENTS.md")
	for _, want := range []string{"--- a/AGENTS.md", "+++ b/AGENTS.md", "-# Hand-edited heading", "+# Working in this repository with david"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff missing %q:\n%s", want, diff)
		}
	}
}

func TestRefreshDamagedRefuses(t *testing.T) {
	tests := []struct {
		name string
		file []byte
	}{
		{"begin only", []byte(Begin(1, hashBody(testBody())) + "\n")},
		{"two blocks", append(currentFile(), currentFile()...)},
		{"end before begin", []byte(End() + "\n" + Begin(1, hashBody(testBody())) + "\n")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Refresh(tc.file, testBody(), CurrentTemplate); err == nil {
				t.Fatal("Refresh of a damaged block succeeded")
			}
		})
	}
}

func TestRefreshCRLFAndBOM(t *testing.T) {
	bom := []byte{0xef, 0xbb, 0xbf}
	original := append(append([]byte(nil), bom...), crlf(currentFile())...)
	if state, _ := Locate(original); state != StateOK {
		t.Fatalf("CRLF+BOM state = %q, want ok", state)
	}
	got, err := Refresh(original, testBody(), CurrentTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Errorf("CRLF+BOM block changed:\n got: %q\nwant: %q", got, original)
	}

	appendOriginal := append(append([]byte(nil), bom...), []byte("local text\r\n")...)
	appended, err := Refresh(appendOriginal, testBody(), CurrentTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(appended, append(append([]byte(nil), bom...), []byte("local text\r\n\r\n")...)) {
		t.Errorf("BOM or CRLF preface lost: %q", appended[:40])
	}
	if !bytes.HasPrefix(appended[len(appendOriginal)+2:], []byte(Begin(CurrentTemplate, hashBody(testBody()))+"\r\n")) {
		t.Errorf("block was not written with CRLF: %q", appended[len(appendOriginal):])
	}
	state, b := Locate(appended)
	if state != StateOK || b.EOL != "\r\n" {
		t.Errorf("appended CRLF block state = %q, eol = %q", state, b.EOL)
	}
}

func TestDiffUnified(t *testing.T) {
	want := Diff([]byte("a\nold\nz\n"), []byte("a\nnew\nz\n"), "AGENTS.md")
	for _, part := range []string{"--- a/AGENTS.md\n", "+++ b/AGENTS.md\n", "@@ -1,3 +1,3 @@", "-old\n", "+new\n"} {
		if !strings.Contains(want, part) {
			t.Errorf("diff missing %q:\n%s", part, want)
		}
	}
	if got := Diff([]byte("same\n"), []byte("same\n"), "AGENTS.md"); got != "" {
		t.Errorf("identical files produced a diff: %q", got)
	}
}

// TestPreviewOfDamagedFileIsTheFile pins that a damaged block previews as
// itself: an orphan end marker used to preview as an APPEND, so the refusal
// showed a diff that would have added a second block.
func TestPreviewOfDamagedFileIsTheFile(t *testing.T) {
	damaged := []byte("intro\n<!-- david:end -->\n")
	got := Preview(damaged, testBody(), CurrentTemplate)
	if !bytes.Equal(got, damaged) {
		t.Fatalf("Preview(damaged) = %q, want the file unchanged", got)
	}
	state, _ := Locate(damaged)
	if state != StateDamaged {
		t.Fatalf("Locate(damaged) = %q, want damaged", state)
	}
}

// A marker whose attributes were corrupted must read as DAMAGED, not absent:
// reading it as absent made `init` append a second managed block beside the
// broken one, so david damaged its own file and the next check called it
// damaged anyway. Exact parsing still decides "marker"; the prefix decides
// "damage".
func TestCorruptMarkersAreDamagedNotAbsent(t *testing.T) {
	cases := map[string]string{
		"begin without attributes":  "<!-- david:begin -->\ntext\n",
		"begin with junk attribute": "<!-- david:begin template=1 sha256=zzzz -->\ntext\n",
		"begin without the arrow":   "<!-- david:begin template=1 sha256=b3ff0dd027ae0dde\ntext\n",
		"truncated end marker":      string(currentFile()) + "<!-- david:end\n",
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			if state, _ := Locate([]byte(file)); state != StateDamaged {
				t.Errorf("state = %q, want damaged", state)
			}
		})
	}
}
