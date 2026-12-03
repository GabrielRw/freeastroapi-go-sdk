// Command specprep prepares the vendored OpenAPI document for oapi-codegen.
//
// oapi-codegen v2.8 reads OpenAPI 3.1 natively, so no 3.1 -> 3.0 downgrade is needed. Two
// deterministic rewrites keep its output correct and idiomatic; they change neither the
// operations nor the wire format:
//
//  1. Validation-only unions are dropped. FastAPI emits object-level constraints such as
//     `anyOf: [{required: [city]}, {required: [lat, lng]}]` ("a city or coordinates"). Every
//     member only adds constraints, so the union describes validation, not shape (the other
//     SDKs ignore it for typing too). oapi-codegen would otherwise turn the request into a
//     union type whose MarshalJSON sends "field": null for every unset untyped field, which
//     the API rejects.
//  2. `const` schemas without a `type` get the type of their value, so a field such as
//     `renderer: {const: "default"}` becomes an optional string enum rather than interface{}.
//  3. In an `additionalProperties` union of two or more types plus `null`, the `null` member
//     is dropped. oapi-codegen v2.8 would otherwise declare the map values as pointers but
//     generate accessors for plain values, which does not compile. The union still decodes
//     a JSON null (it keeps the raw value).
//  4. A string enum with a value that would become one of the hand-written names in package api
//     (api/doc.go: Date, DateFormat, UUID, Email, File) gets `x-enum-varnames` prefixed with its
//     property or schema name. oapi-codegen names enum constants after their values without a
//     prefix and does not see api/doc.go, so `boundary_precision: {enum: [date, datetime]}`
//     would otherwise declare a constant Date that clashes with the Date type. Only these
//     enums are renamed: prefixing every enum would rename the SDK's existing constants.
//
// Usage: specprep IN OUT
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: specprep IN OUT")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "specprep:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	var stats stats
	prepare(doc, &stats)
	reserveEnumNames(doc, "", &stats)
	result, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(result, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "specprep: dropped %d validation-only unions, typed %d const schemas, dropped null from %d map-value unions, named %d enums that clashed with api/doc.go\n", stats.unions, stats.consts, stats.mapNulls, stats.enums)
	return nil
}

type stats struct{ unions, consts, mapNulls, enums int }

// constraintKeys may appear in a union member that only adds validation.
var constraintKeys = map[string]bool{
	"required": true, "not": true, "title": true, "description": true,
	"minProperties": true, "maxProperties": true,
}

// prepare rewrites schemas in place. Example values are left untouched.
func prepare(node any, s *stats) {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			prepare(item, s)
		}
	case map[string]any:
		for _, key := range []string{"anyOf", "oneOf"} {
			if members, ok := v[key].([]any); ok && validationOnly(members) {
				delete(v, key)
				s.unions++
			}
		}
		if extra, ok := v["additionalProperties"].(map[string]any); ok {
			for _, key := range []string{"anyOf", "oneOf"} {
				if members, ok := extra[key].([]any); ok {
					if kept := withoutNull(members); len(kept) >= 2 && len(kept) < len(members) {
						extra[key] = kept
						s.mapNulls++
					}
				}
			}
		}
		if c, ok := v["const"]; ok {
			if _, typed := v["type"]; !typed {
				if t := jsonType(c); t != "" {
					v["type"] = t
					s.consts++
				}
			}
		}
		for key, child := range v {
			switch key {
			case "example", "examples", "const", "enum":
				continue // values, not schemas
			case "properties":
				// Keys are field names (which may be "example" or "enum"); values are schemas.
				if props, ok := child.(map[string]any); ok {
					for _, schema := range props {
						prepare(schema, s)
					}
					continue
				}
			}
			prepare(child, s)
		}
	}
}

// withoutNull returns members without {"type": "null"}.
func withoutNull(members []any) []any {
	kept := make([]any, 0, len(members))
	for _, m := range members {
		if obj, ok := m.(map[string]any); ok && len(obj) == 1 && obj["type"] == "null" {
			continue
		}
		kept = append(kept, m)
	}
	return kept
}

func validationOnly(members []any) bool {
	if len(members) == 0 {
		return false
	}
	for _, m := range members {
		obj, ok := m.(map[string]any)
		if !ok || len(obj) == 0 {
			return false
		}
		for key := range obj {
			if !constraintKeys[key] {
				return false
			}
		}
	}
	return true
}

func jsonType(v any) string {
	switch x := v.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		if _, err := x.Int64(); err == nil {
			return "integer"
		}
		return "number"
	}
	return ""
}

// reservedNames are the exported names declared by hand in package api (api/doc.go), lower-cased
// with separators removed, as an enum value would be before it becomes a constant name.
var reservedNames = map[string]bool{"date": true, "dateformat": true, "uuid": true, "email": true, "file": true}

// reserveEnumNames walks the document; owner is the nearest property or component schema name,
// which prefixes the constant names of an enum that would clash with a reserved name.
func reserveEnumNames(node any, owner string, s *stats) {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			reserveEnumNames(item, owner, s)
		}
	case map[string]any:
		if values, ok := v["enum"].([]any); ok && owner != "" {
			if _, named := v["x-enum-varnames"]; !named && clashes(values) {
				if names := prefixedNames(owner, values); names != nil {
					v["x-enum-varnames"] = names
					s.enums++
				}
			}
		}
		for key, child := range v {
			switch key {
			case "example", "examples", "const", "enum", "default":
				continue // values, not schemas
			case "properties", "schemas":
				if named, ok := child.(map[string]any); ok {
					for name, schema := range named {
						reserveEnumNames(schema, name, s)
					}
					continue
				}
			}
			reserveEnumNames(child, owner, s)
		}
	}
}

func clashes(values []any) bool {
	for _, value := range values {
		if str, ok := value.(string); ok && reservedNames[strings.ToLower(identifierWords(str, ""))] {
			return true
		}
	}
	return false
}

// prefixedNames returns owner+value names in CamelCase, or nil if a value is not a string.
func prefixedNames(owner string, values []any) []any {
	prefix := identifierWords(owner, "")
	names := make([]any, 0, len(values))
	for _, value := range values {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		names = append(names, prefix+identifierWords(str, "Empty"))
	}
	return names
}

// identifierWords joins the letter and digit runs of s, each capitalised ("boundary_precision"
// -> "BoundaryPrecision"); empty is returned when s has none.
func identifierWords(s, empty string) string {
	var b strings.Builder
	upper := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		b.WriteRune(r)
	}
	if b.Len() == 0 {
		return empty
	}
	return b.String()
}
