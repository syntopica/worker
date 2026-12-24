package jobs

import (
	"cmp"
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

func settleUnsuccessful(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) (string, error) {
	code := report.ErrorCode
	movesOn, err := emptyAnswerMovesOn(ctx, tx, cfg, job, report, now)
	if err != nil {
		return "", err
	}
	switch {
	case code == codeRateLimited && !ranOnRunner(cfg, job, report), code == "node_shutdown", movesOn:
		return requeueUncharged(ctx, tx, cfg, job, code, now)
	case report.Outcome == outcomePreempted:
		return preemptJob(ctx, tx, cfg, job, now)
	case code == codeRateLimited, code == codeQuotaWall, code == codeUnknownModel && ranOnRunner(cfg, job, report):
		return stateQueued, requeueAfterWall(ctx, tx, cfg, job, report, now)
	case code == codeRunnerAuth:
		return failSignedOut(ctx, tx, cfg, job, report, now)
	default:
		return failAttempt(ctx, tx, job, cmp.Or(code, codeExecutorError), nil, now)
	}
}
