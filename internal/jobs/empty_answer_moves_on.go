package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/policy"
	"github.com/syntopica/worker/internal/store"
)

// emptyAnswerMovesOn reports whether an answer is empty and costs the job nothing: a
// runner gave it to an unpinned inference job that an executor which has not
// failed it can take now. The local model's and OpenRouter's are charged, since
// each spends time or a daily request.
func emptyAnswerMovesOn(
	ctx context.Context, tx store.Conn, cfg *config.Config, job *jobRow, report *CompletionReport, now float64,
) (bool, error) {
	if report.ErrorCode != codeNoOutput {
		return false, nil
	}
	provider := text(report.Executor[keyProvider])
	if job.Kind != kindInference || job.Pin != "" || provider == executorOllama || provider == kindOpenRouter {
		return false, nil
	}
	excluded, err := excludedProviders(job.Exclude)
	if err != nil {
		return false, err
	}
	unusable, err := queryStrings(ctx, tx, "unusable_kinds", params{keyID: job.ID, "unusable_since": now - unusableFor})
	if err != nil {
		return false, err
	}
	resting, err := restingRunners(ctx, tx, now)
	if err != nil {
		return false, err
	}
	capped, err := cappedQueues(ctx, tx, cfg, now)
	if err != nil {
		return false, err
	}
	return policy.AnotherRung(&policy.Candidate{
		Queue: job.Queue, Privacy: job.Privacy, Model: job.Model, Created: job.Created,
		ExcludeProviders: excluded, Unusable: append(unusable, executorRunner),
	}, cfg, resting, capped, now), nil
}
