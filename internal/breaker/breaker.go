// Package breaker rests an executor loop whose attempts keep failing the same way.
package breaker

import (
	"slices"
	"time"
)

const (
	tripsAt   = 3
	firstRest = 5 * time.Minute
	maxRest   = 30 * time.Minute
	maxShift  = 3 // Three doublings of five minutes pass the 30-minute cap.
)

// Breaker counts the jobs that failed in a row with one error code. The zero
// value is ready to use.
type Breaker struct {
	code string
	jobs map[string]bool
}

// Record folds the end of one attempt of job, with code "" for a success, into
// the count and returns how long the loop must rest: nothing before a third job
// failed in a row with the same code, then 5 minutes, doubling up to 30.
//
// The retries of one job count once, and neither a request the endpoint refuses for its
// content nor an oversized prompt or answer counts, so no single job can rest a loop others share.
func (b *Breaker) Record(job, code string) time.Duration {
	if slices.Contains([]string{"http_400", "http_413", "http_422", "output_too_large", "context_too_small"}, code) {
		return 0
	}

	if code != b.code || b.jobs == nil {
		b.code, b.jobs = code, map[string]bool{}
	}
	if code == "" {
		return 0
	}

	b.jobs[job] = true
	if len(b.jobs) < tripsAt {
		return 0
	}

	return min(firstRest<<min(len(b.jobs)-tripsAt, maxShift), maxRest)
}
