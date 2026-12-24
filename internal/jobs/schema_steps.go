package jobs

import (
	"errors"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// maxSchemaSteps is about half a second of validation: references can double the
// work at every level, and an answer is checked while the store is held.
const maxSchemaSteps = 1_000_000

var errSchemaSteps = errors.New("jobs: output schema takes too many steps")

// schemaSteps counts the schemas entered during one output validation.
type schemaSteps struct {
	left int
}

// count starts a budget that every schema reachable from root takes one step
// from when entered.
// The library has no limit of its own; a format is the one check that runs
// before a schema goes into its references.
func (steps *schemaSteps) count(root *jsonschema.Schema) {
	steps.left = maxSchemaSteps
	counted := map[*jsonschema.Schema]bool{nil: true}
	for pending := []*jsonschema.Schema{root}; len(pending) > 0; {
		schema := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if counted[schema] {
			continue
		}
		counted[schema] = true
		schema.Format = steps.format(schema.Format)
		pending = append(pending, subschemas(schema)...)
	}
}

func (steps *schemaSteps) format(declared *jsonschema.Format) *jsonschema.Format {
	counting := &jsonschema.Format{}
	if declared != nil {
		counting.Name = declared.Name
	}
	counting.Validate = func(value any) error {
		steps.left--
		if steps.left < 0 {
			return errSchemaSteps
		}
		if declared == nil {
			return nil
		}
		return declared.Validate(value)
	}
	return counting
}
