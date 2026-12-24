package tasks

import "encoding/json"

// narratedJSON is the JSON value a narrated answer ends with, or empty: the
// last object, or the last array when the task's schema asks for one.
func narratedJSON(answer, schema string) string {
	var wanted struct {
		Type any `json:"type"`
	}

	if json.Unmarshal([]byte(schema), &wanted) == nil && wanted.Type == "array" {
		if array := lastJSON(answer, '['); array != "" {
			return array
		}
	}

	return lastJSON(answer, '{')
}
