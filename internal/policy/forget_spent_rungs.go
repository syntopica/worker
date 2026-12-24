package policy

import "github.com/syntopica/worker/internal/config"

// ForgetSpentRungs clears the unusable answers of every candidate that no
// other executor can take now, so the kinds that gave them may try again
// instead of leaving the job to one that is resting, capped or absent.
func ForgetSpentRungs(candidates []Candidate, cfg *config.Config, cooling, capped map[string]bool, now float64) {
	for index := range candidates {
		c := &candidates[index]
		if len(c.Unusable) > 0 && !AnotherRung(c, cfg, cooling, capped, now) {
			c.Unusable = nil
		}
	}
}
