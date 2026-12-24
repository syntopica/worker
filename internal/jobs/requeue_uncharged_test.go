package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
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
