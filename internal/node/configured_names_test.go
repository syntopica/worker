package node

import (
	"slices"
	"testing"

	"github.com/syntopica/worker/internal/config"
)

func TestAResidentModelIsKnownUnderItsConfiguredName(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Models: map[string]config.ModelPin{"model-a": {}, "Model-B:8b": {}}}
	got := configuredNames(cfg, []string{"model-a:latest", "model-b:8B", "other:latest"})

	if want := []string{"model-a", "Model-B:8b", "other:latest"}; !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
}
