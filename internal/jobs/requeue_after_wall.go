package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// requeueAfterWall rests the runner model that hit a quota wall or a rate
// limit, or that its runner no longer serves, and requeues the job uncharged for its fallback.
func requeueAfterWall(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) error {
	name, runner, model, err := attemptedRunner(ctx, tx, cfg, job, report)
	if err != nil {
		return err
	}
	until := now + max(runnerRest(cfg, runner, report.ErrorCode), trustedWallReset(report.Usage[keyWallReset]))
	if runner != "" {
		if err := run(ctx, tx, "rest_runner", params{keyRunner: config.CooldownKey(runner, model), keyUntil: until}); err != nil {
			return err
		}
	}
	due := until
	if job.Kind == kindInference || name != job.Model || len(cfg.Queues[job.Queue].Fallbacks[job.Model]) > 0 {
		due = now
	}
	return requeueJob(ctx, tx, job.ID, report.ErrorCode, now, due)
}
