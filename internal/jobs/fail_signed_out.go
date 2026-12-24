package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// failSignedOut charges the attempt and rests the runner whose sign-in failed.
// The code is read from the runner's messages, so one job's word rests only
// the model it ran on. When the runner's previous attempt, of another job,
// ended the same way, the whole runner rests: every model it serves would fail
// until a person signs it in again.
func failSignedOut(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) (string, error) {
	_, runner, model, err := attemptedRunner(ctx, tx, cfg, job, report)
	if err != nil {
		return "", err
	}
	if runner != "" && ranOnRunner(cfg, job, report) {
		var previous *string
		if _, err := queryRow(ctx, tx, "last_runner_error", params{keyRunner: runner, keyID: job.ID}, &previous); err != nil {
			return "", err
		}
		key := config.CooldownKey(runner, model)
		if previous != nil && *previous == codeRunnerAuth {
			key = runner
		}
		until := now + runnerRest(cfg, runner, report.ErrorCode)
		if err := run(ctx, tx, "rest_runner", params{keyRunner: key, keyUntil: until}); err != nil {
			return "", err
		}
	}
	return failAttempt(ctx, tx, job, report.ErrorCode, nil, now)
}
