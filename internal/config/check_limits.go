package config

import (
	"errors"
	"fmt"
)

var errLimit = errors.New("is below its minimum")

// checkLimits refuses a number that would stop the work it limits or let all of
// it through. max_outstanding may be zero, which closes a queue to new jobs.
func checkLimits(config *Config) error {
	// Each entry is a value and its minimum.
	limits := map[string][2]float64{
		"max_payload_bytes":       {float64(config.MaxPayloadBytes), 1},
		"max_split":               {float64(config.MaxSplit), 2},
		"max_parked_runs":         {float64(config.MaxParkedRuns), 1},
		"split_after_preemptions": {float64(config.SplitAfterPreemptions), 1},
		"max_uncharged_requeues":  {float64(config.MaxUnchargedRequeues), 0},
	}

	for name, model := range config.Models {
		limits["model "+name+": num_ctx"] = [2]float64{float64(model.NumCtx), 1}
		limits["model "+name+": cold_gb"] = [2]float64{model.ColdGB, 0}
		limits["model "+name+": warm_gb"] = [2]float64{model.WarmGB, 0}
	}

	for name := range config.Nodes {
		node := config.Nodes[name]
		limits["node "+name+": memory_budget_gb"] = [2]float64{node.MemoryBudgetGB, 0}
		limits["node "+name+": idle_threshold_s"] = [2]float64{node.IdleThreshold.Seconds(), 0}
	}

	for name := range config.Queues {
		queue := config.Queues[name]
		limits["queue "+name+": weight"] = [2]float64{float64(queue.Weight), 1}
		limits["queue "+name+": max_outstanding"] = [2]float64{float64(queue.MaxOutstanding), 0}
		limits["queue "+name+": unacked_ttl_hours"] = [2]float64{float64(queue.UnackedTTLHours), 1}
		limits["queue "+name+": parked_min_idle_s"] = [2]float64{queue.ParkedMinIdle.Seconds(), 0}
		limits["queue "+name+": max_model_age_s"] = [2]float64{queue.MaxModelAge.Seconds(), 0}
		limits["queue "+name+": local_after_s"] = [2]float64{queue.LocalAfter.Seconds(), 0}
	}

	for name, limit := range limits {
		if limit[0] < limit[1] {
			return fmt.Errorf("config: %s %w (%g)", name, errLimit, limit[1])
		}
	}

	return nil
}
