package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/config"
)

// roundTrip answers requests in place of the network.
type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r), nil
}

func TestTheRemoteLoopUsesTheNodesOwnCoordinatorURL(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := config.NodePolicy{
		Name: "node-a", Trust: "owner", RemoteSlots: 1, OpenRouterKeyFile: key, CoordinatorURL: "https://coordinator.invalid",
	}
	cfg := &config.Config{
		Nodes:  map[string]config.NodePolicy{"node-a": policy},
		Queues: map[string]config.QueuePolicy{"work": {OpenRouter: &config.OpenRouterRoute{Models: map[string]string{"m": "v/m:free"}}}},
	}
	asked := ""
	network := roundTrip(func(r *http.Request) *http.Response {
		if r.URL.Host == "openrouter.ai" {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{"free_model_daily_requests":{"remaining":5}}}`))}
		}
		asked = r.URL.Host
		stop()
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: http.NoBody}
	})
	loop := &executor{
		name: "node-a", token: "token", cfg: cfg, policy: policy, current: func() *config.Config { return cfg },
		diagnostics: io.Discard, http: &http.Client{Transport: network},
	}
	if err := loop.remote(ctx); err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
	if asked != "coordinator.invalid" {
		t.Fatalf("the loop asked %q for work; want its coordinator_url", asked)
	}
}
