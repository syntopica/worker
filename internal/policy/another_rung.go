package policy

import (
	"slices"

	"github.com/syntopica/worker/internal/config"
)

// AnotherRung reports whether an executor kind that gave a job no unusable
// answer can take it now, on some configured node: a runner that is not in
// cooling, OpenRouter below the queue's caps on a node that has a key, or the
// local model.
func AnotherRung(c *Candidate, cfg *config.Config, cooling, capped map[string]bool) bool {
	for name := range cfg.Nodes {
		node := Node{Name: name, Trust: cfg.Nodes[name].Trust}
		if _, routed := RunnerRouteProfile(c, cfg, cooling, node); routed {
			return true
		}
		if cfg.Nodes[name].OpenRouterKeyFile != "" && !capped[c.Queue] && OpenRouterMayTake(c, cfg, node.Trust) {
			return true
		}
		if !RungSpent(c, kindOllama) && !slices.Contains(c.ExcludeProviders, kindOllama) &&
			PrivacyAllows(cfg, c.Privacy, kindOllama, node.Trust) {
			return true
		}
	}
	return false
}
