package policy

import (
	"slices"

	"github.com/syntopica/worker/internal/config"
)

// OpenRouterMayTake reports whether a queue's OpenRouter route could take an
// inference job: the route maps the job's model, its class may go to
// OpenRouter, the job does not exclude it, and OpenRouter has not just given it an
// unusable answer. Some node must have a key.
func OpenRouterMayTake(c *Candidate, cfg *config.Config, trust string) bool {
	route := cfg.Queues[c.Queue].OpenRouter
	if route == nil || slices.Contains(c.ExcludeProviders, kindOpenRouter) || RungSpent(c, kindOpenRouter) {
		return false
	}
	keyed := false
	for name := range cfg.Nodes {
		keyed = keyed || cfg.Nodes[name].OpenRouterKeyFile != ""
	}
	_, mapped := route.Models[c.Model]
	return keyed && mapped && PrivacyAllows(cfg, c.Privacy, kindOpenRouter, trust)
}
