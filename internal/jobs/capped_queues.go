package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/policy"
	"github.com/syntopica/worker/internal/store"
)

// cappedQueues holds the queues that may send OpenRouter nothing more today.
func cappedQueues(ctx context.Context, tx store.Conn, cfg *config.Config, now float64) (map[string]bool, error) {
	spent, err := openrouterSpentToday(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	return policy.CappedQueues(cfg, spent), nil
}
