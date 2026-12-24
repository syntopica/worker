package jobs_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/contract"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

// preempt leases the job at now, when the node has been idle that long, and
// hands it back a second later.
func preempt(t *testing.T, data jobTestStore, idle, now float64) string {
	t.Helper()
	lease := leaseAt(t, &policy.LeaseRequest{Node: "local", CurrentIdle: idle}, data, now)
	report := &jobs.CompletionReport{Outcome: "preempted", ErrorCode: "user_active"}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, now+1)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func splitting(t *testing.T) (data jobTestStore, id string) {
	t.Helper()
	data = jobTestStore{openJobs(t), jobConfig()}
	data.cfg.SplitAfterPreemptions, data.cfg.MaxParkedRuns, data.cfg.MaxSplit = 2, 2, 4
	id = submit(t, data.store, data.cfg, document)
	if first, second := preempt(t, data, 0, 1), preempt(t, data, 0, 3); first != "queued" || second != "split_requested" {
		t.Fatalf("after two preemptions: %q, %q; want queued, split_requested", first, second)
	}
	requireNoLease(t, data, localLeaseRequest(), 5)
	return data, id
}

func TestADeclinedSplitParksTheJobUntilItIsExhausted(t *testing.T) {
	t.Parallel()
	data, id := splitting(t)
	queue := data.cfg.Queues["work"]
	queue.ParkedMinIdle = 600e9
	data.cfg.Queues["work"] = queue
	open, err := jobs.ListResults(t.Context(), data.store, "producer", "work", 0, 10)
	if err != nil || len(open) != 1 {
		t.Fatalf("ListResults() = %v, %v; want the split request", open, err)
	}
	ack := contract.Ack{ResultID: open[0].ResultID, Decline: true}
	if err := jobs.AckResult(t.Context(), data.store, data.cfg, "producer", id, ack, 6); err != nil {
		t.Fatal(err)
	}

	requireNoLease(t, data, &policy.LeaseRequest{Node: "local", CurrentIdle: 599}, 7)
	if state := preempt(t, data, 600, 8); state != "queued" {
		t.Fatalf("first parked interruption = %q; want queued", state)
	}
	requireNoLease(t, data, &policy.LeaseRequest{Node: "local", CurrentIdle: 1199}, 10)
	if state := preempt(t, data, 1200, 11); state != "failed" {
		t.Fatalf("last parked interruption = %q; want failed", state)
	}
}

func TestSplitChildrenReplaceTheirParent(t *testing.T) {
	t.Parallel()
	data, parent := splitting(t)
	data.cfg.Queues["work"] = config.QueuePolicy{RunWhen: "idle", Weight: 1, MaxOutstanding: 1}
	child := func(key string) string {
		return strings.Replace(document, `"x"`, `"`+key+`","parent_id":"`+parent+`"`, 1)
	}
	refusals := []struct {
		key    string
		status int
		code   string
	}{
		{"y/0/2", http.StatusBadRequest, "bad_split_child"},
		{"x/0", http.StatusBadRequest, "bad_split_child"},
		{"x/2/2", http.StatusBadRequest, "bad_split_count"},
		{"x/0/1", http.StatusBadRequest, "bad_split_count"},
		{"x/0/5", http.StatusBadRequest, "bad_split_count"},
	}
	for _, c := range refusals {
		_, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, "producer", []byte(child(c.key)), 6)
		requireRefusal(t, err, c.status, c.code)
	}
	requireState(t, data, parent, "split_requested")

	submit(t, data.store, data.cfg, child("x/0/2"))
	requireState(t, data, parent, "superseded")
	// The second child is past the limit of one outstanding job.
	submit(t, data.store, data.cfg, child("x/1/2"))
	_, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, "producer", []byte(child("x/0/3")), 6)
	requireRefusal(t, err, http.StatusConflict, "split_count_mismatch")
}

func TestAnUnansweredSplitRequestIsParked(t *testing.T) {
	t.Parallel()
	data, id := splitting(t)
	queue := data.cfg.Queues["work"]
	queue.RetentionDays, queue.UnackedTTLHours = 1, 1
	data.cfg.Queues["work"] = queue
	// The split was requested at 4, so its hour ends at 3604.
	if _, err := jobs.SweepRetention(t.Context(), data.store, data.cfg, 3603); err != nil {
		t.Fatal(err)
	}
	requireState(t, data, id, "split_requested")
	if _, err := jobs.SweepRetention(t.Context(), data.store, data.cfg, 3604); err != nil {
		t.Fatal(err)
	}
	requireState(t, data, id, "queued")
	requireOpenResults(t, data, 0)
}

func TestAnAdministratorAcknowledgesOnlyControls(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	expired := submit(t, data.store, data.cfg, strings.Replace(document, `"kind"`, `"deadline":5,"kind"`, 1))
	if _, err := jobs.ExpireLeases(t.Context(), data.store, 5); err != nil {
		t.Fatal(err)
	}
	requireState(t, data, expired, "expired")
	requireOpenResults(t, data, 1)
	if state, err := jobs.AdminAcknowledge(t.Context(), data.store, data.cfg, expired, "admin", 6); err != nil || state != "expired" {
		t.Fatalf("AdminAcknowledge() = %q, %v; want expired", state, err)
	}
	requireOpenResults(t, data, 0)
	var principal string
	if err := data.store.QueryRowContext(t.Context(), "SELECT principal FROM audit WHERE action = 'ack' AND job_id = ?", expired).
		Scan(&principal); err != nil || principal != "admin" {
		t.Fatalf("audited acknowledgement by %q, %v; want admin", principal, err)
	}
	_, err := jobs.AdminAcknowledge(t.Context(), data.store, data.cfg, expired, "admin", 7)
	requireRefusal(t, err, http.StatusConflict, "not_ackable")

	answered := submit(t, data.store, data.cfg, strings.Replace(document, `"x"`, `"next"`, 1))
	finishAnswer(t, data, "model", 8)
	_, err = jobs.AdminAcknowledge(t.Context(), data.store, data.cfg, answered, "admin", 10)
	requireRefusal(t, err, http.StatusConflict, "not_ackable")
	requireOpenResults(t, data, 1)
}

func TestASplitChildNeedsItsOwnSplittingParent(t *testing.T) {
	t.Parallel()
	data, parent := splitting(t)
	data.cfg.Producers = map[string][]string{"producer": {"work", "rest"}, "stranger": {"work"}}
	data.cfg.Queues["rest"] = data.cfg.Queues["work"]
	unsplit := submit(t, data.store, data.cfg, strings.Replace(document, `"x"`, `"whole"`, 1))
	child := func(key, id string) string {
		return strings.Replace(document, `"x"`, `"`+key+`","parent_id":"`+id+`"`, 1)
	}
	refusals := map[string]struct {
		producer, body string
		status         int
		code           string
	}{
		"another producer": {"stranger", child("x/0/2", parent), http.StatusBadRequest, "bad_split_child"},
		"another queue": {
			"producer", strings.Replace(child("x/0/2", parent), `"queue":"work"`, `"queue":"rest"`, 1),
			http.StatusBadRequest, "bad_split_child",
		},
		"a parent not asked to split": {"producer", child("whole/0/2", unsplit), http.StatusConflict, "parent_not_splitting"},
	}
	for name, c := range refusals {
		t.Log(name)
		_, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, c.producer, []byte(c.body), 6)
		requireRefusal(t, err, c.status, c.code)
	}
	requireState(t, data, parent, "split_requested")
	requireState(t, data, unsplit, "queued")
	submit(t, data.store, data.cfg, child("x/3/4", parent)) // exactly max_split
	requireState(t, data, parent, "superseded")
}

func TestOnlyADeclineOfAnOpenSplitParksTheJob(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		decline, split bool
		state          string
	}{
		"acknowledged only":        {false, false, "split_requested"},
		"declined after its split": {true, true, "superseded"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, id := splitting(t)
			open, err := jobs.ListResults(t.Context(), data.store, "producer", "work", 0, 10)
			if err != nil || len(open) != 1 {
				t.Fatalf("ListResults() = %v, %v; want the split request", open, err)
			}
			if c.split {
				submit(t, data.store, data.cfg, strings.Replace(document, `"x"`, `"x/0/2","parent_id":"`+id+`"`, 1))
			}
			ack := contract.Ack{ResultID: open[0].ResultID, Decline: c.decline}
			if err := jobs.AckResult(t.Context(), data.store, data.cfg, "producer", id, ack, 6); err != nil {
				t.Fatal(err)
			}
			requireState(t, data, id, c.state)
		})
	}
}
