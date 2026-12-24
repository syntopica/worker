package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/store"
)

// ClearCooldown removes one runner cooldown and records the administrator's action in the same transaction.
//
// Every job a wall parked becomes due again: one whose runner still rests is
// not leased, so releasing them all is safe and needs no profile lookup. The
// audit row carries the cooldown key where a job action carries the job id.
func ClearCooldown(ctx context.Context, s *store.Store, runner, principal string, now float64) error {
	return s.Write(ctx, func(tx store.Conn) error {
		cleared, err := queryStrings(ctx, tx, "clear_cooldown", params{keyRunner: runner})
		if err != nil {
			return err
		}
		if len(cleared) == 0 {
			return notFound()
		}
		if err := run(ctx, tx, "release_parked_jobs", params{keyNow: now}); err != nil {
			return err
		}
		return recordAudit(ctx, tx, runner, "", principal, "clear_cooldown", now)
	})
}
