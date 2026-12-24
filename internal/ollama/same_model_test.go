package ollama_test

import (
	"testing"

	"github.com/syntopica/worker/internal/ollama"
)

func TestSameModelReadsNamesAsTheServerDoes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		one, other string
		want       bool
	}{
		{"model-a", "model-a:latest", true},
		{"Model-A:8B", "model-a:8b", true},
		{"host:5000/model", "host:5000/model:latest", true},
		{"model-a", "model-a:8b", false},
		{"model-a", "model-b", false},
	}

	for _, test := range cases {
		if got := ollama.SameModel(test.one, test.other); got != test.want {
			t.Errorf("%s and %s: %v", test.one, test.other, got)
		}
	}
}
