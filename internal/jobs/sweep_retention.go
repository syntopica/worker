package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// SweepRetention applies the retention table in bounded transactions and counts deleted payloads.
func SweepRetention(ctx context.Context, s *store.Store, cfg *config.Config, now float64) (int, error) {
	policies, err := retentionPolicies(ctx, s, cfg)
	if err != nil {
		return 0, err
	}
	total := 0
	for queue := range policies {
		policy := policies[queue]
		sweep := retentionSweep{
			queue: queue, now: now, parkedIdle: policy.ParkedMinIdle.Seconds(),
			unackedBefore: now - float64(policy.UnackedTTLHours)*hourSeconds,
			keepBefore:    now - float64(policy.RetentionDays)*daySeconds,
		}
		count, sweepErr := sweep.apply(ctx, s)
		total += count
		if sweepErr != nil {
			return total, sweepErr
		}
	}
	orphans, err := sweepOrphans(ctx, s, now)
	total += orphans
	if err != nil {
		return total, err
	}

	// On every pass: an ack or a cancel also deletes content, which stays in the
	// write-ahead log until a checkpoint.
	return total, run(ctx, s, "checkpoint_payloads", nil)
}
