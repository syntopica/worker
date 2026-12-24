package jobs

// jobSchema is the schema an input asks its answer to match, or nil.
func jobSchema(input map[string]any) any {
	if schema, found := input[keySchema]; found {
		return schema
	}
	return input[keyOutputSchema]
}
