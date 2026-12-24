package tasks

import (
	"strings"
	"testing"
	"time"
)

func TestLastJSONObject(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		`say {"a": 1} and {"b": {"c": 2}} done`: `{"b": {"c": 2}}`,
		`{broken {"a": 1}`:                      `{"a": 1}`,
		`{"a": 1} trailing {`:                   `{"a": 1}`,
		"no object":                             "",
		"":                                      "",
	}

	for text, want := range cases {
		if got := lastJSON(text, '{'); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestAnUnclosedNestingIsGivenUpInTime(t *testing.T) {
	t.Parallel()

	started := time.Now()

	if got := lastJSON(`{"b": 1} `+strings.Repeat(`{"a":`, 200000), '{'); got != `{"b": 1}` {
		t.Errorf("object %q", got)
	}

	if took := time.Since(started); took > 20*time.Second {
		t.Errorf("the scan took %s", took)
	}
}
