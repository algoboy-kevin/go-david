// Package schema holds one Draft 2020-12 JSON Schema per item file type.
//
// The schemas are embedded in the binary and written unchanged into
// .david/schema/ by init; no JSON-Schema library is used at runtime. Runtime
// validation is typed Go in internal/validate, and the drift test in
// schema_test.go keeps these documents and the Go tables in internal/model in
// agreement.
package schema

import (
	"embed"
	"fmt"
)

// schemaDir is the directory of the embedded tree that holds the schema files.
const schemaDir = "files/"

// files is the immutable embedded schema tree. Nothing writes to it and no
// mutable package-level state is kept.
//
//go:embed files/*.json
var files embed.FS

// Kind is the file type a schema describes.
type Kind string

const (
	KindRequirement Kind = "requirement"
	KindFeature     Kind = "feature"
	KindSpec        Kind = "spec"
	KindReview      Kind = "review"
	KindDocument    Kind = "document"
	KindPRD         Kind = "prd"
	KindConfig      Kind = "config"
)

// All returns every kind in this order.
func All() []Kind {
	return []Kind{
		KindRequirement,
		KindFeature,
		KindSpec,
		KindReview,
		KindDocument,
		KindPRD,
		KindConfig,
	}
}

// Name returns the file name init writes: "<kind>.schema.json".
func Name(k Kind) string {
	return string(k) + ".schema.json"
}

// Get returns the embedded schema bytes for k. The bytes are returned unchanged,
// exactly as they are written into .david/schema/ by init. Get returns nil when
// k has no embedded schema.
func Get(k Kind) []byte {
	return load()[string(k)]
}

// load reads every embedded schema into a fresh map keyed by kind. The map is
// built per call, so the package keeps no state between calls.
func load() map[string][]byte {
	out := make(map[string][]byte, len(All()))
	for _, k := range All() {
		data, err := files.ReadFile(schemaDir + Name(k))
		if err != nil {
			continue
		}
		out[string(k)] = data
	}
	return out
}

// FixText formats one finding for a schema violation: what is wrong, how to fix
// it and the schema file the value must satisfy. validate prints this text
// verbatim, so a reader can open the named schema and see the rule.
func FixText(k Kind, field, message, fix string) string {
	rel := ".david/schema/" + Name(k)
	if field == "" {
		return fmt.Sprintf("%s: %s | fix: %s | schema: %s", k, message, fix, rel)
	}
	return fmt.Sprintf("%s: %s: %s | fix: %s | schema: %s", k, field, message, fix, rel)
}
