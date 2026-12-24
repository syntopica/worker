package policy_test

import (
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/policy"
)

func TestAnotherRungCountsOnlyExecutorsThatCanTakeTheJobNow(t *testing.T) {
	t.Parallel()

	spent := func(kinds ...string) func(*policy.Candidate) {
		return func(c *policy.Candidate) { c.Privacy, c.Unusable = "public", kinds }
	}
	resting, capped := map[string]bool{"agy": true, "codex": true}, map[string]bool{bulk: true}
	cases := map[string]struct {
		job             *policy.Candidate
		change          func(*config.Config)
		cooling, capped map[string]bool
		now             float64
		want            bool
	}{
		"the local model":          {cand("a", spent("runner", "openrouter")), nil, nil, nil, 0, true},
		"a model no node can hold": {cand("a", spent("runner", "openrouter")), oversized, nil, nil, 0, false},
		"a model left out":         {cand("a", spent("runner", "openrouter")), func(cfg *config.Config) { cfg.Models = nil }, nil, nil, 0, false},
		"the local model excluded": {cand("a", spent("runner", "openrouter"), func(c *policy.Candidate) {
			c.ExcludeProviders = []string{"ollama"}
		}), nil, nil, nil, 0, false},
		"the runner":           {cand("a", spent("ollama", "openrouter")), nil, nil, nil, 100, true},
		"a runner not due yet": {cand("a", spent("ollama", "openrouter")), nil, nil, nil, 99, false},
		"a resting runner":     {cand("a", spent("ollama", "openrouter")), nil, resting, nil, 100, false},
		"OpenRouter":           {cand("a", spent("ollama", "runner")), nil, nil, nil, 0, true},
		"OpenRouter capped":    {cand("a", spent("ollama", "runner")), nil, nil, capped, 0, false},
		"OpenRouter, no key":   {cand("a", spent("ollama", "runner")), keyless, nil, nil, 0, false},
		"every executor spent": {cand("a", spent("ollama", "runner", "openrouter")), nil, nil, nil, 100, false},
	}

	for name, c := range cases {
		cfg := routed()
		if c.change != nil {
			c.change(cfg)
		}

		if got := policy.AnotherRung(c.job, cfg, c.cooling, c.capped, c.now); got != c.want {
			t.Errorf("%s: another rung = %v", name, got)
		}
	}
}

func TestNoJobIsHeldForAnOpenRouterWithoutAKey(t *testing.T) {
	t.Parallel()

	cfg := routed()
	keyless(cfg)

	resting := map[string]bool{"agy": true, "codex": true}
	if policy.HeldForRemote(cand("a", public), cfg, resting, nil, owner(), 1) {
		t.Error("held for a rung no node can run")
	}
}

func oversized(cfg *config.Config) {
	cfg.Models = map[string]config.ModelPin{modelA: {Name: modelA, ColdGB: 100}}
}

func keyless(cfg *config.Config) {
	cfg.Nodes = map[string]config.NodePolicy{"node-a": {Name: "node-a", Trust: "owner", MemoryBudgetGB: 44}}
}
