package jobs

import (
	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/policy"
)

// emptyAnswerMovesOn reports whether an empty answer costs the job nothing: a
// runner gave it to an unpinned inference job that another executor may take.
// The local model's and OpenRouter's are charged, since each spends time or a
// daily request.
func emptyAnswerMovesOn(cfg *config.Config, job *jobRow, report *CompletionReport) bool {
	provider := text(report.Executor[keyProvider])
	if job.Kind != kindInference || job.Pin != "" || provider == executorOllama || provider == kindOpenRouter {
		return false
	}
	excluded, err := excludedProviders(job.Exclude)
	return err == nil && policy.AnotherRung(&policy.Candidate{
		Queue: job.Queue, Privacy: job.Privacy, Model: job.Model,
		ExcludeProviders: excluded, Unusable: []string{executorRunner},
	}, cfg)
}
