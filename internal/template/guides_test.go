package template

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

func freshGuides(t *testing.T) map[string][]byte {
	t.Helper()
	out := make(map[string][]byte)
	for _, name := range GuideNames() {
		b, ok := Guide(name)
		if !ok {
			t.Fatalf("Guide(%q) not found", name)
		}
		out[name] = b
	}
	return out
}

func copyGuides(in map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for k, v := range in {
		out[k] = append([]byte(nil), v...)
	}
	return out
}

// stampedGuide renders one guide with an arbitrary template number, so a test
// can supply an older stamp without changing the shipped template.
func stampedGuide(template int, body []byte) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "%s%d sha256=%s -->\n", guideBeginPrefix, template, GuideHash(body))
	out.Write(guideNormalise(body))
	fmt.Fprintln(&out, guideEndMarker)
	return out.Bytes()
}

func TestGuideNames(t *testing.T) {
	want := []string{"items.md", "reviews.md", "workflow.md"}
	got := GuideNames()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GuideNames() = %v, want %v", got, want)
	}
	got[0] = "mutated"
	if GuideNames()[0] != "items.md" {
		t.Fatal("GuideNames leaked its backing slice")
	}
	if _, ok := Guide("notes.md"); ok {
		t.Fatal("Guide accepted an unknown name")
	}
}

func TestGuideStampConvention(t *testing.T) {
	for _, name := range GuideNames() {
		stamped, ok := Guide(name)
		if !ok {
			t.Fatalf("Guide(%q) not found", name)
		}
		first, _, _ := bytes.Cut(stamped, []byte("\n"))
		if !bytes.HasPrefix(first, []byte(fmt.Sprintf("%s%d sha256=", guideBeginPrefix, GuideTemplateVersion))) ||
			!bytes.HasSuffix(first, []byte(" -->")) {
			t.Fatalf("Guide(%q) begin marker = %q", name, first)
		}
		if GuideTemplateVersion != 1 {
			t.Fatalf("GuideTemplateVersion = %d, want the block's value 1", GuideTemplateVersion)
		}
		hash := GuideStampHash(stamped)
		if len(hash) != guideHashLength {
			t.Fatalf("Guide(%q) hash = %q, want 16 lowercase hex characters", name, hash)
		}
		wantBody, err := guideFiles.ReadFile("guides/" + name)
		if err != nil {
			t.Fatalf("read embedded %s: %v", name, err)
		}
		body := GuideBody(stamped)
		if !bytes.Equal(body, wantBody) {
			t.Fatalf("Guide(%q) body differs from the embedded bytes", name)
		}
		if got := GuideHash(body); got != hash {
			t.Fatalf("Guide(%q) GuideHash = %s, marker says %s", name, got, hash)
		}
		if !bytes.HasSuffix(stamped, []byte(guideEndMarker+"\n")) {
			t.Fatalf("Guide(%q) is not closed by %q", name, guideEndMarker)
		}
	}
}

func TestGuideBodyUnstamped(t *testing.T) {
	raw := []byte("# Notes\n\nno stamp here\n")
	if got := GuideBody(raw); !bytes.Equal(got, raw) {
		t.Fatalf("GuideBody(unstamped) = %q, want the whole file", got)
	}
}

func TestGuideOutdated(t *testing.T) {
	fresh := freshGuides(t)
	oldBody := []byte("# Items\n\nold body\n")
	older := stampedGuide(GuideTemplateVersion-1, oldBody)
	edited := bytes.Replace(fresh["reviews.md"], []byte("# Reviews"), []byte("# Rewievs"), 1)
	if bytes.Equal(edited, fresh["reviews.md"]) {
		t.Fatal("hand-edit fixture did not change the body")
	}
	crlf := make(map[string][]byte)
	for n, b := range fresh {
		crlf[n] = bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n"))
	}
	deleted := copyGuides(fresh)
	delete(deleted, "workflow.md")
	withOld := copyGuides(fresh)
	withOld["items.md"] = older
	withEdit := copyGuides(fresh)
	withEdit["reviews.md"] = edited
	withUnknown := copyGuides(fresh)
	withUnknown["notes.md"] = []byte("not a guide\n")
	allStale := map[string][]byte{
		"workflow.md": older,
		"reviews.md":  edited,
		"items.md":    older,
	}

	wantHash := func(name string) string {
		return GuideHash(GuideBody(fresh[name]))
	}
	tests := []struct {
		name  string
		files map[string][]byte
		want  []GuideDrift
	}{
		{"fresh", fresh, nil},
		{"crlf is normalised", crlf, nil},
		{"older template", withOld, []GuideDrift{{Name: "items.md", WantHash: wantHash("items.md"), GotHash: GuideHash(oldBody)}}},
		{"hand edited", withEdit, []GuideDrift{{Name: "reviews.md", WantHash: wantHash("reviews.md"), GotHash: GuideHash(GuideBody(edited))}}},
		// A missing guide is not drift. check cannot tell "the release predates
		// the guides" from "someone deleted one", and the first case is every
		// workspace created before v1.0: warning three times there is noise the
		// user cannot act on. Deleting a guide is a doctor/repair question, not a
		// check failure. A workspace-level adoption marker would make the two
		// cases distinguishable; recorded on the card as future work.
		{"deleted is not drift", deleted, nil},
		{"unknown key ignored", withUnknown, nil},
		{"fixed order", allStale, []GuideDrift{
			{Name: "items.md", WantHash: wantHash("items.md"), GotHash: GuideHash(oldBody)},
			{Name: "reviews.md", WantHash: wantHash("reviews.md"), GotHash: GuideHash(GuideBody(edited))},
			{Name: "workflow.md", WantHash: wantHash("workflow.md"), GotHash: GuideHash(oldBody)},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := GuideOutdated(tc.files)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("GuideOutdated = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestGuideEmbeddedHashes(t *testing.T) {
	// Pin the shipped content: changing a guide must change its stamp.
	want := map[string]string{
		"items.md":    "79b4933b931b7863",
		"reviews.md":  "fdb5440b9544bea9",
		"workflow.md": "f435dd9bd521d543",
	}
	for name, hash := range want {
		stamped, ok := Guide(name)
		if !ok {
			t.Fatalf("Guide(%q) not found", name)
		}
		if got := GuideStampHash(stamped); got != hash {
			t.Fatalf("embedded %s hash = %s, want %s", name, got, hash)
		}
		if hash != GuideHash(GuideBody(stamped)) {
			t.Fatalf("embedded %s marker hash differs from its body hash", name)
		}
	}
}

func TestGuideStampHashMalformed(t *testing.T) {
	if got := GuideStampHash([]byte("# Items\n")); got != "" {
		t.Fatalf("GuideStampHash(unstamped) = %q, want empty", got)
	}
	if got := GuideStampHash([]byte("<!-- david:begin template=1 sha256=xyz -->\n")); got != "xyz" {
		t.Fatalf("GuideStampHash = %q, want the raw field", got)
	}
}
