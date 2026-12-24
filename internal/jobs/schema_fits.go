package jobs

// Compiling takes quadratic time in the values of a schema and worse in its
// nesting: 4,000 levels take minutes.
const (
	maxSchemaValues = 10_000
	maxSchemaDepth  = 100
)

// schemaFits reports whether a decoded schema is small enough to compile.
func schemaFits(schema any) bool {
	left := maxSchemaValues
	return valueFits(schema, maxSchemaDepth, &left) && numbersFit(schema)
}

func valueFits(value any, depth int, left *int) bool {
	*left--
	if *left < 0 || depth == 0 {
		return false
	}
	switch typed := value.(type) {
	case map[string]any:
		for _, member := range typed {
			if !valueFits(member, depth-1, left) {
				return false
			}
		}
	case []any:
		for _, member := range typed {
			if !valueFits(member, depth-1, left) {
				return false
			}
		}
	}
	return true
}
