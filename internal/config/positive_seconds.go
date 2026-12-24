package config

import (
	"errors"
	"fmt"
	"time"
)

var errSeconds = errors.New("must be a positive number of seconds within its limit")

// positiveSeconds is the configured number of seconds, or fallback when it is
// absent. One that is not positive or exceeds limit is refused.
func positiveSeconds(value *float64, fallback, limit time.Duration) (time.Duration, error) {
	if value == nil {
		return fallback, nil
	}

	duration := time.Duration(min(*value, limit.Seconds()) * float64(time.Second))
	if duration <= 0 || *value > limit.Seconds() {
		return 0, fmt.Errorf("%w (%s)", errSeconds, limit)
	}

	return duration, nil
}
