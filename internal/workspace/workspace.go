// Package workspace is the pure workspace layer: it discovers a .david directory
// over a source.Source and loads its config. It never touches the filesystem,
// never creates anything and holds no package-level state.
package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/source"
	"go.yaml.in/yaml/v3"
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

// LoadConfig decodes config bytes with yaml.v3 into model.Config and enforces
// the invariants: schema_version >= 1, docs_root is relative with no "..", and
// every key of active_card_statuses maps to a non-empty string. It returns
// Problems, never a single error. Unknown keys, duplicate keys and syntax
// errors are reported with the key or line yaml names, and every problem has a
// fix. The signature and the *ConfigError shape are public surface.
func LoadConfig(data []byte) (model.Config, model.Problems) {
	var cfg model.Config
	cfg.DocsRoot = DefaultDocsRoot
	var probs model.Problems

	// The Node walk gives the invariant checks the dotted key for a value and
	// lets decode errors be mapped back to that key. It is best-effort: a
	// malformed document is reported by the typed decoder below.
	lines := map[int]string{}
	reported := map[string]bool{}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err == nil && len(root.Content) > 0 {
		if doc := root.Content[0]; doc.Kind == yaml.MappingNode {
			checkConfigShape(doc, &probs, lines, reported)
		}
	}

	// KnownFields(true) makes a typo such as docs_rot an error naming the key.
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	err := dec.Decode(&cfg)
	if err != nil && !errors.Is(err, io.EOF) { // io.EOF is an empty config
		probs = append(probs, configDecodeProblems(err, lines, reported)...)
	}
	if err == nil {
		// Decode reads the first document only. A second one would silently
		// ignore configuration, so refuse it explicitly.
		var extra yaml.Node
		switch e := dec.Decode(&extra); {
		case e == nil:
			probs.Add(ConfigPath, "", "a config file must contain one YAML document",
				"remove the extra document after the first ---")
		case !errors.Is(e, io.EOF):
			probs = append(probs, configDecodeProblems(e, lines, reported)...)
		}
	}

	// schema_version: an integer at least 1. A field reported by the Node walk
	// is not reported twice as a type error or as "too old".
	if !reported["schema_version"] && cfg.SchemaVersion < 1 {
		probs.Add(ConfigPath, "schema_version",
			fmt.Sprintf("%d is too old: this david requires schema_version >= 1", cfg.SchemaVersion),
			"set schema_version: 1, or install the david release that wrote this workspace")
	}

	// docs_root defaults to "docs"; a present value must clean to a relative
	// path with no ".." and the cleaned value is stored.
	if cleaned, err := source.Clean(cfg.DocsRoot); err != nil {
		if !reported["docs_root"] {
			probs.Add(ConfigPath, "docs_root",
				fmt.Sprintf("%q is not a repo-relative path inside the workspace", cfg.DocsRoot),
				`set docs_root to a relative path such as docs, with no leading "/" and no ".." segment`)
		}
	} else {
		cfg.DocsRoot = cleaned
	}

	// required_sections now decodes with the rest of the struct. Keep the one
	// invariant the old bolt-on decoder enforced: no empty kind key.
	for kind := range cfg.RequiredSections {
		if strings.TrimSpace(kind) == "" {
			probs.Add(ConfigPath, "required_sections", "an empty kind key is not allowed",
				"name a kind: R, F, S, REV or DOC")
		}
	}

	// Every finding has a path, a dotted key where one exists, and a fix.
	seen := make(map[[4]string]bool, len(probs))
	unique := make(model.Problems, 0, len(probs))
	for _, p := range probs {
		key := [4]string{p.Path, p.Field, p.Message, p.Fix}
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, p)
	}
	sort.Sort(unique)
	return cfg, unique
}

// checkConfigShape checks the keys whose wording is project wording and maps
// value lines to dotted keys. reported suppresses the library's duplicate type
// error for the same field.
func checkConfigShape(doc *yaml.Node, probs *model.Problems, lines map[int]string, reported map[string]bool) {
	add := func(field, message, fix string) {
		probs.Add(ConfigPath, field, message, fix)
		reported[field] = true
	}
	for i := 0; i+1 < len(doc.Content); i += 2 {
		key, val := doc.Content[i], doc.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		name := key.Value
		lines[val.Line] = name
		switch name {
		case "schema_version":
			// PRD 14 fixes this as an integer. yaml.v3 decodes a quoted "1"
			// as a string; keep the old "not an integer" wording and refuse it
			// rather than accept a quoted version silently.
			if val.Kind != yaml.ScalarNode || val.Tag != "!!int" {
				add("schema_version", fmt.Sprintf("%q is not an integer", val.Value),
					"set schema_version to a whole number, such as schema_version: 1")
			}
		case "docs_root":
			if val.Kind != yaml.ScalarNode || val.Tag == "!!null" {
				add("docs_root", "must be a relative path string",
					"set docs_root to a path inside the repository, such as docs")
			}
		case "active_card_statuses":
			if val.Kind != yaml.MappingNode {
				add("active_card_statuses", "must be a mapping of card status to status name",
					"write it as one \"status: name\" line per card status")
				continue
			}
			for j := 0; j+1 < len(val.Content); j += 2 {
				statusKey, statusVal := val.Content[j], val.Content[j+1]
				full := "active_card_statuses." + statusKey.Value
				lines[statusVal.Line] = full
				if statusVal.Kind != yaml.ScalarNode || statusVal.Tag != "!!str" ||
					(statusVal.Style == 0 && nonStringPlain(statusVal.Value)) {
					add(full, "must be a non-empty string", `quote the status name, such as "In Progress"`)
					continue
				}
				if statusKey.Value == "" || statusVal.Value == "" {
					add(full, "must be a non-empty string", `give the card status a name, such as "In Progress"`)
					continue
				}
				if got := strings.TrimSpace(statusVal.Value); !strings.EqualFold(got, "active") && !strings.EqualFold(got, "inactive") {
					add(full, fmt.Sprintf("%q is not a mapping word", got),
						`use "active" or "inactive" - init writes in_progress: "active" and todo: "active"`)
				}
			}
		}
	}
}

// nonStringPlain reports whether an unquoted YAML plain scalar resolves to
// something other than a string (an int, float, bool, null or YAML-1.1 boolean
// word). A typed decode into map[string]string silently coerces these, so the
// Node walk has to reject them to keep the non-empty-string invariant.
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

// configDecodeProblems turns one library error (possibly a *yaml.TypeError
// holding several messages) into one problem per message, each with a fix.
func configDecodeProblems(err error, lines map[int]string, reported map[string]bool) model.Problems {
	var probs model.Problems
	var typeErr *yaml.TypeError
	messages := []string{err.Error()}
	if errors.As(err, &typeErr) {
		messages = typeErr.Errors
	}
	for _, raw := range messages {
		msg := strings.TrimSpace(raw)
		field := ""
		fix := "fix the YAML syntax: " + msg
		switch {
		case strings.Contains(msg, " not found in type "):
			field = between(msg, "field ", " not found in type ")
			fix = fmt.Sprintf("remove or rename %q", field)
		case strings.Contains(msg, `" already defined`):
			field = between(msg, `mapping key "`, `" already defined`)
			fix = fmt.Sprintf("remove the duplicate key %q", field)
		case strings.Contains(msg, "cannot start any token"):
			if n, ok := lineNumber(msg); ok {
				msg = fmt.Sprintf("line %d: tab indentation is not allowed", n)
			} else {
				msg = "tab indentation is not allowed"
			}
			fix = "indent with two spaces"
		case strings.Contains(msg, "cannot unmarshal"):
			if n, ok := lineNumber(msg); ok {
				field = lines[n]
			}
			if field == "" {
				fix = "the config must be a mapping of keys to values"
			} else {
				fix = "use a value of the right type for " + field
			}
		}
		if field != "" && reported[field] {
			continue
		}
		probs.Add(ConfigPath, field, msg, fix)
	}
	return probs
}

// lineNumber returns the first "line N" number in a library message.
func lineNumber(msg string) (int, bool) {
	i := strings.Index(msg, "line ")
	if i < 0 {
		return 0, false
	}
	start := i + len("line ")
	j := start
	for j < len(msg) && msg[j] >= '0' && msg[j] <= '9' {
		j++
	}
	if j == start {
		return 0, false
	}
	n, err := strconv.Atoi(msg[start:j])
	return n, err == nil
}

func between(msg, start, end string) string {
	i := strings.Index(msg, start)
	if i < 0 {
		return ""
	}
	i += len(start)
	j := strings.Index(msg[i:], end)
	if j < 0 {
		return ""
	}
	return msg[i : i+j]
}
