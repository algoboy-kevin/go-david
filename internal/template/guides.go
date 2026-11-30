package template

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"strings"
)

//go:embed guides/*.md
var guideFiles embed.FS

// GuideDir is where init writes the embedded guides and where check reads them.
const GuideDir = ".david/guides"

// GuideTemplateVersion is the version stamped on every guide. It is the
// block's CurrentTemplate value (1), not a second convention. The block
// package cannot be imported here because internal/block/block_test.go itself
// imports internal/template, so the marker format and hash rule below mirror
// block.Begin/End/hashBody exactly; cmd/david's GuideStampEqualsBlock test
// checks the two renderings byte-for-byte.
const GuideTemplateVersion = 1

const (
	guideBeginPrefix = "<!-- david:begin template="
	guideEndMarker   = "<!-- david:end -->"
	guideHashLength  = 16
)

// guideNames is the fixed guide order. Output never comes from map iteration.
var guideNames = []string{"items.md", "reviews.md", "workflow.md"}

// GuideNames returns the shipped guide names in a fixed order.
func GuideNames() []string {
	return append([]string(nil), guideNames...)
}

func knownGuide(name string) bool {
	for _, n := range guideNames {
		if n == name {
			return true
		}
	}
	return false
}

// guideNormalise converts CRLF and lone CR to LF and leaves exactly one final
// LF: block.normalise's rule.
func guideNormalise(body []byte) []byte {
	s := strings.ReplaceAll(string(body), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return append([]byte(strings.TrimRight(s, "\n")), '\n')
}

// GuideHash is the stamp hash of body: SHA-256 over the LF-normalised body
// with exactly one final newline, truncated to 16 lowercase hex characters
// (block.hashBody's rule).
func GuideHash(body []byte) string {
	sum := sha256.Sum256(guideNormalise(body))
	return hex.EncodeToString(sum[:])[:guideHashLength]
}

// Guide returns the exact bytes init writes for one guide: the embedded body
// wrapped in the block's version stamp,
//
//	<!-- david:begin template=1 sha256=<16 lowercase hex> -->
//	...body...
//	<!-- david:end -->
//
// The second result is false for an unknown name.
func Guide(name string) ([]byte, bool) {
	if !knownGuide(name) {
		return nil, false
	}
	body, err := guideFiles.ReadFile("guides/" + name)
	if err != nil {
		return nil, false
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "%s%d sha256=%s -->\n", guideBeginPrefix, GuideTemplateVersion, GuideHash(body))
	out.Write(guideNormalise(body))
	fmt.Fprintln(&out, guideEndMarker)
	return out.Bytes(), true
}

// GuideBody extracts the inner text of a stamped guide file. A file with no
// usable marker pair is treated as an unstamped body: the whole file is the
// body, so its hash cannot match the embedded one. CRLF files are accepted.
func GuideBody(stamped []byte) []byte {
	i := bytes.IndexByte(stamped, '\n')
	if i < 0 {
		return stamped
	}
	first := strings.TrimSuffix(string(stamped[:i]), "\r")
	if !strings.HasPrefix(first, guideBeginPrefix) || !strings.HasSuffix(first, " -->") {
		return stamped
	}
	rest := stamped[i+1:]
	for _, end := range []string{guideEndMarker + "\n", guideEndMarker + "\r\n"} {
		if bytes.HasSuffix(rest, []byte(end)) {
			return rest[:len(rest)-len(end)]
		}
	}
	return stamped
}

// GuideStampHash reads the hash from a stamped guide's begin marker. It
// returns "" when the marker is missing.
func GuideStampHash(stamped []byte) string {
	i := bytes.IndexByte(stamped, '\n')
	if i < 0 {
		return ""
	}
	first := strings.TrimSuffix(string(stamped[:i]), "\r")
	const key = " sha256="
	at := strings.LastIndex(first, key)
	if !strings.HasPrefix(first, guideBeginPrefix) || at < 0 {
		return ""
	}
	field := first[at+len(key):]
	if end := strings.IndexByte(field, ' '); end >= 0 {
		field = field[:end]
	}
	return field
}

// GuideDrift is one guide whose contents differ from the embedded template.
// An absent guide has an empty GotHash.
type GuideDrift struct {
	Name     string
	WantHash string
	GotHash  string
}

// GuideOutdated is the pure guide-drift rule. files maps a guide name to the
// bytes read from GuideDir; a missing key is drift. Names are visited in
// GuideNames order, never as a map iteration, and unknown keys are ignored.
// No file, clock or process is touched.
func GuideOutdated(files map[string][]byte) []GuideDrift {
	var out []GuideDrift
	for _, name := range guideNames {
		want, ok := Guide(name)
		if !ok {
			continue
		}
		// A guide the workspace does not have is not drift: a repository created
		// before the guides shipped has simply not adopted them, and init is the
		// thing that writes them. Drift is an EXISTS-and-differs file, so check
		// stays silent on a workspace that never had guides instead of warning
		// three times about files the user cannot have edited.
		got, present := files[name]
		if !present {
			continue
		}
		wantHash := GuideHash(GuideBody(want))
		if gotHash := GuideHash(GuideBody(got)); gotHash != wantHash {
			out = append(out, GuideDrift{Name: name, WantHash: wantHash, GotHash: gotHash})
		}
	}
	return out
}
