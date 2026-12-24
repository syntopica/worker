package tasks

import (
	"slices"
	"strings"

	"github.com/syntopica/worker/internal/config"
)

// runnerEnvironment is the environment a runner starts with: the executor's own
// without the provider keys that would bill a call per token instead of to the
// runner's login, without the path of the worker's state, and with the
// profile's changes.
func runnerEnvironment(profile *config.TaskProfile, inherited []string) []string {
	withheld := []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CODEX_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
		"OPENAI_API_KEY", "OPENROUTER_API_KEY", "SYNTOPICA_DATA",
	}

	environment := make([]string, 0, len(inherited)+len(profile.Env))

	for _, pair := range inherited {
		name, _, _ := strings.Cut(pair, "=")
		if slices.Contains(profile.EnvUnset, name) ||
			slices.Contains(withheld, name) && !slices.Contains(profile.EnvKeep, name) {
			continue
		}

		environment = append(environment, pair)
	}

	for _, pair := range profile.Env {
		environment = append(environment, pair[0]+"="+pair[1])
	}

	return environment
}
