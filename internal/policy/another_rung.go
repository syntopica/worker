package policy

import (
	"slices"

	"github.com/syntopica/worker/internal/config"
)

// AnotherRung reports whether an executor kind that gave a job no unusable
// answer can take it now, on some configured node: a runner that is not in
// cooling once the route's After has passed, OpenRouter below the queue's caps
// on a node that has a key, or the local model on a node whose memory holds it.
func AnotherRung(c *Candidate, cfg *config.Config, cooling, capped map[string]bool, now float64) bool {
	route := cfg.Queues[c.Queue].Runner
	runnerDue := route != nil && now-c.Created >= route.After.Seconds()
	for name := range cfg.Nodes {
		policy := cfg.Nodes[name]
		if runnerDue {
			if _, routed := RunnerRouteProfile(c, cfg, cooling, Node{Name: name, Trust: policy.Trust}); routed {
				return true
			}
		}
		if policy.OpenRouterKeyFile != "" && !capped[c.Queue] && OpenRouterMayTake(c, cfg, policy.Trust) {
			return true
		}
		if localMayTake(c, cfg, &policy) {
			return true
		}
	}
	return false
}

// localMayTake reports whether a node's own model could take an inference job
// and has not just given it an unusable answer.
func localMayTake(c *Candidate, cfg *config.Config, node *config.NodePolicy) bool {
	pin, known := cfg.Models[c.Model]
	if !known || pin.ColdGB > node.MemoryBudgetGB || RungSpent(c, kindOllama) {
		return false
	}
	return !slices.Contains(c.ExcludeProviders, kindOllama) && PrivacyAllows(cfg, c.Privacy, kindOllama, node.Trust)
}
