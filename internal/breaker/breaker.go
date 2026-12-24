// Package breaker rests an executor loop whose attempts keep failing the same way.
package breaker

import "time"

const (
	tripsAt   = 3
	firstRest = 5 * time.Minute
	maxRest   = 30 * time.Minute
	maxShift  = 3 // Three doublings of five minutes pass the 30-minute cap.
)

// Breaker counts a loop's consecutive failures with one error code. The zero
// value is ready to use.
type Breaker struct {
	code     string
	failures int
}

// Record folds one attempt's error code, "" for a success, into the count and
// returns how long the loop must rest: nothing before the third consecutive
// failure with the same code, then 5 minutes, doubling up to 30.
func (b *Breaker) Record(code string) time.Duration {
	if code == "" || code != b.code {
		b.code, b.failures = code, 0
	}
	if code == "" {
		return 0
	}

	b.failures++
	if b.failures < tripsAt {
		return 0
	}

	return min(firstRest<<min(b.failures-tripsAt, maxShift), maxRest)
}
