package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

// requeueUncharged hands a job back at no cost, until it has been handed back
// so often that something keeps sending it round: then it is charged.
func requeueUncharged(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, code string, now float64,
) (string, error) {
	var count int
	if _, err := queryRow(ctx, tx, "uncharged_requeues", params{keyID: job.ID}, &count); err != nil {
		return "", err
	}
	if count > cfg.MaxUnchargedRequeues {
		return failAttempt(ctx, tx, job, code, nil, now)
	}
	due, err := handBackDue(ctx, tx, cfg, job, code, now)
	if err != nil {
		return "", err
	}
	return stateQueued, requeueJob(ctx, tx, job.ID, code, now, due)
}
