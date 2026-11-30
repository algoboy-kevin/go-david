package schema_test

// This file is the drift gate for internal/schema. The embedded schemas are
// data: init writes their bytes verbatim into .david/schema/ and nothing at
// runtime compares them with the Go tables in internal/model. TestNoDrift does
// that comparison here, at test time, and names the kind, the field and both
// values when they disagree.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/schema"
)

// draft2020 is the only schema dialect the repository ships.
const draft2020 = "https://json-schema.org/draft/2020-12/schema"

// allKinds is the order All() must return.
func allKinds() []schema.Kind {
	return []schema.Kind{
		schema.KindRequirement,
		schema.KindFeature,
		schema.KindSpec,
		schema.KindReview,
		schema.KindDocument,
		schema.KindPRD,
		schema.KindConfig,
	}
}

// kindType binds a kind to the Go struct its schema describes.
type kindType struct {
	kind schema.Kind
	typ  reflect.Type
}

func kindTypes() []kindType {
	return []kindType{
		{schema.KindRequirement, reflect.TypeOf(model.Requirement{})},
		{schema.KindFeature, reflect.TypeOf(model.Feature{})},
		{schema.KindSpec, reflect.TypeOf(model.Spec{})},
		{schema.KindReview, reflect.TypeOf(model.ReviewItem{})},
		{schema.KindDocument, reflect.TypeOf(model.Document{})},
		{schema.KindPRD, reflect.TypeOf(model.Document{})},
		{schema.KindConfig, reflect.TypeOf(model.Config{})},
	}
}

// enumSet is one Go enumeration and the function that lists it in order.
type enumSet struct {
	fn   string
	vals []string
}

func asStrings[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// enumSets maps each enumerated Go type to the function that lists it. A type
// missing here counts as not enumerated, so TestNoDrift reports any schema
// enum it cannot account for.
func enumSets() map[reflect.Type]enumSet {
	return map[reflect.Type]enumSet{
		reflect.TypeOf(model.Priority("")):       {"Priorities", asStrings(model.Priorities())},
		reflect.TypeOf(model.ReqState("")):       {"ReqStates", asStrings(model.ReqStates())},
		reflect.TypeOf(model.CriterionState("")): {"CriterionStates", asStrings(model.CriterionStates())},
		reflect.TypeOf(model.FeatureState("")):   {"FeatureStates", asStrings(model.FeatureStates())},
		reflect.TypeOf(model.SpecState("")):      {"SpecStates", asStrings(model.SpecStates())},
		reflect.TypeOf(model.ReviewType("")):     {"ReviewTypes", asStrings(model.ReviewTypes())},
		reflect.TypeOf(model.Severity("")):       {"Severities", asStrings(model.Severities())},
		reflect.TypeOf(model.ReviewState("")):    {"ReviewStates", asStrings(model.ReviewStates())},
		reflect.TypeOf(model.DocState("")):       {"DocStates", asStrings(model.DocStates())},
		reflect.TypeOf(model.EvidenceLevel("")):  {"EvidenceLevels", asStrings(model.EvidenceLevels())},
	}
}

// TestEveryKindHasASchema pins the kind list, the file name scheme and that
// every kind really carries embedded bytes.
func TestEveryKindHasASchema(t *testing.T) {
	if got, want := schema.All(), allKinds(); !reflect.DeepEqual(got, want) {
		t.Fatalf("All() = %v, want %v", got, want)
	}
	for _, k := range schema.All() {
		name := schema.Name(k)
		if want := string(k) + ".schema.json"; name != want {
			t.Errorf("schema %s: Name() = %q, want %q", k, name, want)
		}
		raw := schema.Get(k)
		if len(raw) == 0 {
			t.Errorf("schema %s: Get() returned no bytes, want the embedded %s", k, name)
			continue
		}
		if !json.Valid(raw) {
			t.Errorf("schema %s: embedded %s is not valid JSON", k, name)
		}
	}
	if raw := schema.Get(schema.Kind("unknown")); len(raw) != 0 {
		t.Errorf("Get(unknown kind) = %d bytes, want none", len(raw))
	}
}

// TestSchemasParse checks every embedded document is a JSON object in the
// Draft 2020-12 dialect and that no object node leaves additionalProperties
// open: the schema is as strict as the runtime decoder.
func TestSchemasParse(t *testing.T) {
	for _, k := range schema.All() {
		doc := parse(t, k)
		if got := doc["$schema"]; got != draft2020 {
			t.Errorf("schema %s: $schema = %v, want %s", k, got, draft2020)
		}
		if got := doc["type"]; got != "object" {
			t.Errorf("schema %s: root type = %v, want object", k, got)
		}
		if got, ok := doc["additionalProperties"]; !ok || got != false {
			t.Errorf("schema %s: root additionalProperties = %v (present = %v), want false", k, got, ok)
		}
		if open := openObjects(doc, ""); len(open) > 0 {
			t.Errorf("schema %s: object nodes without additionalProperties: %v", k, open)
		}
	}
}

// TestNoDrift is the point of the package: the embedded schemas and the Go
// tables in internal/model must describe the same fields, the same required
// set and the same enumerations.
func TestNoDrift(t *testing.T) {
	enums := enumSets()
	seen := map[schema.Kind]bool{}
	for _, kt := range kindTypes() {
		seen[kt.kind] = true
		doc := parse(t, kt.kind)
		compareObject(t, string(kt.kind), kt.typ, doc, enums)
	}
	for _, k := range schema.All() {
		if !seen[k] {
			t.Errorf("schema %s: no Go struct is bound to this kind, so nothing checks %s", k, schema.Name(k))
		}
	}
}

// TestFixTextNamesTheSchema pins the text validate prints for a schema
// violation: it must name the schema file, so a reader can open it.
func TestFixTextNamesTheSchema(t *testing.T) {
	for _, k := range schema.All() {
		got := schema.FixText(k, "state", `value "finished" not allowed`, "use one of draft, approved, in_progress, done, dropped")
		file := schema.Name(k)
		if !strings.Contains(got, ".david/schema/"+file) {
			t.Errorf("schema %s: FixText() = %q, want it to name the path .david/schema/%s", k, got, file)
		}
		if !strings.Contains(got, "state") {
			t.Errorf("schema %s: FixText() = %q, want it to name the field", k, got)
		}
	}
	whole := schema.FixText(schema.KindConfig, "", "root is not an object", "make it a mapping")
	if !strings.Contains(whole, schema.Name(schema.KindConfig)) {
		t.Errorf("FixText() for a whole-file finding = %q, want it to name %s", whole, schema.Name(schema.KindConfig))
	}
}

// TestIDPatterns pins the `id` patterns. A4 says the drift test compares
// patterns; the Go side exposes no pattern string, so the expected value is a
// constant here and every schema file must carry it byte for byte. It is the
// public file format: `david new` (GD-22) mints IDs this pattern must accept.
func TestIDPatterns(t *testing.T) {
	const rootID = `^(R[1-9][0-9]*(\.[1-9][0-9]*)?|F[1-9][0-9]*|S[1-9][0-9]*|REV[1-9][0-9]*|DOC[1-9][0-9]*)$`
	const criterionID = `^R[1-9][0-9]*\.[1-9][0-9]*$`

	// The pattern must accept every ID form the model defines, and reject the
	// forms ParseID rejects. A pattern that matches everything is not a pattern.
	for _, ok := range []string{"R14", "R14.2", "R100.20", "F8", "S4", "REV3", "DOC5"} {
		if !regexp.MustCompile(rootID).MatchString(ok) {
			t.Errorf("root id pattern rejects %q, which model.ParseID accepts", ok)
		}
	}
	for _, bad := range []string{"R0", "R01", "r14", "R14.", "R14.0", "", "REV", "R14 ", "x"} {
		if regexp.MustCompile(rootID).MatchString(bad) {
			t.Errorf("root id pattern accepts %q, which model.ParseID rejects", bad)
		}
	}
	if !regexp.MustCompile(criterionID).MatchString("R14.2") {
		t.Errorf("criterion id pattern rejects R14.2")
	}
	if regexp.MustCompile(criterionID).MatchString("R14") {
		t.Errorf("criterion id pattern accepts R14, which is not a criterion id")
	}

	// Every schema file that has an `id` property must carry these exact strings.
	// Config has no id field, so it is skipped by that check, not exempted by name.
	for _, k := range schema.All() {
		doc := parse(t, k)
		props, _ := doc["properties"].(map[string]any)
		id, _ := props["id"].(map[string]any)
		if id == nil {
			continue
		}
		if got := id["pattern"]; got != rootID {
			t.Errorf("schema %s: id pattern = %v, want %q", k, got, rootID)
		}
		if k == schema.KindRequirement {
			crit, _ := props["criteria"].(map[string]any)
			items, _ := crit["items"].(map[string]any)
			cprops, _ := items["properties"].(map[string]any)
			cid, _ := cprops["id"].(map[string]any)
			if got := cid["pattern"]; got != criterionID {
				t.Errorf("schema %s: criteria id pattern = %v, want %q", k, got, criterionID)
			}
		}
	}
}

// parse returns the embedded schema for k as a JSON object.
func parse(t *testing.T, k schema.Kind) map[string]any {
	t.Helper()
	raw := schema.Get(k)
	if len(raw) == 0 {
		t.Fatalf("schema %s: Get() returned no bytes, want %s", k, schema.Name(k))
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("schema %s: %s is not a JSON object: %v", k, schema.Name(k), err)
	}
	return doc
}

// compareObject compares one schema object node with one Go struct type. kindName
// is the kind, extended with the field path for nested objects.
func compareObject(t *testing.T, kindName string, typ reflect.Type, node map[string]any, enums map[reflect.Type]enumSet) {
	t.Helper()
	propsAny, ok := node["properties"]
	if !ok {
		t.Errorf("schema %s: %s object has no properties", kindName, typ)
		return
	}
	props, ok := propsAny.(map[string]any)
	if !ok {
		t.Errorf("schema %s: %s properties = %v, want an object", kindName, typ, propsAny)
		return
	}
	required := requiredNames(t, kindName, node)

	type goField struct {
		name      string
		typ       reflect.Type
		omitempty bool
	}
	var fields []goField
	goNames := make(map[string]bool, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name, omitempty, ok := tagName(f.Tag)
		if !ok {
			continue
		}
		fields = append(fields, goField{name, f.Type, omitempty})
		goNames[name] = true
	}

	for _, f := range fields {
		propAny, ok := props[f.name]
		if !ok {
			t.Errorf("schema %s: field %s (%s) is a Go field but not a schema property: properties = %v", kindName, f.name, f.typ, sortedKeys(props))
			continue
		}
		prop, ok := propAny.(map[string]any)
		if !ok {
			t.Errorf("schema %s: field %s schema = %v, want an object", kindName, f.name, propAny)
			continue
		}

		// required must list exactly the fields without omitempty.
		if got, want := required[f.name], !f.omitempty; got != want {
			t.Errorf("schema %s: field %s required = %v, Go omitempty = %v", kindName, f.name, got, f.omitempty)
		}

		compareEnum(t, kindName, f.name, f.typ, prop, enums)
		compareType(t, kindName, f.name, f.typ, prop)
		compareNested(t, kindName, f.name, f.typ, prop, enums)
	}

	for _, name := range sortedKeys(props) {
		if !goNames[name] {
			t.Errorf("schema %s: field %s is a schema property but not a Go field of %s: Go fields = %v", kindName, name, typ, sortedSet(goNames))
		}
	}
}

// compareEnum makes the schema enum equal, in order, to the Go ...States()
// values of the field's type.
func compareEnum(t *testing.T, kindName, field string, typ reflect.Type, prop map[string]any, enums map[reflect.Type]enumSet) {
	t.Helper()
	set, isEnum := enums[typ]
	rawEnum, hasEnum := prop["enum"]
	if !isEnum {
		if hasEnum {
			t.Errorf("schema %s: field %s enum = %v, Go %s is not an enumerated type", kindName, field, rawEnum, typ)
		}
		return
	}
	if !hasEnum {
		t.Errorf("schema %s: field %s enum = <absent>, Go %s = %v", kindName, field, set.fn, set.vals)
		return
	}
	got := stringList(t, kindName, field, rawEnum)
	if !reflect.DeepEqual(got, set.vals) {
		t.Errorf("schema %s: field %s enum = %v, Go %s = %v", kindName, field, got, set.fn, set.vals)
	}
}

// compareType keeps the JSON type of each property in step with the Go type.
func compareType(t *testing.T, kindName, field string, typ reflect.Type, prop map[string]any) {
	t.Helper()
	want, ok := jsonType(typ)
	if !ok {
		return
	}
	if got := prop["type"]; got != want {
		t.Errorf("schema %s: field %s type = %v, Go %s = %v", kindName, field, got, typ, want)
	}
	switch typ.Kind() {
	case reflect.Slice, reflect.Array:
		if typ.Elem().Kind() == reflect.Uint8 {
			return
		}
		items, ok := prop["items"].(map[string]any)
		if !ok {
			t.Errorf("schema %s: field %s items = %v, want an object", kindName, field, prop["items"])
			return
		}
		if elemWant, ok := jsonType(typ.Elem()); ok && items["type"] != elemWant {
			t.Errorf("schema %s: field %s items.type = %v, Go %s element = %v", kindName, field, items["type"], typ, elemWant)
		}
	case reflect.Map:
		extra, ok := prop["additionalProperties"].(map[string]any)
		if !ok {
			t.Errorf("schema %s: field %s additionalProperties = %v, want a schema for the value type", kindName, field, prop["additionalProperties"])
			return
		}
		if valueWant, ok := jsonType(typ.Elem()); ok && extra["type"] != valueWant {
			t.Errorf("schema %s: field %s additionalProperties.type = %v, Go %s value = %v", kindName, field, extra["type"], typ, valueWant)
		}
	}
}

// compareNested recurses into an embedded object (struct, or array of struct)
// so nested criteria and options are checked as strictly as the root.
func compareNested(t *testing.T, kindName, field string, typ reflect.Type, prop map[string]any, enums map[reflect.Type]enumSet) {
	t.Helper()
	switch {
	case typ.Kind() == reflect.Slice && typ.Elem().Kind() == reflect.Struct:
		items, ok := prop["items"].(map[string]any)
		if !ok {
			return
		}
		if nodeType, _ := items["type"].(string); nodeType != "object" {
			return
		}
		compareObject(t, kindName+"."+field+"[]", typ.Elem(), items, enums)
	case typ.Kind() == reflect.Struct:
		if nodeType, _ := prop["type"].(string); nodeType != "object" {
			return
		}
		compareObject(t, kindName+"."+field, typ, prop, enums)
	}
}

func requiredNames(t *testing.T, kindName string, node map[string]any) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	raw, ok := node["required"]
	if !ok {
		t.Errorf("schema %s: object has no required array", kindName)
		return out
	}
	list, ok := raw.([]any)
	if !ok {
		t.Errorf("schema %s: required = %v, want an array", kindName, raw)
		return out
	}
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			t.Errorf("schema %s: required contains %v, want a string", kindName, v)
			continue
		}
		if out[s] {
			t.Errorf("schema %s: required lists %q twice", kindName, s)
		}
		out[s] = true
	}
	return out
}

// tagName reads the JSON name and whether the field is optional.
func tagName(tag reflect.StructTag) (name string, omitempty, ok bool) {
	raw := tag.Get("json")
	if raw == "" {
		return "", false, false
	}
	parts := strings.Split(raw, ",")
	if parts[0] == "" || parts[0] == "-" {
		return "", false, false
	}
	for _, opt := range parts[1:] {
		if opt == "omitempty" {
			omitempty = true
		}
	}
	return parts[0], omitempty, true
}

// jsonType is the JSON Schema type name for a Go type.
func jsonType(t reflect.Type) (string, bool) {
	switch t.Kind() {
	case reflect.String:
		return "string", true
	case reflect.Bool:
		return "boolean", true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer", true
	case reflect.Float32, reflect.Float64:
		return "number", true
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return "string", true // []byte is a base64 string in JSON
		}
		return "array", true
	case reflect.Struct, reflect.Map:
		return "object", true
	case reflect.Ptr:
		return jsonType(t.Elem())
	}
	return "", false
}

func stringList(t *testing.T, kindName, field string, raw any) []string {
	t.Helper()
	list, ok := raw.([]any)
	if !ok {
		t.Errorf("schema %s: field %s enum = %v, want an array", kindName, field, raw)
		return nil
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			t.Errorf("schema %s: field %s enum contains %v, want a string", kindName, field, v)
			continue
		}
		out = append(out, s)
	}
	return out
}

// openObjects lists the JSON pointer of every object node that leaves
// additionalProperties open.
func openObjects(node any, path string) []string {
	var out []string
	switch v := node.(type) {
	case map[string]any:
		if typ, _ := v["type"].(string); typ == "object" {
			if _, ok := v["additionalProperties"]; !ok {
				out = append(out, path)
			}
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, openObjects(v[k], path+"/"+k)...)
		}
	case []any:
		for i, child := range v {
			out = append(out, openObjects(child, fmt.Sprintf("%s/%d", path, i))...)
		}
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
