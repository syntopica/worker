package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// rateLimitRest is how long a rate-limited runner model rests, in seconds.
const rateLimitRest = 300

// requeueAfterWall rests the runner model that hit a quota wall or a rate
// limit, or that its runner no longer serves, and requeues the job uncharged for its fallback.
func requeueAfterWall(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) error {
	var selected *string
	if _, err := queryRow(ctx, tx, "attempt_profile", params{keyAttempt: job.LeaseAttempt}, &selected); err != nil {
		return err
	}
	name := job.Model
	if selected != nil {
		name = *selected
	}
	profile := cfg.Profiles[name]
	runner, model := profile.Runner, profile.Model
	if job.Kind == kindInference {
		runner, model = text(report.Executor[keyProvider]), text(report.Executor[keyModel])
	}
	until := now + max(runnerRest(cfg, runner, report.ErrorCode), trustedWallReset(report.Usage[keyWallReset]))
	if runner != "" {
		if err := run(ctx, tx, "rest_runner", params{keyRunner: config.CooldownKey(runner, model), "until": until}); err != nil {
			return err
		}
	}
	due := until
	if job.Kind == kindInference || name != job.Model || len(cfg.Queues[job.Queue].Fallbacks[job.Model]) > 0 {
		due = now
	}
	return requeueJob(ctx, tx, job.ID, report.ErrorCode, now, due)
}

// runnerRest is how long a runner model rests for an error code, in seconds.
func runnerRest(cfg *config.Config, runner, code string) float64 {
	cooldown, set := cfg.RunnerCooldown[runner]
	switch {
	case code == codeRateLimited:
		return rateLimitRest
	case set:
		return cooldown.Seconds()
	default:
		return hourSeconds
	}
}
