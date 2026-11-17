package main

import (
	"encoding/json"
	"testing"

	"mem/system/2/core/tools/mcpschema"

	"github.com/google/jsonschema-go/jsonschema"
)

func assertSingleTypes(t *testing.T, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	var walk func(any, string)
	walk = func(value any, path string) {
		switch node := value.(type) {
		case map[string]any:
			if _, multiple := node["type"].([]any); multiple {
				t.Errorf("multi-type schema published at %s: %v", path, node["type"])
			}
			for key, child := range node {
				walk(child, path+"/"+key)
			}
		case []any:
			for _, child := range node {
				walk(child, path+"/[]")
			}
		}
	}
	walk(decoded, "")
}

func TestTypeUnionRewritePreservesContract(t *testing.T) {
	minimum := 1
	cases := []struct {
		name     string
		schema   *jsonschema.Schema
		accepted []any
		rejected []any
	}{
		{name: "nullable array with item constraints", schema: &jsonschema.Schema{Types: []string{"null", "array"}, Items: &jsonschema.Schema{Type: "string"}, MinItems: &minimum}, accepted: []any{nil, []any{"x"}}, rejected: []any{[]any{}, []any{1}, "x", 1}},
		{name: "existing anyOf remains a separate constraint", schema: &jsonschema.Schema{Types: []string{"null", "string"}, AnyOf: []*jsonschema.Schema{{Type: "null"}, {Type: "string", MinLength: &minimum}}}, accepted: []any{nil, "x"}, rejected: []any{"", 1, []any{}}},
		{name: "empty anyOf stays false", schema: &jsonschema.Schema{Types: []string{"null", "string"}, AnyOf: []*jsonschema.Schema{}}, rejected: []any{nil, "x", 1}},
		{name: "union in referenced definition", schema: &jsonschema.Schema{Ref: "#/$defs/value", Defs: map[string]*jsonschema.Schema{"value": {Types: []string{"null", "integer"}}}}, accepted: []any{nil, 1}, rejected: []any{"1", 1.5}},
		{name: "nested properties and existing allOf", schema: &jsonschema.Schema{Type: "object", Properties: map[string]*jsonschema.Schema{"value": {Types: []string{"null", "array"}, Items: &jsonschema.Schema{Types: []string{"string", "integer"}}, AllOf: []*jsonschema.Schema{{MinItems: &minimum}}}}}, accepted: []any{map[string]any{"value": nil}, map[string]any{"value": []any{"x", 1}}}, rejected: []any{map[string]any{"value": []any{}}, map[string]any{"value": []any{false}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before, err := tc.schema.Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			converted := tc.schema.CloneSchemas()
			mcpschema.ExpandTypeUnions(converted)
			assertSingleTypes(t, converted)
			after, err := converted.Resolve(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, value := range tc.accepted {
				if before.Validate(value) != nil || after.Validate(value) != nil {
					t.Errorf("valid instance rejected: %#v", value)
				}
			}
			for _, value := range tc.rejected {
				if before.Validate(value) == nil || after.Validate(value) == nil {
					t.Errorf("invalid instance accepted: %#v", value)
				}
			}
		})
	}
	// Literal metadata can contain a key called type without being a schema.
	schema := &jsonschema.Schema{Types: []string{"null", "object"}, Description: "Keep this description.", Default: json.RawMessage(`{"type":["example","data"]}`), Examples: []any{map[string]any{"type": []string{"example"}}}}
	oldDefault := string(schema.Default)
	oldExamples, _ := json.Marshal(schema.Examples)
	mcpschema.ExpandTypeUnions(schema)
	newExamples, _ := json.Marshal(schema.Examples)
	if string(schema.Default) != oldDefault || string(oldExamples) != string(newExamples) || schema.Description != "Keep this description." {
		t.Fatal("schema conversion changed literal metadata")
	}
}
