package ollama

import "bytes"

// refusalCode is context_too_small for a refusal, by Ollama or a server it
// runs, of a prompt that does not fit, else the code given. The text itself is
// never kept.
func refusalCode(raw []byte, otherwise string) string {
	raw = bytes.ToLower(raw)
	for _, phrase := range []string{"exceed_context_size", "context size", "context length"} {
		if bytes.Contains(raw, []byte(phrase)) {
			return "context_too_small"
		}
	}

	return otherwise
}
