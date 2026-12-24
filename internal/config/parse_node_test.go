package config

import (
	"errors"
	"testing"
)

func TestANodeNeverTalksToItsCoordinatorInClear(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]error{
		"":                               nil,
		"http://127.0.0.1:8765":          nil,
		"http://[::1]:8765":              nil,
		"http://localhost:8765":          nil,
		"https://worker.example.com":     nil,
		"http://worker.example.com":      errCoordinatorURL,
		"http://192.0.2.7:8765":          errCoordinatorURL,
		"http://127.0.0.1.example.com":   errCoordinatorURL,
		"http://localhost@192.0.2.7":     errCoordinatorURL,
		"HTTP://worker.example.com:8765": errCoordinatorURL,
		"worker.example.com:8765":        errCoordinatorURL,
		"https://":                       errCoordinatorURL,
	} {
		if err := loadNode(t, "coordinator_url", address); !errors.Is(err, want) {
			t.Errorf("coordinator_url %q: %v, want %v", address, err, want)
		}
	}
}

func TestTheModelServerIsOnTheNode(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]error{
		"":                            nil,
		"http://127.0.0.1:11434":      nil,
		"http://localhost:11434":      nil,
		"http://[::1]:11434":          nil,
		"http://192.0.2.7:11434":      errOllamaURL,
		"https://models.example.com":  errOllamaURL,
		"http://localhost@192.0.2.7":  errOllamaURL,
		"127.0.0.1:11434":             errOllamaURL,
		"unix://localhost/run/socket": errOllamaURL,
	} {
		if err := loadNode(t, "ollama_url", address); !errors.Is(err, want) {
			t.Errorf("ollama_url %q: %v, want %v", address, err, want)
		}
	}
}

func TestANodeNumberIsNotNegative(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"memory_budget_gb", "idle_threshold_s"} {
		if err := loadNode(t, key, -1); !errors.Is(err, errLimit) {
			t.Errorf("%s -1: %v, want %v", key, err, errLimit)
		}
	}
}

func TestRemoteSlotsAreBounded(t *testing.T) {
	t.Parallel()

	for slots, want := range map[int]error{0: nil, 16: nil, 17: errRemoteSlots} {
		if err := loadNode(t, "remote_slots", slots); !errors.Is(err, want) {
			t.Errorf("remote_slots %d: %v, want %v", slots, err, want)
		}
	}
}

// loadNode loads a configuration whose one node sets key to value.
func loadNode(t *testing.T, key string, value any) error {
	t.Helper()

	node := object{
		"trust": "owner", "memory_budget_gb": 1, "ollama_url": "", "ollama_launchd_label": "", key: value,
	}
	_, err := Load(writeConfig(t, with("nodes", object{"node-a": node})))

	return err
}
