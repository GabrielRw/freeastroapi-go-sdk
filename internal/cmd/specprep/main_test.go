package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	in := `{
	  "components": {"schemas": {
	    "Req": {
	      "type": "object",
	      "anyOf": [{"required": ["city"]}, {"required": ["lat", "lng"]}],
	      "properties": {
	        "renderer": {"const": "default", "default": "default"},
	        "level": {"const": 2},
	        "ratio": {"const": 0.5},
	        "flag": {"const": true},
	        "typed": {"const": "x", "type": "string"},
	        "example": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
	        "shape": {"anyOf": [{"type": "string"}, {"type": "null"}]}
	      },
	      "example": {"anyOf": [{"required": ["kept"]}]}
	    },
	    "Row": {
	      "type": "object",
	      "additionalProperties": {"anyOf": [{"type": "string"}, {"$ref": "#/components/schemas/Cell"}, {"type": "null"}]}
	    },
	    "Angles": {
	      "type": "object",
	      "additionalProperties": {"anyOf": [{"$ref": "#/components/schemas/Cell"}, {"type": "null"}]}
	    }
	  }}
	}`
	dec := json.NewDecoder(strings.NewReader(in))
	dec.UseNumber() // as run does
	var doc any
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	var s stats
	prepare(doc, &s)
	req := doc.(map[string]any)["components"].(map[string]any)["schemas"].(map[string]any)["Req"].(map[string]any)
	if _, ok := req["anyOf"]; ok {
		t.Error("validation-only anyOf kept")
	}
	if _, ok := req["example"].(map[string]any)["anyOf"]; !ok {
		t.Error("example value rewritten")
	}
	props := req["properties"].(map[string]any)
	types := map[string]string{"renderer": "string", "level": "integer", "ratio": "number", "flag": "boolean", "typed": "string"}
	for name, want := range types {
		if got := props[name].(map[string]any)["type"]; got != want {
			t.Errorf("%s: type %v, want %s", name, got, want)
		}
	}
	if _, ok := props["example"].(map[string]any)["oneOf"]; !ok {
		t.Error("real union in a property named example dropped")
	}
	if !reflect.DeepEqual(props["shape"].(map[string]any)["anyOf"], []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}}) {
		t.Error("nullable union changed")
	}
	schemas := doc.(map[string]any)["components"].(map[string]any)["schemas"].(map[string]any)
	row := schemas["Row"].(map[string]any)["additionalProperties"].(map[string]any)["anyOf"].([]any)
	if len(row) != 2 {
		t.Errorf("map-value union kept null: %v", row)
	}
	angles := schemas["Angles"].(map[string]any)["additionalProperties"].(map[string]any)["anyOf"].([]any)
	if len(angles) != 2 {
		t.Errorf("nullable map value changed: %v", angles)
	}
	if s.unions != 1 || s.consts != 4 || s.mapNulls != 1 {
		t.Errorf("stats %+v", s)
	}
}

func TestReserveEnumNames(t *testing.T) {
	in := `{
	  "components": {"schemas": {
	    "DashaRequest": {
	      "type": "object",
	      "properties": {
	        "boundary_precision": {"type": "string", "enum": ["date", "datetime"], "default": "date"},
	        "nullable_kind": {"anyOf": [{"type": "string", "enum": ["file", "url"]}, {"type": "null"}]},
	        "named": {"type": "string", "enum": ["date"], "x-enum-varnames": ["Custom"]},
	        "house_system": {"type": "string", "enum": ["placidus", "whole_sign"]},
	        "level": {"type": "integer", "enum": [1, 2]}
	      },
	      "example": {"boundary_precision": "date"}
	    },
	    "Format": {"type": "string", "enum": ["uuid", "e-mail"]}
	  }}
	}`
	var doc any
	if err := json.Unmarshal([]byte(in), &doc); err != nil {
		t.Fatal(err)
	}
	var s stats
	reserveEnumNames(doc, "", &s)
	schemas := doc.(map[string]any)["components"].(map[string]any)["schemas"].(map[string]any)
	props := schemas["DashaRequest"].(map[string]any)["properties"].(map[string]any)
	names := func(schema any) any { return schema.(map[string]any)["x-enum-varnames"] }
	if got := names(props["boundary_precision"]); !reflect.DeepEqual(got, []any{"BoundaryPrecisionDate", "BoundaryPrecisionDatetime"}) {
		t.Errorf("boundary_precision: %v", got)
	}
	if got := names(props["nullable_kind"].(map[string]any)["anyOf"].([]any)[0]); !reflect.DeepEqual(got, []any{"NullableKindFile", "NullableKindUrl"}) {
		t.Errorf("nullable_kind: %v", got)
	}
	if got := names(schemas["Format"]); !reflect.DeepEqual(got, []any{"FormatUuid", "FormatEMail"}) {
		t.Errorf("Format: %v", got)
	}
	if got := names(props["named"]); !reflect.DeepEqual(got, []any{"Custom"}) {
		t.Errorf("existing x-enum-varnames replaced: %v", got)
	}
	for _, name := range []string{"house_system", "level"} {
		if got := names(props[name]); got != nil {
			t.Errorf("%s renamed without a clash: %v", name, got)
		}
	}
	if s.enums != 3 {
		t.Errorf("stats %+v", s)
	}
}

func TestJSONType(t *testing.T) {
	for v, want := range map[any]string{"s": "string", true: "boolean", json.Number("2"): "integer", json.Number("0.5"): "number"} {
		if got := jsonType(v); got != want {
			t.Errorf("jsonType(%v) = %q, want %q", v, got, want)
		}
	}
}
