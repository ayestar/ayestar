package main

import (
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

// toolSchema keeps the SDK's inferred contract, expressing type unions with
// anyOf instead of type arrays for clients that require single-type schemas.
func toolSchema[T any]() *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Errorf("infer MCP tool schema: %w", err))
	}
	schema = schema.CloneSchemas()
	expandTypeUnions(schema)
	return schema
}

func expandTypeUnions(schema *jsonschema.Schema) {
	if schema == nil {
		return
	}
	// Visit schema-bearing fields only. Defaults, examples, and other literal
	// JSON data must not be interpreted or rewritten as schemas.
	fields := reflect.ValueOf(schema).Elem()
	for i := 0; i < fields.NumField(); i++ {
		switch child := fields.Field(i).Interface().(type) {
		case *jsonschema.Schema:
			expandTypeUnions(child)
		case []*jsonschema.Schema:
			for _, item := range child {
				expandTypeUnions(item)
			}
		case map[string]*jsonschema.Schema:
			for _, item := range child {
				expandTypeUnions(item)
			}
		}
	}
	if len(schema.Types) == 1 {
		schema.Type = schema.Types[0]
		schema.Types = nil
	} else if len(schema.Types) > 1 {
		branches := make([]*jsonschema.Schema, 0, len(schema.Types))
		for _, kind := range schema.Types {
			branches = append(branches, &jsonschema.Schema{Type: kind})
		}
		schema.Types = nil
		if schema.AnyOf == nil {
			schema.AnyOf = branches
		} else {
			// Preserve an existing anyOf as an independent constraint, including an
			// empty anyOf (which deliberately accepts no values).
			schema.AllOf = append(schema.AllOf, &jsonschema.Schema{AnyOf: branches})
		}
	}
}
