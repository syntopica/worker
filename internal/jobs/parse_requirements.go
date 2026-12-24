package jobs

import "slices"

// parseRequirements reads what a job needs besides its models. Only inference
// honours an exclusion: a task names its own profile, so a list it brings is
// refused rather than dropped.
func parseRequirements(requirements map[string]any, sub *submission) error {
	if err := parseExclusions(requirements, sub); err != nil {
		return err
	}
	if sub.Kind != kindInference {
		if len(sub.Exclude) > 0 {
			return bad("exclusions_not_supported")
		}
		return nil
	}
	value := requirements["min_context"]
	if value == nil {
		return nil
	}
	tokens, err := coerceNumber(value, true)
	if err != nil || tokens < 0 {
		return bad("bad_requirements")
	}
	sub.MinContext = tokens
	return nil
}

func parseExclusions(requirements map[string]any, sub *submission) error {
	excluded, present := requirements["exclude_providers"]
	if !present {
		return nil
	}
	names, isList := excluded.([]any)
	if !isList {
		return bad("bad_requirements")
	}
	for _, name := range names {
		provider, _ := name.(string)
		if provider == "" {
			return bad("bad_requirements")
		}
		if !slices.Contains(sub.Exclude, provider) {
			sub.Exclude = append(sub.Exclude, provider)
		}
	}
	return nil
}
