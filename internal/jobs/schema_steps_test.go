package jobs

import (
	"fmt"
	"testing"
	"time"
)

// Each level asks for the one below it twice, so the work doubles per level.
func TestADoublingSchemaIsCutShort(t *testing.T) {
	t.Parallel()
	const depth = 60
	for keyword, answer := range map[string]any{"allOf": "text", "anyOf": 7} {
		t.Run(keyword, func(t *testing.T) {
			t.Parallel()
			levels := map[string]any{"d0": map[string]any{"type": "string"}}
			for level := 1; level <= depth; level++ {
				below := map[string]any{"$ref": fmt.Sprintf("#/$defs/d%d", level-1)}
				levels[fmt.Sprintf("d%d", level)] = map[string]any{keyword: []any{below, below}}
			}
			schema := map[string]any{"$defs": levels, "not": map[string]any{"$ref": fmt.Sprintf("#/$defs/d%d", depth)}}

			started := time.Now()
			path, valid := checkOutputSchema(map[string]any{keySchema: schema}, map[string]any{"json": answer})
			if valid || path != "" {
				t.Fatalf("accepted = %t, path = %q", valid, path)
			}
			t.Logf("cut short after %v", time.Since(started))
		})
	}
}

func TestStepsReachEveryPlaceASchemaCanBe(t *testing.T) {
	t.Parallel()
	leaf := map[string]any{"type": "string"}
	cases := map[string]struct{ schema, answer any }{
		"properties":            {map[string]any{"properties": map[string]any{"a": leaf}}, map[string]any{"a": "x"}},
		"patternProperties":     {map[string]any{"patternProperties": map[string]any{"a": leaf}}, map[string]any{"a": "x"}},
		"additionalProperties":  {map[string]any{"additionalProperties": leaf}, map[string]any{"a": "x"}},
		"unevaluatedProperties": {map[string]any{"unevaluatedProperties": leaf}, map[string]any{"a": "x"}},
		"propertyNames":         {map[string]any{"propertyNames": leaf}, map[string]any{"a": "x"}},
		"dependentSchemas":      {map[string]any{"dependentSchemas": map[string]any{"a": map[string]any{"type": "object"}}}, map[string]any{"a": "x"}},
		"items":                 {map[string]any{"items": leaf}, []any{"x"}},
		"prefixItems":           {map[string]any{"prefixItems": []any{leaf}}, []any{"x"}},
		"contains":              {map[string]any{"contains": leaf}, []any{"x"}},
		"if":                    {map[string]any{"if": leaf}, "x"},
		"dynamicRef":            {map[string]any{"$defs": map[string]any{"a": leaf}, "$dynamicRef": "#/$defs/a"}, "x"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			compiled, _, err := compileSchema(tc.schema)
			if err != nil {
				t.Fatal(err)
			}
			steps := schemaSteps{}
			steps.count(compiled)
			if err := compiled.Validate(tc.answer); err != nil {
				t.Fatal(err)
			}
			if taken := maxSchemaSteps - steps.left; taken != 2 {
				t.Fatalf("steps = %d, want the schema and its subschema", taken)
			}
		})
	}
}
