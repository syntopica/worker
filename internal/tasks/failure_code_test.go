package tasks

import (
	"strings"
	"testing"
)

func TestTheTailOfARunnersMessagesNamesTheFailure(t *testing.T) {
	t.Parallel()

	cases := map[string]reason{
		"ERROR: unexpected status 401 Unauthorized": runnerAuth,
		"error: 429 Too Many Requests":              rateLimited,
		"stream disconnected before completion":     runnerUnavailable,
		"HTTP 503 from upstream":                    runnerUnavailable,
		"model m-1 is not recognized as a known model or custom model in settings\nAvailable models:" +
			strings.Repeat("\n  Another Model (High)", 200): unknownModel,
		"There's an issue with the selected model (m-1). It may not exist": unknownModel,
		"panic: something else": runnerFailed,
		"":                      runnerFailed,
		"401 unauthorized" + strings.Repeat("x", 5000): runnerFailed,
	}

	for messages, want := range cases {
		if got := failureCode(messages); got != want {
			t.Errorf("%.40q: %s", messages, got)
		}
	}
}
