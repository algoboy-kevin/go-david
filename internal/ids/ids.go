// Package ids holds the pure ID and slug rules for `david new`. It performs no
// I/O: the command layer runs git and passes the paths this package reads.
package ids

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/algoboy-kevin/go-david/internal/model"
)

// maxSlugRunes is the A10 slug length cap.
const maxSlugRunes = 48

// Slug applies the A10 rule: lowercase, each run of non-alphanumerics becomes
// "-", trim leading/trailing "-", cut at 48 characters on a word boundary,
// "untitled" when the result is empty. "Character" means a Unicode rune, so
// non-ASCII letters are kept rather than counted as separators.
func Slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	slug := strings.Trim(b.String(), "-")
	if r := []rune(slug); len(r) > maxSlugRunes {
		cut := maxSlugRunes
		// Prefer the last word boundary inside the cap; never cut at zero.
		for i := maxSlugRunes - 1; i > 0; i-- {
			if r[i] == '-' {
				cut = i
				break
			}
		}
		slug = strings.Trim(string(r[:cut]), "-")
	}
	if slug == "" {
		return "untitled"
	}
	return slug
}

// validKind reports whether k is a kind that owns an ID prefix.
func validKind(k string) bool {
	switch k {
	case "R", "F", "S", "REV", "DOC":
		return true
	}
	return false
}

// modelKind maps the CLI prefix to the model's kind, so a ref for one kind is
// never counted towards another (REV must not be read as R + "EV").
func modelKind(k string) model.Kind {
	switch k {
	case "R":
		return model.KindRequirement
	case "F":
		return model.KindFeature
	case "S":
		return model.KindSpec
	case "REV":
		return model.KindReview
	case "DOC":
		return model.KindDocument
	}
	return ""
}

// NextFree returns max(n)+1 for the kind over every ref it is given, starting
// at 1 for an empty set. IDs are never reused, so a gap stays reserved: R1 and
// R3 allocate R4, never R2. Refs of other kinds are ignored, so a mixed set can
// be scanned once. An unknown kind is an error.
func NextFree(kind string, refs []string) (string, error) {
	if !validKind(kind) {
		return "", fmt.Errorf("unknown kind %q: use R, F, S, REV or DOC", kind)
	}
	want := modelKind(kind)
	max := 0
	for _, ref := range refs {
		id, err := model.ParseID(ref)
		if err != nil || id.Kind != want || id.N <= 0 {
			continue
		}
		if id.N > max {
			max = id.N
		}
	}
	return fmt.Sprintf("%s%d", kind, max+1), nil
}

// FromBranches is the ref set a scan produced: file names from the working
// tree, HEAD and every local branch. It extracts the "<ID>-" prefix of each
// path (the directory and extension are ignored). A path with no valid ID at
// the start of its file name contributes nothing. It is pure: the command
// layer runs git.
func FromBranches(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		base := p
		if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
			base = base[i+1:]
		}
		end := strings.IndexAny(base, "-.")
		if end <= 0 {
			continue
		}
		candidate := base[:end]
		if _, err := model.ParseID(candidate); err != nil {
			continue
		}
		out = append(out, candidate)
	}
	return out
}
