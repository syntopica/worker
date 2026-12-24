package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestASecondJobsFailedSignInRestsTheWholeRunner(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.Profiles = map[string]config.TaskProfile{
		"small": {Runner: "test-runner", Model: "s", Privacy: []string{"mail"}},
		"large": {Runner: "test-runner", Model: "l", Privacy: []string{"mail"}},
		"third": {Runner: "test-runner", Model: "t", Privacy: []string{"mail"}},
	}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"small", "large", "third"}
	data.cfg.Queues["work"] = queue
	for _, profile := range []string{"small", "large", "third"} {
		submit(t, data.store, data.cfg, `{"contract":1,"kind":"task","privacy":"mail","queue":"work","max_attempts":1,`+
			`"idempotency_key":"`+t.Name()+profile+`","input":{"profile":"`+profile+`","prompt":"x"}}`)
	}
	req := &policy.LeaseRequest{Node: "local", Kind: "task"}
	fail := func(at float64) {
		t.Helper()
		lease := leaseAt(t, req, data, at)
		report := &jobs.CompletionReport{
			Outcome: "failed", ErrorCode: "runner_auth", Executor: map[string]any{"provider": "test-runner"},
		}
		state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, at)
		if err != nil || state != "failed" {
			t.Fatalf("CompleteAttempt() = %q, %v; want failed with its only attempt charged", state, err)
		}
	}
	fail(1)
	fail(2)
	requireNoLease(t, data, req, 3601)
	leaseAt(t, req, data, 3602)
}
