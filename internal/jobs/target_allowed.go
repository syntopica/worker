package jobs

import (
	"slices"
	"strings"

	"github.com/syntopica/worker/internal/config"
)

// targetAllowed reports whether a shadow target or a judge may see a job of
// that privacy class that excludes those providers.
func targetAllowed(cfg *config.Config, privacy, target string, excluded []string) bool {
	kind, name, _ := strings.Cut(target, ":")
	if !slices.Contains(cfg.Privacy[privacy], kind) {
		return false
	}
	if kind != executorRunner {
		return !slices.Contains(excluded, kind)
	}
	profile := cfg.Profiles[name]
	return slices.Contains(profile.Privacy, privacy) && !slices.Contains(excluded, profile.Runner)
}
