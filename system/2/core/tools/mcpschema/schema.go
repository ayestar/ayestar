package mcpschema

import (
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

func For[T any]() *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Errorf("infer MCP tool schema: %w", err))
	}
	schema = schema.CloneSchemas()
	ExpandTypeUnions(schema)
	return schema
}

func ExpandTypeUnions(schema *jsonschema.Schema) {
	if schema == nil {
		return
	}
	fields := reflect.ValueOf(schema).Elem()
	for i := 0; i < fields.NumField(); i++ {
		switch child := fields.Field(i).Interface().(type) {
		case *jsonschema.Schema:
			ExpandTypeUnions(child)
		case []*jsonschema.Schema:
			for _, item := range child {
				ExpandTypeUnions(item)
			}
		case map[string]*jsonschema.Schema:
			for _, item := range child {
				ExpandTypeUnions(item)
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
			schema.AllOf = append(schema.AllOf, &jsonschema.Schema{AnyOf: branches})
		}
	}
}
