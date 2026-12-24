package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// emptyAnswerRest is how long a job an on-demand profile answered with nothing
// waits, in seconds.
const emptyAnswerRest = 900

// handBackDue is when a job handed back uncharged may run again: at once, but
// after a rest when an on-demand profile answered it with nothing. That drain
// asks for the next job straight away and would lease this one again and again.
func handBackDue(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, code string, now float64,
) (float64, error) {
	if code != codeNoOutput {
		return now, nil
	}
	var profile *string
	if _, err := queryRow(ctx, tx, "attempt_profile", params{keyAttempt: job.LeaseAttempt}, &profile); err != nil {
		return 0, err
	}
	if profile != nil && cfg.Profiles[*profile].OnDemand {
		return now + emptyAnswerRest, nil
	}
	return now, nil
}
