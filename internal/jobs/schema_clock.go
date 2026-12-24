package jobs

import (
	"errors"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// schemaCheckTime bounds one output validation: references can double the work
// at every level, and an answer is checked while the store is held.
const schemaCheckTime = time.Second

var errSchemaTime = errors.New("jobs: output schema takes too long to check")

// schemaClock stops one output validation that takes too long.
type schemaClock struct {
	deadline time.Time
	expired  bool
}

// start makes every schema reachable from root look at the clock when entered.
// The library has no limit of its own; a format is the one check that runs
// before a schema goes into its references.
func (clock *schemaClock) start(root *jsonschema.Schema) {
	clock.deadline = time.Now().Add(schemaCheckTime)
	for _, schema := range reachableSchemas(root) {
		schema.Format = clock.format(schema.Format)
	}
}

// format has no name: the library runs its own check instead for some names.
func (clock *schemaClock) format(declared *jsonschema.Format) *jsonschema.Format {
	return &jsonschema.Format{Validate: func(value any) error {
		if clock.expired = clock.expired || time.Now().After(clock.deadline); clock.expired {
			return errSchemaTime
		}
		if declared == nil {
			return nil
		}
		return declared.Validate(value)
	}}
}
