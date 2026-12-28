package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

var errTrailing = errors.New("text after the configuration")

// decodeStrict reads one JSON document and refuses a key into has no field for.
func decodeStrict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(into); err != nil {
		// encoding/json has no type for this refusal, only the message.
		if field, found := strings.CutPrefix(err.Error(), "json: unknown field "); found {
			return UnknownFieldError(field)
		}

		var mistyped *json.UnmarshalTypeError
		if errors.As(err, &mistyped) && mistyped.Field != "" {
			return &InvalidError{Problem: "config.json: " + mistyped.Field + " has the wrong type", cause: err}
		}

		return &InvalidError{Problem: "config.json is not valid JSON", cause: err}
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return &InvalidError{Problem: "config.json has " + errTrailing.Error(), cause: errTrailing}
	}

	return nil
}
