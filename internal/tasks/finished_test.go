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

func TestOnlyANarratingRunnersProseYieldsAnObject(t *testing.T) {
	t.Parallel()

	const answer = `Use {"a": 1} here.`

	output := (&finished{cli: codex(), answer: answer, schema: `{}`}).output()
	if raw, _ := output["json"].(json.RawMessage); output["text"] != answer || raw != nil {
		t.Errorf("output %v; want the prose and no JSON", output)
	}
}

func TestANarratedAnswerIsReducedOnlyWhenTheTaskHasASchema(t *testing.T) {
	t.Parallel()

	const (
		narrates = `cat > /dev/null; printf '{"is_error": false, "result": "Here: {\\"a\\": 1}."}'`
		object   = `{"a": 1}`
	)

	for input, want := range map[string]string{
		`{"prompt": "p"}`: "Here: " + object + ".",
		`{"prompt": "p", "output_schema": {"type": "object"}}`: object,
	} {
		report, _ := attempted(t.Context(), fake(t, "cursor", narrates), input, &fakeLink{})
		if endingOf(report) != "succeeded/" || report.Output["text"] != want {
			t.Errorf("%s: %s with %v, want %q", input, endingOf(report), report.Output, want)
		}
	}
}
