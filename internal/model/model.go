package model

import (
	"fmt"
	"strconv"
	"strings"
)

// Problem is one finding about one file. Every validator in the project returns
// []Problem and never stops at the first one.
type Problem struct {
	Path    string `json:"path"`    // repo-relative file path
	Field   string `json:"field"`   // dotted field path, "" when the whole file
	Message string `json:"message"` // what is wrong
	Fix     string `json:"fix"`     // how to fix it
}

func (p Problem) String() string {
	if p.Field == "" {
		return fmt.Sprintf("%s: %s | fix: %s", p.Path, p.Message, p.Fix)
	}
	return fmt.Sprintf("%s: %s: %s | fix: %s", p.Path, p.Field, p.Message, p.Fix)
}

// Kind is the kind of an item.
type Kind string

const (
	KindRequirement Kind = "requirement" // ID R<n>
	KindCriterion   Kind = "criterion"   // ID R<n>.<m>
	KindFeature     Kind = "feature"     // ID F<n>
	KindSpec        Kind = "spec"        // ID S<n>
	KindReview      Kind = "review"      // ID REV<n>
	KindDocument    Kind = "document"    // ID DOC<n>
)

// ID is a parsed item identifier.
type ID struct {
	Kind Kind
	N    int // the item number, >= 1
	M    int // the criterion number for KindCriterion, else 0
}

// parseNumber accepts only a decimal, positive integer with no leading zero,
// sign or space, and small enough to fit in an int.
func parseNumber(s string) (int, bool) {
	if len(s) == 0 || s[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

func ParseID(s string) (ID, error) {
	invalid := func() (ID, error) {
		return ID{}, fmt.Errorf("invalid id %q: valid forms are R<n>, R<n>.<m>, F<n>, S<n>, REV<n>, DOC<n>", s)
	}
	// Longest prefixes first: REV3 must be read as REV + 3, never R + "EV3".
	type prefixKind struct {
		prefix string
		kind   Kind
	}
	prefixes := []prefixKind{
		{"REV", KindReview},
		{"DOC", KindDocument},
		{"R", KindRequirement},
		{"F", KindFeature},
		{"S", KindSpec},
	}
	for _, pk := range prefixes {
		if !strings.HasPrefix(s, pk.prefix) {
			continue
		}
		rest := s[len(pk.prefix):]
		if pk.kind == KindRequirement {
			if dot := strings.IndexByte(rest, '.'); dot >= 0 {
				n, okN := parseNumber(rest[:dot])
				m, okM := parseNumber(rest[dot+1:])
				if !okN || !okM {
					return invalid()
				}
				return ID{Kind: KindCriterion, N: n, M: m}, nil
			}
		}
		n, ok := parseNumber(rest)
		if !ok {
			return invalid()
		}
		return ID{Kind: pk.kind, N: n}, nil
	}
	return invalid()
}

func (id ID) String() string {
	switch id.Kind {
	case KindRequirement, KindCriterion:
		if id.M > 0 {
			return fmt.Sprintf("R%d.%d", id.N, id.M)
		}
		return fmt.Sprintf("R%d", id.N)
	case KindFeature:
		return fmt.Sprintf("F%d", id.N)
	case KindSpec:
		return fmt.Sprintf("S%d", id.N)
	case KindReview:
		return fmt.Sprintf("REV%d", id.N)
	case KindDocument:
		return fmt.Sprintf("DOC%d", id.N)
	}
	return ""
}
