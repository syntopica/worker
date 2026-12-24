package jobs_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/syntopica/worker/internal/config"
)

func TestJobsNoNodeCanTakeDoNotHideTheOnesBehind(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Models["big"] = config.ModelPin{ColdGB: 99}
	queue := data.cfg.Queues["work"]
	queue.MaxOutstanding = 1000
	data.cfg.Queues["work"] = queue
	big := strings.Replace(document, `["model"]`, `["big"]`, 1)
	for number := range 200 {
		submit(t, data.store, data.cfg, strings.Replace(big, `"x"`, fmt.Sprintf(`"big-%d"`, number), 1))
	}
	id := submit(t, data.store, data.cfg, document)
	if lease := leaseAt(t, localLeaseRequest(), data, 1); lease.JobID != id {
		t.Fatalf("leased %s, want the only job that fits", lease.JobID)
	}
}
