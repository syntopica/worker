package tasks

import (
	"encoding/json"
	"testing"
	"unicode/utf8"
)

func TestAnAnswerWithAStrayByteIsStillValidUTF8(t *testing.T) {
	t.Parallel()

	const stray = `while [ $# -gt 1 ]; do [ "$1" = "-o" ] && printf '{"a": "x\377y"}' > "$2"; shift; done`

	report, _ := attempted(t.Context(), fake(t, "codex", stray), `{"prompt": "p"}`, &fakeLink{})

	body, err := json.Marshal(report)
	if err != nil || !utf8.Valid(body) {
		t.Fatalf("the coordinator refuses this completion: %q, %v", body, err)
	}

	if got := answerOf(t, report)["a"]; got != "x\uFFFDy" {
		t.Errorf("answer %q", got)
	}
}
