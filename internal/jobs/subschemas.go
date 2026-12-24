package jobs

import (
	"maps"
	"slices"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// subschemas lists every schema that validating against this one can enter;
// the list can hold nil.
func subschemas(schema *jsonschema.Schema) []*jsonschema.Schema {
	found := slices.Concat(schema.AllOf, schema.AnyOf, schema.OneOf, schema.PrefixItems, []*jsonschema.Schema{
		schema.Ref, schema.RecursiveRef, schema.Not, schema.If, schema.Then, schema.Else,
		schema.PropertyNames, schema.UnevaluatedProperties,
		schema.Contains, schema.Items2020, schema.UnevaluatedItems, schema.ContentSchema,
	})
	if schema.DynamicRef != nil {
		found = append(found, schema.DynamicRef.Ref)
	}
	found = slices.AppendSeq(found, maps.Values(schema.Properties))
	found = slices.AppendSeq(found, maps.Values(schema.PatternProperties))
	found = slices.AppendSeq(found, maps.Values(schema.DependentSchemas))
	mixed := []any{schema.AdditionalProperties, schema.Items, schema.AdditionalItems}
	for _, value := range slices.AppendSeq(mixed, maps.Values(schema.Dependencies)) {
		switch typed := value.(type) {
		case *jsonschema.Schema:
			found = append(found, typed)
		case []*jsonschema.Schema:
			found = append(found, typed...)
		}
	}
	return found
}
