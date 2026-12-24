package tasks

import (
	"encoding/json"
	"strings"
)

// maxFailedScan bounds, in bytes, what the scan reads for values that turn out
// not to parse: each opening of a long unclosed nesting reads to its end.
const maxFailedScan = 64 << 20

// lastJSON is the last balanced JSON value in text that starts with the byte
// opening, a brace or a bracket, or empty: it scans from each one and keeps the
// last value that parses.
func lastJSON(text string, opening byte) string {
	last, failed := "", 0
	index := next(text, opening, 0)

	for index != -1 && failed < maxFailedScan {
		rest := strings.NewReader(text[index:])
		decoder := json.NewDecoder(rest)

		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			failed += len(text) - index - rest.Len()
			index = next(text, opening, index+1)

			continue
		}

		last = string(value)
		index = next(text, opening, index+int(decoder.InputOffset()))
	}

	return last
}

// next is the index of the first opening byte at or after from, or -1.
func next(text string, opening byte, from int) int {
	if found := strings.IndexByte(text[from:], opening); found != -1 {
		return from + found
	}

	return -1
}
