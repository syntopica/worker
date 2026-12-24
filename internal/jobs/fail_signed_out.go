package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// failSignedOut charges the attempt and rests the whole runner whose sign-in
// failed: every model it serves would fail the same way until a person signs
// it in again.
func failSignedOut(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) (string, error) {
	_, runner, _, err := attemptedRunner(ctx, tx, cfg, job, report)
	if err != nil {
		return "", err
	}
	if runner != "" && ranOnRunner(cfg, job, report) {
		until := now + runnerRest(cfg, runner, report.ErrorCode)
		if err := run(ctx, tx, "rest_runner", params{keyRunner: runner, keyUntil: until}); err != nil {
			return "", err
		}
	}
	return failAttempt(ctx, tx, job, report.ErrorCode, nil, now)
}
