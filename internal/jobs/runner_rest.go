package jobs

import "github.com/syntopica/worker/internal/config"

// rateLimitRest is how long a rate-limited runner model rests, in seconds.
const rateLimitRest = 300

// runnerRest is how long a runner model rests for an error code, in seconds.
func runnerRest(cfg *config.Config, runner, code string) float64 {
	cooldown, set := cfg.RunnerCooldown[runner]
	switch {
	case code == codeRateLimited:
		return rateLimitRest
	case set:
		return cooldown.Seconds()
	default:
		return hourSeconds
	}
}
