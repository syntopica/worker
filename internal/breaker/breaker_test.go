package breaker_test

import (
	"testing"
	"time"

	"github.com/syntopica/worker/internal/breaker"
)

func TestOnlyDifferentJobsFailingInARowWithOneCodeRestTheLoop(t *testing.T) {
	t.Parallel()

	var b breaker.Breaker

	for i, step := range []struct {
		job, code string
		want      time.Duration
	}{
		{"1", "a", 0},
		{"2", "a", 0},
		{"3", "b", 0},
		{"4", "a", 0},
		{"5", "a", 0},
		{"6", "", 0},
		{"1", "a", 0},
		{"1", "a", 0},
		{"1", "a", 0},
		{"2", "a", 0},
		{"3", "http_400", 0},
		{"3", "context_too_small", 0},
		{"3", "a", 5 * time.Minute},
		{"1", "a", 5 * time.Minute},
		{"4", "a", 10 * time.Minute},
		{"5", "a", 20 * time.Minute},
		{"6", "a", 30 * time.Minute},
		{"7", "a", 30 * time.Minute},
		{"8", "a", 30 * time.Minute},
		{"9", "", 0},
		{"9", "a", 0},
	} {
		if got := b.Record(step.job, step.code); got != step.want {
			t.Fatalf("step %d: Record(%q, %q) = %v, want %v", i, step.job, step.code, got, step.want)
		}
	}
}
