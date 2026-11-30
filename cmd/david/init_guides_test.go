package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/block"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/template"
)

var _ source.Source = guideSource{}

func TestGuideStampEqualsBlock(t *testing.T) {
	// The guide stamp mirrors block.Begin/End/hashBody without importing block
	// (block's own test imports template). Prove the two renderings agree.
	for _, name := range template.GuideNames() {
		stamped, ok := template.Guide(name)
		if !ok {
			t.Fatalf("Guide(%q) missing", name)
		}
		body := template.GuideBody(stamped)
		want := block.Render(block.CurrentTemplate, body)
		if !bytes.Equal(stamped, want) {
			t.Fatalf("Guide(%q) stamp differs from block.Render:\n got %.120q\nwant %.120q", name, stamped, want)
		}
		if template.GuideTemplateVersion != block.CurrentTemplate {
			t.Fatalf("GuideTemplateVersion = %d, block.CurrentTemplate = %d", template.GuideTemplateVersion, block.CurrentTemplate)
		}
		if template.GuideHash(body) != template.GuideStampHash(stamped) {
			t.Fatalf("Guide(%q) hash disagrees with its marker", name)
		}
	}
}

func blockStamp(body []byte) []byte {
	return block.Render(block.CurrentTemplate-1, body)
}

// guideSource is the in-memory Source used to exercise check's guide adapter
// without a filesystem. It implements the same interface as fsSource.
type guideSource struct{ files map[string][]byte }

func (g guideSource) List() ([]string, error) {
	list := make([]string, 0, len(g.files))
	for p := range g.files {
		list = append(list, p)
	}
	sort.Strings(list)
	return list, nil
}

func (g guideSource) Read(p string) ([]byte, error) {
	if b, ok := g.files[p]; ok {
		return b, nil
	}
	return nil, os.ErrNotExist
}

func sourceOfGuides(t *testing.T, root string) guideSource {
	t.Helper()
	files := make(map[string][]byte)
	for _, name := range template.GuideNames() {
		p := path.Join(template.GuideDir, name)
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		files[p] = b
	}
	return guideSource{files: files}
}

func guideHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	for _, name := range template.GuideNames() {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path.Join(template.GuideDir, name))))
		if err != nil {
			t.Fatalf("hash %s: %v", name, err)
		}
		sum := sha256.Sum256(b)
		out[name] = hex.EncodeToString(sum[:])
	}
	return out
}

func TestInitGuidesAbsentOnly(t *testing.T) {
	root := t.TempDir()
	var first bytes.Buffer
	created, skipped, err := initGuides(root, false, &first)
	if err != nil {
		t.Fatalf("first initGuides: %v", err)
	}
	if created != 3 || skipped != 0 {
		t.Fatalf("first run = %d created, %d skipped, want 3, 0", created, skipped)
	}
	wantLines := "create  .david/guides/items.md\ncreate  .david/guides/reviews.md\ncreate  .david/guides/workflow.md\n"
	if first.String() != wantLines {
		t.Fatalf("first stdout = %q, want %q", first.String(), wantLines)
	}
	before := guideHashes(t, root)
	t.Logf("after first init: %v", before)

	var second bytes.Buffer
	created, skipped, err = initGuides(root, false, &second)
	if err != nil {
		t.Fatalf("second initGuides: %v", err)
	}
	if created != 0 || skipped != 3 {
		t.Fatalf("second run = %d created, %d skipped, want 0, 3", created, skipped)
	}
	wantSkip := "skip  .david/guides/items.md\nskip  .david/guides/reviews.md\nskip  .david/guides/workflow.md\n"
	if second.String() != wantSkip {
		t.Fatalf("second stdout = %q, want %q", second.String(), wantSkip)
	}
	if after := guideHashes(t, root); !mapEqual(before, after) {
		t.Fatalf("second run modified a guide: before %v, after %v", before, after)
	} else {
		t.Logf("after second init: %v", after)
	}

	// A hand-edited guide must survive a third run byte-for-byte: init's rule
	// is absent-only, not refresh.
	itemPath := filepath.Join(root, filepath.FromSlash(path.Join(template.GuideDir, "items.md")))
	edited := []byte("# Items\n\nhand edited\n")
	if err := os.WriteFile(itemPath, edited, 0o644); err != nil {
		t.Fatalf("hand edit: %v", err)
	}
	before = guideHashes(t, root)
	var third bytes.Buffer
	created, skipped, err = initGuides(root, false, &third)
	if err != nil {
		t.Fatalf("third initGuides: %v", err)
	}
	if created != 0 || skipped != 3 {
		t.Fatalf("third run = %d created, %d skipped, want 0, 3", created, skipped)
	}
	if after := guideHashes(t, root); !mapEqual(before, after) {
		t.Fatalf("third run overwrote the hand-edited guide: before %v, after %v", before, after)
	}
	found := checkGuideDrift(sourceOfGuides(t, root))
	if len(found) != 1 || found[0].Code != "guide_outdated" || found[0].Ref != "items.md" ||
		found[0].File != ".david/guides/items.md" || string(found[0].Severity) != "warning" {
		t.Fatalf("drift after hand edit = %+v, want one guide_outdated warning for items.md", found)
	}
}

func TestInitGuidesPreviewWritesNothing(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	created, skipped, err := initGuides(root, true, &out)
	if err != nil {
		t.Fatalf("preview initGuides: %v", err)
	}
	if created != 0 || skipped != 0 {
		t.Fatalf("preview = %d created, %d skipped, want 0, 0", created, skipped)
	}
	if !strings.Contains(out.String(), "create  .david/guides/workflow.md\n") {
		t.Fatalf("preview stdout = %q, want create lines", out.String())
	}
	if _, err := os.Lstat(filepath.Join(root, ".david", "guides")); !os.IsNotExist(err) {
		t.Fatalf("preview created .david/guides (stat error %v)", err)
	}
}

func TestCheckGuideDriftGolden(t *testing.T) {
	fresh := make(map[string][]byte)
	for _, name := range template.GuideNames() {
		b, ok := template.Guide(name)
		if !ok {
			t.Fatalf("Guide(%q) missing", name)
		}
		fresh[path.Join(template.GuideDir, name)] = b
	}
	oldBody := []byte("# Items\n\nold\n")
	handEdit := bytes.Replace(fresh[".david/guides/reviews.md"], []byte("# Reviews"), []byte("# Rewievs"), 1)
	if bytes.Equal(handEdit, fresh[".david/guides/reviews.md"]) {
		t.Fatal("hand-edit fixture did not change the body")
	}
	wantHash := func(b []byte) string {
		return template.GuideHash(template.GuideBody(b))
	}
	line := func(ref, got, want string) string {
		return fmt.Sprintf("warning  guide_outdated  %s  guide hash %s does not match embedded %s  restore .david/guides/%s from this david release; init writes guides only when absent", ref, got, want, ref)
	}

	cases := []struct {
		name  string
		files map[string][]byte
		want  []string
	}{
		{"fresh", fresh, nil},
		{"outdated", withFile(fresh, "items.md", blockStamp(oldBody)), []string{
			line("items.md", wantHash(blockStamp(oldBody)), wantHash(fresh[".david/guides/items.md"])),
		}},
		{"hand edited", withFile(fresh, "reviews.md", handEdit), []string{
			line("reviews.md", wantHash(handEdit), wantHash(fresh[".david/guides/reviews.md"])),
		}},
		// Absence is not drift (see template.GuideOutdated): the golden-run
		// workspace may predate the guides, and check stays silent about files
		// the user never had.
		{"deleted is not drift", withoutFile(fresh, "workflow.md"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkGuideDrift(guideSource{files: tc.files})
			lines := make([]string, 0, len(got))
			for _, f := range got {
				lines = append(lines, checkLine(f))
			}
			if !reflectEqual(lines, tc.want) {
				t.Fatalf("findings = %q, want %q", lines, tc.want)
			}
		})
	}
}

func withFile(in map[string][]byte, name string, data []byte) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for k, v := range in {
		out[k] = append([]byte(nil), v...)
	}
	out[path.Join(template.GuideDir, name)] = data
	return out
}

func withoutFile(in map[string][]byte, name string) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for k, v := range in {
		out[k] = append([]byte(nil), v...)
	}
	delete(out, path.Join(template.GuideDir, name))
	return out
}

func reflectEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mapEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
