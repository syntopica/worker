package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// attemptedRunner names the profile, runner and model of the job's leased attempt.
func attemptedRunner(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport,
) (name, runner, model string, err error) {
	var selected *string
	if _, err := queryRow(ctx, tx, "attempt_profile", params{keyAttempt: job.LeaseAttempt}, &selected); err != nil {
		return "", "", "", err
	}
	name = job.Model
	if selected != nil {
		name = *selected
	}
	if job.Kind == kindInference {
		return name, text(report.Executor[keyProvider]), text(report.Executor[keyModel]), nil
	}
	profile := cfg.Profiles[name]
	return name, profile.Runner, profile.Model, nil
}
