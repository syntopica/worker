package jobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

func TestTheClockReachesEveryPlaceASchemaCanBe(t *testing.T) {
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
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			compiled, _, err := compileSchema(tc.schema)
			if err != nil {
				t.Fatal(err)
			}
			if found := reachableSchemas(compiled); len(found) != 2 {
				t.Fatalf("reachable = %d, want the schema and its subschema", len(found))
			}
			clock := schemaClock{}
			clock.start(compiled)
			compiled.Format = nil
			clock.deadline = time.Time{}
			if err := compiled.Validate(tc.answer); !clock.expired {
				t.Fatalf("the subschema never looked at the clock: %v", err)
			}
		})
	}
}

func TestASchemaThatCannotBeBoundedDoesNotCompile(t *testing.T) {
	t.Parallel()
	var deep any = map[string]any{"type": "string"}
	for range maxSchemaDepth {
		deep = map[string]any{"items": deep}
	}
	for name, tc := range map[string]struct {
		schema any
		want   error
	}{
		"deep":       {deep, errSchemaSize},
		"large":      {map[string]any{"enum": make([]any, maxSchemaValues)}, errSchemaSize},
		"number":     {map[string]any{"minimum": json.Number("1e1000000")}, errSchemaSize},
		"dynamicRef": {map[string]any{"$defs": map[string]any{"a": true}, "items": map[string]any{"$dynamicRef": "#/$defs/a"}}, errSchemaDynamic},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := compileSchema(tc.schema); !errors.Is(err, tc.want) {
				t.Fatalf("compileSchema() = %v, want %v", err, tc.want)
			}
		})
	}
}

// The library panics on the first and takes milliseconds per comparison on the others.
func TestAnAnswerWithAHugeNumberIsAViolation(t *testing.T) {
	t.Parallel()
	input := map[string]any{keySchema: map[string]any{"items": map[string]any{"multipleOf": json.Number("3")}}}
	for number, want := range map[string]bool{
		"3e2000000": false, "3E+999999": false, "3e-999999": false, "3" + strings.Repeat("0", maxNumberLength): false,
		"3e30": true, "12": true,
	} {
		if _, valid := checkOutputSchema(input, map[string]any{"json": []any{json.Number(number)}}); valid != want {
			t.Errorf("answer %.12s accepted = %t, want %t", number, valid, want)
		}
	}
}
