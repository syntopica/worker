package coordinator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/syntopica/worker/internal/jobs"
)

func (s *Server) runSweeper(ctx context.Context) {
	const sweepInterval = time.Minute
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()

	for ctx.Err() == nil {
		if err := s.sweep(ctx); err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintln(s.log, "worker: sweeper pass failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sweep runs every step even when an earlier one fails, so nothing stops
// retention and file protection.
func (s *Server) sweep(ctx context.Context) error {
	const sweepTimeout = 45 * time.Second
	ctx, cancel := context.WithTimeout(ctx, sweepTimeout)
	defer cancel()

	cfg, now := s.source.Current(), epochSeconds()
	_, expired := jobs.ExpireLeases(ctx, s.store, now)
	_, shadows := jobs.AdvanceShadowGroups(ctx, s.store, cfg, now)
	_, retention := jobs.SweepRetention(ctx, s.store, cfg, now)
	return errors.Join(expired, shadows, retention, s.store.Protect(ctx))
}
