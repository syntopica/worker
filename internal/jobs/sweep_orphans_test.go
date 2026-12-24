package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/jobs"
)

const orphanDay = 24 * 3600.0

func TestAnOrphanPayloadIsDeletedAfterItsGracePeriod(t *testing.T) {
	t.Parallel()

	data := withOrphans(t)
	submit(t, data.store, data.cfg, document)

	requireSweep(t, data, orphanDay, 0)
	requireSweep(t, data, 7.9*orphanDay, 0)
	requireSweep(t, data, 8*orphanDay, 2)
	requireSweep(t, data, 9*orphanDay, 0)

	requireCount(t, data, "SELECT count(*) FROM p.inputs", 1)
	requireCount(t, data, "SELECT (SELECT count(*) FROM p.outputs) + (SELECT count(*) FROM p.orphans)", 0)
}

func TestMetadataWithoutJobsDeletesNoPayload(t *testing.T) {
	t.Parallel()

	data := withOrphans(t)
	requireSweep(t, data, orphanDay, 0)
	requireSweep(t, data, 100*orphanDay, 0)

	// The first job of the new metadata starts the grace period, not its end.
	submit(t, data.store, data.cfg, document)
	requireSweep(t, data, 101*orphanDay, 0)
	requireCount(t, data, "SELECT count(*) FROM p.inputs WHERE job_id = 'gone'", 1)
	requireCount(t, data, "SELECT count(*) FROM p.outputs WHERE result_id = 'gone-result'", 1)
}

func TestAPayloadWhoseJobIsBackIsNoLongerAnOrphan(t *testing.T) {
	t.Parallel()

	data := withOrphans(t)
	id := submit(t, data.store, data.cfg, document)
	requireSweep(t, data, orphanDay, 0)

	execute(t, data, "UPDATE jobs SET id = 'gone' WHERE id = '"+id+"'")
	execute(t, data, "INSERT INTO results (result_id, job_id, producer, queue, created) VALUES ('gone-result', 'gone', 'producer', 'work', 1)")
	requireSweep(t, data, 2*orphanDay, 0)
	requireCount(t, data, "SELECT count(*) FROM p.orphans WHERE id IN ('gone', 'gone-result')", 0)
	requireCount(t, data, "SELECT count(*) FROM p.outputs", 1)
}

// withOrphans is a store that holds an input and an output nothing names.
func withOrphans(t *testing.T) jobTestStore {
	t.Helper()

	data := jobTestStore{openJobs(t), jobConfig()}
	execute(t, data, "INSERT INTO p.inputs (job_id, body) VALUES ('gone', '{}')")
	execute(t, data, "INSERT INTO p.outputs (result_id, body) VALUES ('gone-result', '{}')")

	return data
}

func execute(t *testing.T, data jobTestStore, statement string) {
	t.Helper()

	if _, err := data.store.ExecContext(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}

func requireSweep(t *testing.T, data jobTestStore, now float64, want int) {
	t.Helper()

	if count, err := jobs.SweepRetention(t.Context(), data.store, data.cfg, now); err != nil || count != want {
		t.Fatalf("SweepRetention(day %v) = %d, %v; want %d", now/orphanDay, count, err, want)
	}
}

func requireCount(t *testing.T, data jobTestStore, query string, want int) {
	t.Helper()

	var got int
	if err := data.store.QueryRowContext(t.Context(), query).Scan(&got); err != nil || got != want {
		t.Fatalf("%s = %d, %v; want %d", query, got, err, want)
	}
}
