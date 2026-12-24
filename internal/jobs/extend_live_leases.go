package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/store"
)

// ExtendLiveLeases gives every live attempt a whole lease from now. Executors
// keep working while the coordinator is down, so at its start they get one
// chance to heartbeat before their lease can count as lost.
func ExtendLiveLeases(ctx context.Context, s *store.Store, now float64) error {
	return s.Write(ctx, func(tx store.Conn) error {
		return run(ctx, tx, "extend_live_leases", params{keyExpires: now + leaseTTL})
	})
}
