package jobs

import "github.com/syntopica/worker/internal/config"

// retryModel is the model of a retried job's copy. An inference job keeps its
// own while that is configured: it was chosen for the job's tier and minimum
// context, and the minimum is not stored.
func retryModel(cfg *config.Config, job *jobRow, sub *submission) (string, error) {
	if _, known := cfg.Models[job.Model]; known && job.Kind == kindInference {
		return job.Model, nil
	}
	return resolveJobModel(cfg, sub)
}
