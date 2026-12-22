package jobs

import "github.com/syntopica/worker/internal/config"

// ranOnRunner reports whether a task runner made the attempt, rather than a
// local or remote endpoint: only a runner's model has a cooldown to rest.
func ranOnRunner(cfg *config.Config, job *jobRow, report *CompletionReport) bool {
	if job.Kind != kindInference {
		return true
	}

	return cfg.AllowsCooldownKey(config.CooldownKey(text(report.Executor[keyProvider]), text(report.Executor[keyModel])))
}
