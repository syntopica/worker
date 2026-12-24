package jobs

import (
	"errors"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// checkOutputSchema returns the schema rule that failed and whether the
// output was accepted. Validation messages can contain the output itself.
func checkOutputSchema(input map[string]any, output any) (string, bool) {
	body := object(output)
	if body == nil {
		return "", false
	}
	schema := jobSchema(input)
	if schema == nil {
		return "", true
	}
	if !numbersFit(body["json"]) {
		return "", false
	}

	compiled, patterns, err := compileSchema(schema)
	if err != nil {
		return "", false
	}
	return validateOutputSchema(compiled, body["json"], patterns)
}

func validateOutputSchema(schema *jsonschema.Schema, value any, patterns *schemaRegexes) (string, bool) {
	clock := schemaClock{}
	clock.start(schema)
	err := schema.Validate(value)
	// A check cut short is indeterminate, including under `not` or `if`.
	if patterns.failed || clock.expired {
		return "", false
	}

	if err != nil {
		return failingSchemaPath(err), false
	}

	return "", true
}

func failingSchemaPath(err error) string {
	var failure *jsonschema.ValidationError
	if !errors.As(err, &failure) {
		return ""
	}
	unit := failure.DetailedOutput()
	for len(unit.Errors) > 0 && (unit.KeywordLocation == "" || strings.HasSuffix(unit.KeywordLocation, "/$ref")) {
		unit = &unit.Errors[0]
	}
	return unit.KeywordLocation
}
