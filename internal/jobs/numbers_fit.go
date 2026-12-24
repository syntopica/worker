package jobs

import (
	"encoding/json"
	"strconv"
	"strings"
)

// The schema library compares numbers exactly, digit by digit. An exponent of a
// million makes every comparison slow, and a larger one makes it panic.
const (
	maxNumberLength   = 100
	maxNumberExponent = 400
)

// numbersFit reports whether every number in a decoded value is cheap to compare.
func numbersFit(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for _, member := range typed {
			if !numbersFit(member) {
				return false
			}
		}
	case []any:
		for _, member := range typed {
			if !numbersFit(member) {
				return false
			}
		}
	case json.Number:
		return numberFits(typed)
	}
	return true
}

func numberFits(number json.Number) bool {
	if len(number) > maxNumberLength {
		return false
	}
	_, written, scaled := strings.Cut(strings.ToLower(number.String()), "e")
	if !scaled {
		return true
	}
	exponent, err := strconv.Atoi(written)
	return err == nil && exponent >= -maxNumberExponent && exponent <= maxNumberExponent
}
