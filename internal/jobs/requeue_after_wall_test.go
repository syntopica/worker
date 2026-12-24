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

func TestATaskReturnsToItsOwnProfileOnceItsRunnerHasRested(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.RunnerCooldown = map[string]time.Duration{"short": time.Hour, "long": 14 * 24 * time.Hour}
	data.cfg.Profiles = map[string]config.TaskProfile{
		"first": {Runner: "short", Model: "a", Privacy: []string{"mail"}},
		"next":  {Runner: "long", Model: "b", Privacy: []string{"mail"}},
	}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"first", "next"}
	queue.Fallbacks = map[string][]string{"first": {"next"}}
	data.cfg.Queues["work"] = queue
	submit(t, data.store, data.cfg, `{"contract":1,"kind":"task","privacy":"mail","queue":"work",`+
		`"idempotency_key":"task","input":{"profile":"first","prompt":"test"}}`)
	req := &policy.LeaseRequest{Node: "local", Kind: "task"}
	wall := &jobs.CompletionReport{Outcome: "failed", ErrorCode: "quota_wall"}
	for now, want := range []string{"first", "next"} {
		lease := leaseAt(t, req, data, float64(now))
		if lease.Model != want {
			t.Fatalf("lease %d runs %q, want %q", now, lease.Model, want)
		}
		_, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", wall, float64(now))
		if err != nil {
			t.Fatal(err)
		}
	}
	requireNoLease(t, data, req, 3599)
	if lease := leaseAt(t, req, data, 3601); lease.Model != "first" {
		t.Fatalf("lease after the rest runs %q, want the task's own profile", lease.Model)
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
