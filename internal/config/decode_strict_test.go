package config

import (
	"strings"
	"testing"
)

func TestAKeyTheEngineDoesNotKnowIsRefusedByName(t *testing.T) {
	t.Parallel()

	class := object{"executors": []string{"ollama"}, "trust": []string{"owner"}}
	cases := map[string]struct {
		data object
		name string
	}{
		"top level":       {with("privcy", object{"internal": class}), "privcy"},
		"in a class":      {with("privacy", object{"internal": object{"executers": []string{"ollama"}}}), "executers"},
		"unknown class":   {with("privacy", object{"internl": class}), "internl"},
		"in a queue":      {queueWith(object{"run_wen": "idle"}), "run_wen"},
		"in a profile":    {with("profiles", object{"p": object{"runner": "codex", "privcy": []string{"public"}}}), "privcy"},
		"in a route":      {queueWith(object{"openrouter": object{"zrd": true}}), "zrd"},
		"in a runner":     {with("runners", object{"codex": object{"cooldown": 5}}), "cooldown"},
		"in shadowing":    {queueWith(object{"shadow": object{"rates": 1}}), "rates"},
		"in a tier route": {queueWith(object{"tiers": object{"strong": object{"model": "m"}}}), "model"},
	}

	for name, test := range cases {
		if _, err := Load(writeConfig(t, test.data)); err == nil || !strings.Contains(err.Error(), `"`+test.name+`"`) {
			t.Errorf("%s: %v, want a refusal that names %q", name, err, test.name)
		}
	}

	if err := decodeStrict([]byte(`{} {}`), &rawConfig{}); err == nil {
		t.Error("a second document was ignored")
	}
}
