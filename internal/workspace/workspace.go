// Package workspace is the pure workspace layer: it discovers a .david directory
// over a source.Source and loads its config. It never touches the filesystem,
// never creates anything and holds no package-level state.
package workspace

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// ConfigPath is the one config file david reads, repo-relative to the directory
// that holds .david.
const ConfigPath = ".david/config.yaml"

// DefaultDocsRoot is the docs root when the config does not set one (PRD 6.8).
const DefaultDocsRoot = "docs"

// Dir is one workspace: where it is and what its config says.
type Dir struct {
	Root   string // repo-relative directory holding .david, "." for the repo root
	Config model.Config
}

// ErrNotFound is returned when no .david/config.yaml exists at or above dir.
var ErrNotFound = errors.New("no .david/config.yaml found")

// ConfigError reports a config that was found but breaks an invariant. Problems
// names every fault, in the model.Problems stable order.
type ConfigError struct {
	Path     string
	Problems model.Problems
}

func (e *ConfigError) Error() string {
	if len(e.Problems) == 1 {
		return e.Problems[0].String()
	}
	return fmt.Sprintf("%s: %d problems, first: %s", e.Path, len(e.Problems), e.Problems[0])
}

// Find walks up from dir (a repo-relative directory, "." for the root) looking
// for .david/config.yaml, and returns the nearest one. It returns ErrNotFound
// when there is none, and a *ConfigError when the nearest one is invalid. It
// never creates anything.
func Find(src source.Source, dir string) (Dir, error) {
	cur := "."
	if dir != "." {
		cleaned, err := source.Clean(dir)
		if err != nil {
			return Dir{}, fmt.Errorf("find workspace from %q: %w", dir, err)
		}
		cur = cleaned
	}

	for {
		rel := ConfigPath
		if cur != "." {
			rel = cur + "/" + ConfigPath
		}
		if data, err := src.Read(rel); err == nil {
			cfg, probs := LoadConfig(data)
			if len(probs) > 0 {
				return Dir{Root: cur, Config: cfg}, &ConfigError{Path: rel, Problems: probs}
			}
			return Dir{Root: cur, Config: cfg}, nil
		}
		if cur == "." {
			return Dir{}, ErrNotFound
		}
		cur = parentDir(cur)
	}
}

// parentDir returns the parent of a cleaned repo-relative directory, "." for a
// top-level one.
func parentDir(dir string) string {
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		return dir[:i]
	}
	return "."
}

// LoadConfig parses config bytes and enforces the invariants: schema_version >= 1,
// docs_root is relative with no "..", and every key of active_card_statuses is a
// non-empty string. It returns Problems, never a single error.
// parseRequiredSections removes the top-level required_sections block from text
// and returns the rest plus the decoded map. A block list under a map key is
// what a human writes, and the flat config parser rejects it, so this key is
// decoded with the strict loader instead of being special-cased inside that
// parser.
func parseRequiredSections(text string) (string, map[string][]string, model.Problems) {
	var probs model.Problems
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "required_sections:") {
			start = i
			break
		}
	}
	if start < 0 {
		return text, nil, nil
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		end = i
		break
	}
	block := strings.Join(lines[start:end], "\n")
	rest := strings.Join(append(append([]string{}, lines[:start]...), lines[end:]...), "\n")

	var decoded struct {
		RequiredSections map[string][]string `yaml:"required_sections"`
	}
	if _, found := yamlio.Load([]byte(block), &decoded); len(found) > 0 {
		for _, p := range found {
			p.Path = ConfigPath
			probs = append(probs, p)
		}
		return rest, nil, probs
	}
	for kind, list := range decoded.RequiredSections {
		if strings.TrimSpace(kind) == "" {
			probs.Add(ConfigPath, "required_sections", "an empty kind key is not allowed",
				"name a kind: R, F, S, REV or DOC")
			continue
		}
		_ = list
	}
	return rest, decoded.RequiredSections, probs
}

func LoadConfig(data []byte) (model.Config, model.Problems) {
	var cfg model.Config
	// required_sections is the one nested key in the config schema (kind -> list
	// of section names). The flat parser cannot hold a nested list, so the block
	// is cut out here, decoded strictly, and the rest of the text goes through
	// parseConfig unchanged.
	text, sections, secProbs := parseRequiredSections(string(data))
	cfg.RequiredSections = sections
	doc, probs := parseConfig(text)
	probs = append(probs, secProbs...)

	// schema_version: an integer at least 1.
	cfg.SchemaVersion = 0
	versionReported := false
	if doc.kinds["schema_version"] == kindScalar {
		n, err := strconv.Atoi(doc.values["schema_version"])
		if err != nil {
			probs.Add(ConfigPath, "schema_version",
				fmt.Sprintf("%q is not an integer", doc.values["schema_version"]),
				"set schema_version to a whole number, such as schema_version: 1")
			versionReported = true
		} else {
			cfg.SchemaVersion = n
		}
	}
	if !versionReported && cfg.SchemaVersion < 1 {
		probs.Add(ConfigPath, "schema_version",
			fmt.Sprintf("%d is too old: this david requires schema_version >= 1", cfg.SchemaVersion),
			"set schema_version: 1, or install the david release that wrote this workspace")
	}

	// docs_root: a repo-relative path, default "docs".
	cfg.DocsRoot = DefaultDocsRoot
	if kind := doc.kinds["docs_root"]; kind != "" {
		if kind != kindScalar {
			probs.Add(ConfigPath, "docs_root", "must be a relative path string",
				"set docs_root to a path inside the repository, such as docs")
		} else if cleaned, err := source.Clean(doc.values["docs_root"]); err != nil {
			probs.Add(ConfigPath, "docs_root",
				fmt.Sprintf("%q is not a repo-relative path inside the workspace", doc.values["docs_root"]),
				"set docs_root to a relative path such as docs, with no leading \"/\" and no \"..\" segment")
		} else {
			cfg.DocsRoot = cleaned
		}
	}

	for _, key := range []string{"slug", "name", "release_branch", "agents_md"} {
		if doc.kinds[key] != kindScalar {
			continue
		}
		switch key {
		case "slug":
			cfg.Slug = doc.values[key]
		case "name":
			cfg.Name = doc.values[key]
		case "release_branch":
			cfg.ReleaseBranch = doc.values[key]
		case "agents_md":
			cfg.AgentsMD = doc.values[key]
		}
	}
	if doc.kinds["approval_gates"] == kindList {
		cfg.ApprovalGates = doc.lists["approval_gates"]
	}
	if doc.kinds["phases"] == kindList {
		cfg.Phases = doc.lists["phases"]
	}

	// active_card_statuses: every key maps to a non-empty string.
	switch kind := doc.kinds["active_card_statuses"]; kind {
	case "", kindEmpty:
		// Absent, or a key with no entries: nothing to check.
	case kindMap:
		statuses := make(map[string]string, len(doc.order["active_card_statuses"]))
		for _, key := range doc.order["active_card_statuses"] {
			full := "active_card_statuses." + key
			value := doc.values[full]
			if doc.kinds[full] != kindScalar || (!doc.quoted[full] && nonStringPlain(value)) {
				probs.Add(ConfigPath, full, "must be a non-empty string",
					`quote the status name, such as "In Progress"`)
				continue
			}
			if key == "" || value == "" {
				probs.Add(ConfigPath, full, "must be a non-empty string",
					`give the card status a name, such as "In Progress"`)
				continue
			}
			statuses[key] = value
		}
		cfg.ActiveCardStatuses = statuses
	default:
		probs.Add(ConfigPath, "active_card_statuses", "must be a mapping of card status to status name",
			"write it as one \"status: name\" line per card status")
	}

	sort.Sort(probs)
	return cfg, probs
}

// The parser below reads the flat mapping .david/config.yaml uses: top-level
// scalars, a one-level nested mapping and lists. Anything else is reported, never
// guessed at.

const (
	kindScalar = "scalar"
	kindList   = "list"
	kindMap    = "map"
	kindEmpty  = "empty"
)

type configDoc struct {
	values map[string]string   // dotted key -> decoded scalar text
	quoted map[string]bool     // dotted key -> value was quoted
	kinds  map[string]string   // dotted key -> kindScalar | kindList | kindMap | kindEmpty
	order  map[string][]string // container key -> child keys in file order
	lists  map[string][]string // list key -> items in file order
}

func parseConfig(text string) (configDoc, model.Problems) {
	doc := configDoc{
		values: map[string]string{},
		quoted: map[string]bool{},
		kinds:  map[string]string{},
		order:  map[string][]string{},
		lists:  map[string][]string{},
	}
	var probs model.Problems

	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")

	cur, curKind := "", ""
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "\t") {
			probs.Add(ConfigPath, "", fmt.Sprintf("line %d: tab indentation is not allowed", n),
				"indent with two spaces")
			continue
		}
		indented := line == "" || line[0] == ' ' || line[0] == '\t'

		if !indented {
			if trimmed == "---" || trimmed == "..." {
				continue
			}
			key, rest, ok := splitKV(trimmed)
			if !ok {
				probs.Add(ConfigPath, "", fmt.Sprintf("line %d: expected \"key: value\"", n),
					"write one \"key: value\" pair per line")
				continue
			}
			cur = key
			rest = strings.TrimSpace(rest)
			switch {
			case rest == "":
				doc.kinds[key] = kindEmpty
				curKind = kindEmpty
			case strings.HasPrefix(rest, "["):
				items, ok := parseFlowSeq(rest)
				if !ok {
					probs.Add(ConfigPath, key, fmt.Sprintf("line %d: unterminated list", n),
						"close the list with \"]\" or write it as \"- item\" lines")
					doc.kinds[key] = kindList
					curKind = kindList
					continue
				}
				doc.kinds[key] = kindList
				doc.lists[key] = items
				curKind = kindList
			case strings.HasPrefix(rest, "{"):
				pairs, ok := parseFlowMap(rest)
				if !ok {
					probs.Add(ConfigPath, key, fmt.Sprintf("line %d: unterminated mapping", n),
						"close the mapping with \"}\" or write it as indented \"key: value\" lines")
				}
				doc.kinds[key] = kindMap
				curKind = kindMap
				for _, p := range pairs {
					full := key + "." + p.key
					doc.order[key] = append(doc.order[key], p.key)
					doc.kinds[full] = kindScalar
					doc.values[full] = p.value
					doc.quoted[full] = p.quoted
				}
			default:
				value, quoted, ok := decodeScalar(rest)
				if !ok {
					probs.Add(ConfigPath, key, fmt.Sprintf("line %d: unterminated quoted value", n),
						"close the quoted value on the same line")
					continue
				}
				doc.kinds[key] = kindScalar
				doc.values[key] = value
				doc.quoted[key] = quoted
				curKind = kindScalar
			}
			continue
		}

		// An indented line belongs to the current top-level key.
		switch curKind {
		case kindEmpty, kindMap:
			if curKind == kindEmpty && (trimmed == "-" || strings.HasPrefix(trimmed, "- ")) {
				doc.kinds[cur] = kindList
				curKind = kindList
				doc.lists[cur] = append(doc.lists[cur], strings.TrimSpace(strings.TrimPrefix(trimmed, "-")))
				continue
			}
			key, rest, ok := splitKV(trimmed)
			if !ok {
				probs.Add(ConfigPath, cur, fmt.Sprintf("line %d: expected \"key: value\" under %s", n, cur),
					"write one \"key: value\" pair per line")
				continue
			}
			doc.kinds[cur] = kindMap
			curKind = kindMap
			full := cur + "." + key
			doc.order[cur] = append(doc.order[cur], key)
			rest = strings.TrimSpace(rest)
			if rest == "" {
				doc.kinds[full] = kindEmpty
				continue
			}
			value, quoted, ok := decodeScalar(rest)
			if !ok {
				probs.Add(ConfigPath, full, fmt.Sprintf("line %d: unterminated quoted value", n),
					"close the quoted value on the same line")
				continue
			}
			doc.kinds[full] = kindScalar
			doc.values[full] = value
			doc.quoted[full] = quoted
		case kindList:
			if trimmed == "-" || strings.HasPrefix(trimmed, "- ") {
				doc.lists[cur] = append(doc.lists[cur], strings.TrimSpace(strings.TrimPrefix(trimmed, "-")))
				continue
			}
			probs.Add(ConfigPath, cur, fmt.Sprintf("line %d: expected a \"- item\" line", n),
				"write each list item on its own \"- item\" line")
		default: // kindScalar
			probs.Add(ConfigPath, cur, fmt.Sprintf("line %d: unexpected indented line after a value", n),
				"keep each value on one line")
		}
	}
	return doc, probs
}

// splitKV splits "key: value" at the first colon that ends the key. A colon
// inside a quoted key or not followed by space or end of line does not split.
func splitKV(s string) (key, rest string, ok bool) {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case ':':
			if i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t' {
				k := strings.TrimSpace(s[:i])
				if len(k) >= 2 && (k[0] == '"' || k[0] == '\'') && k[len(k)-1] == k[0] {
					k = k[1 : len(k)-1]
				}
				return k, s[i+1:], true
			}
		}
	}
	return "", "", false
}

// decodeScalar decodes one scalar value, reporting whether it was quoted.
func decodeScalar(s string) (value string, quoted bool, ok bool) {
	switch {
	case strings.HasPrefix(s, `"`):
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] != '"' {
				continue
			}
			v, err := strconv.Unquote(s[:i+1])
			if err != nil {
				return "", true, false
			}
			if tail := strings.TrimSpace(s[i+1:]); tail != "" && !strings.HasPrefix(tail, "#") {
				return "", true, false
			}
			return v, true, true
		}
		return "", true, false
	case strings.HasPrefix(s, "'"):
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] != '\'' {
				b.WriteByte(s[i])
				continue
			}
			if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			if tail := strings.TrimSpace(s[i+1:]); tail != "" && !strings.HasPrefix(tail, "#") {
				return "", true, false
			}
			return b.String(), true, true
		}
		return "", true, false
	}
	return stripComment(s), false, true
}

// stripComment removes a trailing " # comment" from a plain scalar.
func stripComment(s string) string {
	for i := 1; i < len(s); i++ {
		if s[i] == '#' && (s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

// splitFlow splits the inside of a flow collection on commas outside quotes.
func splitFlow(s string) []string {
	var out []string
	start := 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case ',':
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// parseFlowSeq parses "[a, \"b\"]".
func parseFlowSeq(s string) ([]string, bool) {
	end := strings.LastIndexByte(s, ']')
	if end < 0 {
		return nil, false
	}
	body := strings.TrimSpace(s[1:end])
	if body == "" {
		return nil, true
	}
	items := make([]string, 0, 4)
	for _, part := range splitFlow(body) {
		value, _, ok := decodeScalar(strings.TrimSpace(part))
		if !ok {
			return nil, false
		}
		items = append(items, value)
	}
	return items, true
}

type flowPair struct {
	key    string
	value  string
	quoted bool
}

// parseFlowMap parses "{a: \"b\", c: d}".
func parseFlowMap(s string) ([]flowPair, bool) {
	end := strings.LastIndexByte(s, '}')
	if end < 0 {
		return nil, false
	}
	body := strings.TrimSpace(s[1:end])
	if body == "" {
		return nil, true
	}
	pairs := make([]flowPair, 0, 4)
	for _, part := range splitFlow(body) {
		key, rest, ok := splitKV(strings.TrimSpace(part))
		if !ok {
			return nil, false
		}
		value, quoted, ok := decodeScalar(strings.TrimSpace(rest))
		if !ok {
			return nil, false
		}
		pairs = append(pairs, flowPair{key: key, value: value, quoted: quoted})
	}
	return pairs, true
}

// nonStringPlain reports whether a YAML plain scalar would resolve to something
// other than a string (an int, a float, a bool or null), so a field that must
// hold a string can name the fault instead of accepting it.
func nonStringPlain(s string) bool {
	switch strings.ToLower(s) {
	case "", "~", "null", "true", "false", "yes", "no", "on", "off", "y", "n":
		return true
	}
	if _, err := strconv.ParseInt(s, 0, 64); err == nil {
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return true
	}
	return false
}
