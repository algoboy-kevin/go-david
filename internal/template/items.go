// Package template holds the embedded item scaffolds for `david new`. It is
// pure: templates are compiled into the binary, and rendering touches no file,
// clock or process.
package template

import (
	"embed"
	"strings"
)

//go:embed items/*.md
var files embed.FS

// Template is one kind's scaffold.
type Template struct {
	Kind  string // "R","F","S","REV","DOC"
	Dir   string // "requirements","features","specs","reviews","supporting"
	Ext   string // ".yaml" for R, ".md" for the rest
	State string // the initial state: R draft, F planned, S draft, REV pending, DOC current
	Body  string // the template text, with {{id}}, {{title}}, {{slug}}, {{date}} placeholders
}

// meta is the fixed per-kind part of a template.
type meta struct {
	dir   string
	ext   string
	state string
}

var metas = map[string]meta{
	"R":   {dir: "requirements", ext: ".yaml", state: "draft"},
	"F":   {dir: "features", ext: ".md", state: "planned"},
	"S":   {dir: "specs", ext: ".md", state: "draft"},
	"REV": {dir: "reviews", ext: ".md", state: "pending"},
	"DOC": {dir: "supporting", ext: ".md", state: "current"},
}

// For returns the template for a kind. "untitled" is not a kind and gets no
// template.
func For(kind string) (Template, bool) {
	m, ok := metas[kind]
	if !ok {
		return Template{}, false
	}
	body, err := files.ReadFile("items/" + kind + ".md")
	if err != nil {
		return Template{}, false
	}
	return Template{
		Kind:  kind,
		Dir:   m.dir,
		Ext:   m.ext,
		State: m.state,
		Body:  string(body),
	}, true
}

// yamlDouble escapes s for a YAML double-quoted scalar.
func yamlDouble(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)
	return r.Replace(s)
}

// Render substitutes the placeholders and returns the exact file bytes. The
// renderer is pure: it has no clock, so a {{date}} placeholder in a template is
// replaced by the empty string rather than by a wall-clock date (the shipped
// templates do not use it).
func Render(t Template, id, title, slug string) []byte {
	r := strings.NewReplacer(
		"{{id}}", id,
		"{{title}}", yamlDouble(title),
		"{{slug}}", slug,
		"{{date}}", "",
	)
	return []byte(r.Replace(t.Body))
}

// sectionName normalises a required-section name ("## Statement" and
// "Statement" both name the same heading).
func sectionName(s string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "#"))
}

// MissingSections reports which of the required sections the body lacks.
// required comes from the config; an empty list returns nil. kind is accepted
// so a caller can pass the same arguments it uses for For; the check itself is
// a heading test over body.
func MissingSections(kind string, body []byte, required []string) []string {
	_ = kind
	if len(required) == 0 {
		return nil
	}
	headings := make(map[string]bool)
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			headings[sectionName(line)] = true
		}
	}
	var missing []string
	for _, raw := range required {
		name := sectionName(raw)
		if name == "" || headings[name] {
			continue
		}
		missing = append(missing, name)
	}
	return missing
}
