package ollama

import "strings"

// SameModel reports whether two names are one model to the server: it ignores
// letter case, and a name without a tag means latest. /api/ps always lists the
// tag.
func SameModel(one, other string) bool {
	return strings.EqualFold(tagged(one), tagged(other))
}

// tagged is a model name with its tag. A colon before the last slash is a
// registry's port.
func tagged(name string) string {
	if strings.Contains(name[strings.LastIndexByte(name, '/')+1:], ":") {
		return name
	}

	return name + ":latest"
}
