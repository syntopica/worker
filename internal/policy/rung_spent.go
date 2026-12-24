package policy

import (
	"slices"

	"github.com/syntopica/worker/internal/config"
)

// RungSpent reports whether an executor kind should leave an inference job to
// another: its recent answer to the job was unusable, and the ladder holds a
// kind whose was not. With no other left, every kind may try again.
func RungSpent(c *Candidate, cfg *config.Config, kind string) bool {
	return c.Pin == "" && slices.Contains(c.Unusable, kind) && AnotherRung(c, cfg)
}
