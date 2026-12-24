package jobs

import (
	"context"
	"slices"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/policy"
	"github.com/syntopica/worker/internal/store"
)

// emptyAnswerRest is how long, in seconds, an on-demand profile leaves alone a
// job it answered with nothing. Its drain asks for the next job straight away
// and would lease that one again and again; other executors may take it.
const emptyAnswerRest = 900

// onDemandPayloads leaves out files and self-evaluations of an override, and
// the jobs the profile has just answered with nothing.
func onDemandPayloads(
	ctx context.Context, tx store.Conn, candidates []policy.Candidate, profile *config.TaskProfile, now float64,
) ([]policy.Candidate, error) {
	resting, err := queryStrings(ctx, tx, "answered_nothing", params{keyProfile: profile.Name, keySince: now - emptyAnswerRest})
	if err != nil {
		return nil, err
	}
	kept := candidates[:0]
	for index := range candidates {
		candidate := &candidates[index]
		if slices.Contains(resting, candidate.JobID) {
			continue
		}
		if candidate.Kind == kindTask {
			input, err := loadReadableInput(ctx, tx, candidate.JobID)
			if err != nil {
				return nil, err
			}
			if truthy(input[keyInputs]) || candidate.Pin == pinJudge && judgesProfile(input, profile) {
				continue
			}
		}
		kept = append(kept, *candidate)
	}
	return kept, nil
}

func judgesProfile(input map[string]any, profile *config.TaskProfile) bool {
	for _, value := range object(input["labels"]) {
		label := object(value)
		if label["provider"] == profile.Runner && label["model"] == profile.Model {
			return true
		}
	}
	return false
}
