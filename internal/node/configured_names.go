package node

import (
	"maps"
	"slices"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/ollama"
)

// configuredNames gives each resident model the name the configuration pins it
// under, which the server may spell another way; an unmanaged one keeps its own.
func configuredNames(cfg *config.Config, resident []string) []string {
	names := make([]string, 0, len(resident))

	for _, listed := range resident {
		if !managed(cfg, listed) {
			for _, pinned := range slices.Sorted(maps.Keys(cfg.Models)) {
				if ollama.SameModel(pinned, listed) {
					listed = pinned

					break
				}
			}
		}

		names = append(names, listed)
	}

	return names
}
