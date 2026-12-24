package breaker_test

import (
	"testing"
	"time"

	"github.com/syntopica/worker/internal/breaker"
)

func TestOnlyConsecutiveFailuresWithOneCodeRestTheLoop(t *testing.T) {
	t.Parallel()

	var b breaker.Breaker

	for i, step := range []struct {
		code string
		want time.Duration
	}{
		{"a", 0},
		{"a", 0},
		{"b", 0},
		{"a", 0},
		{"a", 0},
		{"", 0},
		{"a", 0},
		{"a", 0},
		{"a", 5 * time.Minute},
		{"a", 10 * time.Minute},
		{"a", 20 * time.Minute},
		{"a", 30 * time.Minute},
		{"a", 30 * time.Minute},
		{"", 0},
		{"a", 0},
	} {
		if got := b.Record(step.code); got != step.want {
			t.Fatalf("step %d: Record(%q) = %v, want %v", i, step.code, got, step.want)
		}
	}
}
