package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
)

func TestReconcileFailsASuccessWithoutItsOutputOnce(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	data := jobTestStore{openJobs(t), jobConfig()}
	id := submit(t, data.store, data.cfg, document)
	lease := leaseAt(t, localLeaseRequest(), data, 1)
	report := &jobs.CompletionReport{Outcome: "succeeded", Output: map[string]any{"text": "answer"}}
	complete(t, data, lease.AttemptID, lease.Generation, report, 2)
	assertReconciled(t, data, 0)

	corrupt(t, data, "DELETE FROM p.outputs")
	assertReconciled(t, data, 1)
	assertReconciled(t, data, 0)

	job, err := jobs.GetJob(ctx, data.store, data.cfg, "producer", id, 4)
	if err != nil || job.State != "failed" || job.Result == nil || asJSON(t, job.Result.Detail) != `{"error":"payload_lost"}` {
		t.Fatalf("GetJob() = %+v, %v; want failed with payload_lost", job, err)
	}
}

func assertReconciled(t *testing.T, data jobTestStore, want int) {
	t.Helper()
	if count, err := jobs.ReconcileLostPayloads(t.Context(), data.store, 3); err != nil || count != want {
		t.Fatalf("ReconcileLostPayloads() = %d, %v; want %d", count, err, want)
	}
}
