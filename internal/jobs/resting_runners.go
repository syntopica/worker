package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/store"
)

// restingRunners holds the runners and pinned models in a cooldown. A runner
// that is only busy is not one of them.
func restingRunners(ctx context.Context, tx store.Conn, now float64) (map[string]bool, error) {
	runners, err := queryStrings(ctx, tx, "cooling_runners", params{keyNow: now})
	if err != nil {
		return nil, err
	}
	resting := make(map[string]bool, len(runners))
	for _, runner := range runners {
		resting[runner] = true
	}
	return resting, nil
}
