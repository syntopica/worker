package jobs_test

import (
	"net/http"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestClearingACooldownReleasesItsParkedJobAndIsAudited(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.Profiles = map[string]config.TaskProfile{"task": {Runner: "test-runner", Model: "m", Privacy: []string{"mail"}}}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"task"}
	data.cfg.Queues["work"] = queue
	submit(t, data.store, data.cfg, `{"contract":1,"kind":"task","privacy":"mail","queue":"work","idempotency_key":"task",`+
		`"input":{"profile":"task","prompt":"test"}}`)
	req := &policy.LeaseRequest{Node: "local", Kind: "task"}
	lease := leaseAt(t, req, data, 1)
	report := &jobs.CompletionReport{Outcome: "failed", ErrorCode: "quota_wall"}
	if _, err := jobs.CompleteAttempt(ctx, data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2); err != nil {
		t.Fatal(err)
	}
	requireNoLease(t, data, req, 3)
	requireRefusal(t, jobs.ClearCooldown(ctx, data.store, "test-runner", "admin", 3), http.StatusNotFound, "not_found")
	requireNoLease(t, data, req, 3)
	if err := jobs.ClearCooldown(ctx, data.store, "test-runner:m", "admin", 4); err != nil {
		t.Fatal(err)
	}
	leaseAt(t, req, data, 4)
	rows, err := jobs.ReadAudit(ctx, data.store, 0)
	if err != nil || len(rows) != 1 || rows[0]["action"] != "clear_cooldown" || rows[0]["job_id"] != "test-runner:m" {
		t.Fatalf("ReadAudit() = %v, %v; want one clear_cooldown row for the key", rows, err)
	}
}
