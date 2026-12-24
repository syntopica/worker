package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
)

func TestStatusCountsTheLeasesLostInTheLastHour(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	submit(t, data.store, data.cfg, document)
	leaseAt(t, localLeaseRequest(), data, 1)
	const lost = 1000
	if count, err := jobs.ExpireLeases(t.Context(), data.store, lost); err != nil || count != 1 {
		t.Fatalf("ExpireLeases() = %d, %v; want one", count, err)
	}
	report, err := jobs.ReadStatus(t.Context(), data.store, lost+1)
	assertReport(t, report, err, `"leases_lost_1h":1`)
	report, err = jobs.ReadStatus(t.Context(), data.store, lost+3601)
	assertReport(t, report, err, `"queued":1`)
	assertReport(t, report["queues"], err, `"states":{"queued":1}`)
}
