package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestAJobHandedBackTooOftenIsCharged(t *testing.T) {
	t.Parallel()

	for code, outcome := range map[string]string{
		"rate_limited": "failed", "node_shutdown": "preempted", "no_output": "failed",
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			data := jobTestStore{openJobs(t), jobConfig()}
			id := submit(t, data.store, data.cfg, document)
			var charged int
			for turn, want := range []int{0, 0, 1} {
				now := float64(turn + 1)
				lease := leaseAt(t, localLeaseRequest(), data, now)
				report := &jobs.CompletionReport{Outcome: outcome, ErrorCode: code}
				state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, now)
				if err != nil || state != "queued" {
					t.Fatalf("CompleteAttempt() = %q, %v; want queued", state, err)
				}
				err = data.store.QueryRowContext(t.Context(), "SELECT attempts FROM jobs WHERE id = ?", id).Scan(&charged)
				if err != nil || charged != want {
					t.Fatalf("after %d hand-backs the job was charged %d times, %v; want %d", turn+1, charged, err, want)
				}
			}
			requireNoLease(t, data, localLeaseRequest(), 4)
		})
	}
}

func TestAnEmptyOnDemandAnswerRestsTheJobForThatProfileOnly(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.Profiles = map[string]config.TaskProfile{
		"manual": {Name: "manual", Runner: "manual-cli", Privacy: []string{"mail"}, OnDemand: true},
	}
	id := submit(t, data.store, data.cfg, document)
	drain := &policy.LeaseRequest{Node: "local", Kind: "task", Profile: "manual"}
	lease := leaseAt(t, drain, data, 1)
	report := &jobs.CompletionReport{
		Outcome: "failed", ErrorCode: "no_output", Executor: map[string]any{"provider": "manual-cli"},
	}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2)
	if err != nil || state != "queued" {
		t.Fatalf("CompleteAttempt() = %q, %v; want queued", state, err)
	}
	requireNoLease(t, data, drain, 3)
	var charged int
	if err := data.store.QueryRowContext(t.Context(), "SELECT attempts FROM jobs WHERE id = ?", id).Scan(&charged); err != nil || charged != 0 {
		t.Fatalf("charged %d attempts, %v; want none", charged, err)
	}
	other := leaseAt(t, localLeaseRequest(), data, 4)
	report = &jobs.CompletionReport{Outcome: "failed", ErrorCode: "rate_limited"}
	if _, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, other.AttemptID, other.Generation, "local", report, 5); err != nil {
		t.Fatal(err)
	}
	leaseAt(t, drain, data, 903)
}
