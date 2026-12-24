package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

var errTrailing = errors.New("text after the configuration")

// decodeStrict reads one JSON document and refuses a key into has no field for.
func decodeStrict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errTrailing
	}

	return nil
}
