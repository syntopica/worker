package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestCancellingAJobClosesItsSplitRequest(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.SplitAfterPreemptions = 1
	id := submit(t, data.store, data.cfg, document)
	lease := leaseAt(t, &policy.LeaseRequest{Node: "local", CurrentIdle: 900}, data, 1)
	report := &jobs.CompletionReport{Outcome: "preempted", ErrorCode: "user_active"}
	if _, err := jobs.CompleteAttempt(ctx, data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2); err != nil {
		t.Fatal(err)
	}
	requireOpenResults(t, data, 1)

	producer := "producer"
	if state, err := jobs.CancelJob(ctx, data.store, &producer, id, 3); err != nil || state != "cancelled" {
		t.Fatalf("CancelJob() = %q, %v; want cancelled", state, err)
	}
	requireOpenResults(t, data, 0)
}

func requireOpenResults(t *testing.T, data jobTestStore, want int) {
	t.Helper()
	rows, err := jobs.ListResults(t.Context(), data.store, "producer", "work", 0, 100)
	if err != nil || len(rows) != want {
		t.Fatalf("ListResults() = %d results, %v; want %d", len(rows), err, want)
	}
}
