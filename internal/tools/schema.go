package tools

import (
	"github.com/google/jsonschema-go/jsonschema"

	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
)

// This file is a small DSL for the JSON Schema of each tool's arguments. The
// SDK infers schemas from Go struct tags, but those tags can only carry
// descriptions; the original TypeScript server validated enums, ranges,
// defaults and unions through zod, so the schemas are spelled out here to
// keep that contract identical for clients.

// opt tweaks a schema after construction.
type opt func(*jsonschema.Schema)

// Desc sets the property description shown to the model.
func Desc(text string) opt {
	return func(s *jsonschema.Schema) { s.Description = text }
}

// Default sets the value applied when the argument is omitted.
func Default(v any) opt {
	return func(s *jsonschema.Schema) { s.Default = jsonx.Raw(v) }
}

// Enum restricts the argument to the given values.
func Enum(values ...string) opt {
	vals := make([]any, len(values))
	for i, v := range values {
		vals[i] = v
	}
	return func(s *jsonschema.Schema) { s.Enum = vals }
}

// Min sets the inclusive minimum.
func Min(v float64) opt { return func(s *jsonschema.Schema) { s.Minimum = jsonschema.Ptr(v) } }

// Max sets the inclusive maximum.
func Max(v float64) opt { return func(s *jsonschema.Schema) { s.Maximum = jsonschema.Ptr(v) } }

// ExclusiveMin sets the exclusive minimum (z.number().positive() is ExclusiveMin(0)).
func ExclusiveMin(v float64) opt {
	return func(s *jsonschema.Schema) { s.ExclusiveMinimum = jsonschema.Ptr(v) }
}

// Pattern requires the string to match the regular expression.
func Pattern(re string) opt { return func(s *jsonschema.Schema) { s.Pattern = re } }

func schemaOf(kind string, opts ...opt) *jsonschema.Schema {
	s := &jsonschema.Schema{Type: kind}
	for _, o := range opts {
		o(s)
	}
	return s
}

// String is a string argument.
func String(opts ...opt) *jsonschema.Schema { return schemaOf("string", opts...) }

// Integer is an integral number argument.
func Integer(opts ...opt) *jsonschema.Schema { return schemaOf("integer", opts...) }

// Number is any numeric argument.
func Number(opts ...opt) *jsonschema.Schema { return schemaOf("number", opts...) }

// Boolean is a true/false argument.
func Boolean(opts ...opt) *jsonschema.Schema { return schemaOf("boolean", opts...) }

// Array is an argument that is a list of items.
func Array(items *jsonschema.Schema, opts ...opt) *jsonschema.Schema {
	s := schemaOf("array", opts...)
	s.Items = items
	return s
}

// OneOf is an argument that may match any of the alternatives
// (z.union / z.or).
func OneOf(alternatives ...*jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{AnyOf: alternatives}
}

// with applies options to an existing schema, for the few schemas that are
// composed (a union that also needs a description).
func with(s *jsonschema.Schema, opts ...opt) *jsonschema.Schema {
	for _, o := range opts {
		o(s)
	}
	return s
}

// Prop is one named argument of an object schema.
type Prop struct {
	Name     string
	Schema   *jsonschema.Schema
	Required bool
}

// Required declares an argument that must be provided.
func Required(name string, s *jsonschema.Schema) Prop {
	return Prop{Name: name, Schema: s, Required: true}
}

// Optional declares an argument that may be omitted.
func Optional(name string, s *jsonschema.Schema) Prop { return Prop{Name: name, Schema: s} }

// Object is the schema of a tool's arguments, with the properties in the
// order they are declared. Unknown arguments are rejected.
func Object(props ...Prop) *jsonschema.Schema {
	s := &jsonschema.Schema{
		Type:                 "object",
		Properties:           make(map[string]*jsonschema.Schema, len(props)),
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
	}
	for _, p := range props {
		s.Properties[p.Name] = p.Schema
		s.PropertyOrder = append(s.PropertyOrder, p.Name)
		if p.Required {
			s.Required = append(s.Required, p.Name)
		}
	}
	return s
}
