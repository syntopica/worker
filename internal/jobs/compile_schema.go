package jobs

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	schemaLocation         = "https://worker.invalid/job-schema"
	schemaRegexMatchBudget = 100 * time.Millisecond
)

var (
	errSchemaSize    = errors.New("jobs: output schema is too large or too deep")
	errSchemaDynamic = errors.New("jobs: output schema has a dynamic reference")
)

// compileSchema prepares a job's schema, reading no other resource, and
// returns the budget its patterns share.
func compileSchema(schema any) (*jsonschema.Schema, *schemaRegexes, error) {
	if !schemaFits(schema) {
		return nil, nil, errSchemaSize
	}
	patterns := &schemaRegexes{remaining: schemaRegexMatchBudget}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(schemaLoader{})
	compiler.UseRegexpEngine(patterns.compile)
	if err := compiler.AddResource(schemaLocation, currentSchema(schema)); err != nil {
		return nil, nil, fmt.Errorf("add output schema: %w", err)
	}
	compiled, err := compiler.Compile(schemaLocation)
	if err != nil {
		return nil, nil, fmt.Errorf("compile output schema: %w", err)
	}
	for _, reached := range reachableSchemas(compiled) {
		if reached.DynamicRef != nil || reached.RecursiveRef != nil {
			return nil, nil, errSchemaDynamic
		}
	}
	return compiled, patterns, nil
}

// currentSchema keeps root validation on the contract's draft even when a
// producer includes a draft hint. Invalid non-string hints still fail schema
// validation and local references still resolve inside the supplied schema.
func currentSchema(schema any) any {
	fields := object(schema)
	if _, hinted := fields["$schema"].(string); !hinted {
		return schema
	}
	current := maps.Clone(fields)
	delete(current, "$schema")
	return current
}
