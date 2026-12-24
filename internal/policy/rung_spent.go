package policy

import "slices"

// RungSpent reports whether an executor kind should leave an inference job to
// another, because its recent answer to the job was unusable. ForgetSpentRungs
// has already cleared that record when no other executor can take the job.
func RungSpent(c *Candidate, kind string) bool {
	return c.Pin == "" && slices.Contains(c.Unusable, kind)
}
