package policy

import (
	"slices"

	"github.com/syntopica/worker/internal/config"
)

// AnotherRung reports whether a job's ladder holds an executor kind, not
// excluded by the job, that gave it no unusable answer.
func AnotherRung(c *Candidate, cfg *config.Config) bool {
	for provider := range LadderProviders(cfg, c.Queue, c.Privacy, c.Model) {
		kind := kindRunner
		if provider == kindOllama || provider == kindOpenRouter {
			kind = provider
		}
		if !slices.Contains(c.Unusable, kind) && !slices.Contains(c.ExcludeProviders, provider) {
			return true
		}
	}
	return false
}
