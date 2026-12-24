package config

import (
	"errors"
	"fmt"
)

const (
	defaultIdleThresholdS = 300
	defaultMinFreePct     = 15.0
	maxRemoteSlots        = 16
)

var errRemoteSlots = errors.New("remote_slots must be at most 16")

// parseNode builds one node policy, applying the defaults.
func parseNode(name string, raw *rawNode) (NodePolicy, error) {
	if err := checkCoordinatorURL(raw.CoordinatorURL); err != nil {
		return NodePolicy{}, fmt.Errorf("node %s: %w", name, err)
	}

	if err := checkOllamaURL(*raw.OllamaURL); err != nil {
		return NodePolicy{}, fmt.Errorf("node %s: %w", name, err)
	}

	if raw.RemoteSlots > maxRemoteSlots {
		return NodePolicy{}, fmt.Errorf("node %s: %w", name, errRemoteSlots)
	}

	return NodePolicy{
		Name:               name,
		Trust:              *raw.Trust,
		IdleThreshold:      seconds(orDefault(raw.IdleThresholdS, defaultIdleThresholdS)),
		MemoryBudgetGB:     *raw.MemoryBudgetGB,
		OllamaURL:          *raw.OllamaURL,
		OllamaLaunchdLabel: *raw.OllamaLaunchdLabel,
		MinFreePct:         orDefault(raw.MinFreePct, defaultMinFreePct),
		MaxLoad:            raw.MaxLoad,
		LocalIdleOnly:      raw.LocalIdleOnly,
		OpenRouterKeyFile:  raw.OpenRouterKeyFile,
		RemoteSlots:        max(1, raw.RemoteSlots),
		TaskSlots:          max(1, raw.TaskSlots),
		CoordinatorURL:     raw.CoordinatorURL,
	}, nil
}
