package jobs_test

import (
	"testing"
	"time"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestAnUnknownRunnerModelRestsItsProfileAndLeasesTheFallback(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.Profiles = map[string]config.TaskProfile{
		"gone": {Runner: "test-runner", Model: "retired", Privacy: []string{"mail"}},
		"next": {Runner: "test-runner", Model: "served", Privacy: []string{"mail"}},
	}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"gone", "next"}
	queue.Fallbacks = map[string][]string{"gone": {"next"}}
	data.cfg.Queues["work"] = queue
	const raw = `{"contract":1,"kind":"task","privacy":"mail","queue":"work","max_attempts":1,"idempotency_key":"task",` +
		`"input":{"profile":"gone","prompt":"test"}}`
	submit(t, data.store, data.cfg, raw)
	req := &policy.LeaseRequest{Node: "local", Kind: "task"}
	lease := leaseAt(t, req, data, 1)
	report := &jobs.CompletionReport{Outcome: "failed", ErrorCode: "unknown_model"}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2)
	if err != nil || state != "queued" {
		t.Fatalf("CompleteAttempt() = %q, %v; want queued without a charged attempt", state, err)
	}
	if got := leaseAt(t, req, data, 3); got.Model != "next" {
		t.Fatalf("LeaseJob().Model = %q; want the fallback profile", got.Model)
	}
}

func TestAnUnknownLocalModelStillFailsTheJob(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	submit(t, data.store, data.cfg, `{"max_attempts":1,`+document[1:])
	lease := leaseAt(t, localLeaseRequest(), data, 1)
	report := &jobs.CompletionReport{
		Outcome: "failed", ErrorCode: "unknown_model",
		Executor: map[string]any{"provider": "ollama", "model": "model"},
	}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2)
	if err != nil || state != "failed" {
		t.Fatalf("CompleteAttempt() = %q, %v; want failed", state, err)
	}
}

func TestARateLimitedRunnerModelRestsFiveMinutesUncharged(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.RunnerCooldown = map[string]time.Duration{"test-runner": 2 * time.Hour}
	data.cfg.Profiles = map[string]config.TaskProfile{"task": {Runner: "test-runner", Model: "m", Privacy: []string{"mail"}}}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"task"}
	data.cfg.Queues["work"] = queue
	for _, key := range []string{"one", "two"} {
		submit(t, data.store, data.cfg, `{"contract":1,"kind":"task","privacy":"mail","queue":"work","max_attempts":1,`+
			`"idempotency_key":"`+key+`","input":{"profile":"task","prompt":"`+key+`"}}`)
	}
	req := &policy.LeaseRequest{Node: "local", Kind: "task"}
	lease := leaseAt(t, req, data, 1)
	report := &jobs.CompletionReport{Outcome: "failed", ErrorCode: "rate_limited"}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2)
	if err != nil || state != "queued" {
		t.Fatalf("CompleteAttempt() = %q, %v; want queued without a charged attempt", state, err)
	}
	requireNoLease(t, data, req, 301)
	leaseAt(t, req, data, 302)
}
