package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
)

func TestALeaseSurvivesAnOutageOnlyWithAHeartbeatInOneTTL(t *testing.T) {
	t.Parallel()
	const start = 5000
	for _, beats := range []bool{true, false} {
		data := jobTestStore{openJobs(t), jobConfig()}
		submit(t, data.store, data.cfg, document)
		lease := leaseAt(t, localLeaseRequest(), data, 1)
		if err := jobs.ExtendLiveLeases(t.Context(), data.store, start); err != nil {
			t.Fatal(err)
		}
		if lost, err := jobs.ExpireLeases(t.Context(), data.store, start); lost != 0 || err != nil {
			t.Fatalf("the first sweep expired %d leases, %v", lost, err)
		}
		want := 1
		if beats {
			want = 0
			if err := jobs.HeartbeatAttempt(
				t.Context(), data.store, lease.AttemptID, lease.Generation, "local", false, at(start+59),
			); err != nil {
				t.Fatal(err)
			}
		}
		if lost, err := jobs.ExpireLeases(t.Context(), data.store, start+61); lost != want || err != nil {
			t.Fatalf("beats %v: the second sweep expired %d leases, %v; want %d", beats, lost, err, want)
		}
	}
}
