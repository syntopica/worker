package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/config"
)

func TestOnlyAnAdminClearsOneCooldownKey(t *testing.T) {
	t.Parallel()
	f := openAPI(t)
	f.cfg.Profiles = map[string]config.TaskProfile{"task": {Runner: "runner", Model: "vendor/m"}}
	walls := fmt.Sprintf(`{"runner:vendor/m":%d}`, time.Now().Add(time.Hour).Unix())
	f.request(t, http.MethodPost, "/v1/nodes/local/walls", "local", walls, http.StatusOK)
	const path = "/v1/admin/cooldowns/runner:vendor%2Fm/clear"
	f.request(t, http.MethodPost, path, "producer", "", http.StatusForbidden)
	wantJSON(t, f.request(t, http.MethodPost, path, "admin", "", http.StatusOK), `runner:vendor/m`)
	wantJSON(t, f.request(t, http.MethodGet, "/v1/status", "admin", "", http.StatusOK), `"cooldowns":{}`)
	f.request(t, http.MethodPost, path, "admin", "", http.StatusNotFound)
}
