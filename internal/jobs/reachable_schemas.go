package jobs

import "github.com/santhosh-tekuri/jsonschema/v6"

// reachableSchemas lists root and every schema that validating against it can
// enter, each once.
func reachableSchemas(root *jsonschema.Schema) []*jsonschema.Schema {
	var found []*jsonschema.Schema
	seen := map[*jsonschema.Schema]bool{nil: true}
	for pending := []*jsonschema.Schema{root}; len(pending) > 0; {
		schema := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[schema] {
			continue
		}
		seen[schema] = true
		found = append(found, schema)
		pending = append(pending, subschemas(schema)...)
	}
	return found
}
