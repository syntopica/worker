package tasks

import (
	"slices"
	"testing"

	"github.com/syntopica/worker/internal/config"
)

func TestARunnerGetsNoProviderKeyUnlessItsProfileKeepsIt(t *testing.T) {
	t.Parallel()

	inherited := []string{"PATH=/bin", "OPENAI_API_KEY=a=b", "GEMINI_API_KEY=c", "SYNTOPICA_DATA=/d", "HOME=/h"}

	for name, tc := range map[string]struct {
		profile config.TaskProfile
		want    []string
	}{
		"default": {config.TaskProfile{}, []string{"PATH=/bin", "HOME=/h"}},
		"kept": {
			config.TaskProfile{EnvKeep: []string{"OPENAI_API_KEY"}, EnvUnset: []string{"HOME"}},
			[]string{"PATH=/bin", "OPENAI_API_KEY=a=b"},
		},
		"unset wins": {
			config.TaskProfile{EnvKeep: []string{"GEMINI_API_KEY"}, EnvUnset: []string{"GEMINI_API_KEY"}},
			[]string{"PATH=/bin", "HOME=/h"},
		},
		"set": {
			config.TaskProfile{Env: [][2]string{{"GEMINI_API_KEY", "own"}}},
			[]string{"PATH=/bin", "HOME=/h", "GEMINI_API_KEY=own"},
		},
	} {
		if got := runnerEnvironment(&tc.profile, inherited); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
