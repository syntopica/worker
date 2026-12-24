package jobs_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
)

func TestRetryAcknowledgesTheOriginalWithinItsOutstandingLimit(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	data := jobTestStore{openJobs(t), jobConfig()}
	queue := data.cfg.Queues["work"]
	queue.MaxOutstanding = 1
	data.cfg.Queues["work"] = queue
	id := submit(t, data.store, data.cfg, strings.Replace(document, `"kind"`, `"max_attempts":1,"kind"`, 1))
	lease := leaseAt(t, localLeaseRequest(), data, 1)
	report := &jobs.CompletionReport{Outcome: "failed", ErrorCode: "unrecognized private text"}
	state, err := jobs.CompleteAttempt(ctx, data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, 2)
	if err != nil || state != "failed" {
		t.Fatalf("CompleteAttempt() = %q, %v; want failed", state, err)
	}
	job, err := jobs.GetJob(ctx, data.store, data.cfg, "producer", id, 2)
	if err != nil || job.Error == nil || *job.Error != "executor_error" {
		t.Fatalf("GetJob() = %v, %v; want the allowlisted code", job, err)
	}
	retry, err := jobs.RetryJob(ctx, data.store, data.cfg, id, "operator", 3)
	if err != nil || !retry.Created || retry.ID == id {
		t.Fatalf("RetryJob() = %v, %v; want a new job", retry, err)
	}
	_, err = jobs.ReadAdminContent(ctx, data.store, id, "mail", "operator", 4)
	requireRefusal(t, err, http.StatusGone, "content_gone")
	if got := leaseAt(t, localLeaseRequest(), data, 4); got.JobID != retry.ID {
		t.Fatalf("LeaseJob().JobID = %q, want retry %q", got.JobID, retry.ID)
	}
}

func TestARetryKeepsTheExclusionsAndRefusesLostContent(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "openrouter"}
	id := submit(t, data.store, data.cfg, strings.Replace(document, `"models"`, `"exclude_providers":["openrouter"],"models"`, 1))
	producer := "producer"
	if _, err := jobs.CancelJob(t.Context(), data.store, &producer, id, 1); err != nil {
		t.Fatal(err)
	}
	_, err := jobs.RetryJob(t.Context(), data.store, data.cfg, id, "admin", 2)
	requireRefusal(t, err, http.StatusGone, "content_gone")

	failed := submit(t, data.store, data.cfg, strings.Replace(document, `"x","requirements":{`,
		`"next","max_attempts":1,"requirements":{"exclude_providers":["openrouter"],`, 1))
	corrupt(t, data, "UPDATE jobs SET state = 'failed' WHERE id = '"+failed+"'")
	copied, err := jobs.RetryJob(t.Context(), data.store, data.cfg, failed, "admin", 3)
	if err != nil || !copied.Created {
		t.Fatalf("RetryJob() = %v, %v; want a copy", copied, err)
	}
	var excluded string
	err = data.store.QueryRowContext(t.Context(), "SELECT exclude_providers FROM jobs WHERE id = ?", copied.ID).Scan(&excluded)
	if err != nil || excluded != `["openrouter"]` {
		t.Fatalf("copy excludes %q, %v; want openrouter", excluded, err)
	}

	corrupt(t, data, "UPDATE jobs SET state = 'failed'")
	corrupt(t, data, "UPDATE p.inputs SET body = '{'")
	_, err = jobs.RetryJob(t.Context(), data.store, data.cfg, copied.ID, "admin", 4)
	requireRefusal(t, err, http.StatusGone, "content_gone")
}

func TestARepeatedRetryOfASensitiveJobReturnsTheSameCopy(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	id := submit(t, data.store, data.cfg, document)
	corrupt(t, data, "UPDATE jobs SET state = 'failed'")
	first, err := jobs.RetryJob(t.Context(), data.store, data.cfg, id, "operator", 3)
	if err != nil || !first.Created {
		t.Fatalf("RetryJob() = %v, %v; want a copy", first, err)
	}
	requireCount(t, data, "SELECT count(*) FROM p.inputs", 1)
	again, err := jobs.RetryJob(t.Context(), data.store, data.cfg, id, "operator", 4)
	if err != nil || again.Created || again.ID != first.ID {
		t.Fatalf("second RetryJob() = %v, %v; want the same copy %s", again, err, first.ID)
	}
}

func TestARetryKeepsTheModelChosenForItsMinimumContext(t *testing.T) {
	t.Parallel()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Models = map[string]config.ModelPin{"small": {NumCtx: 8192}, "large": {NumCtx: 40960}}
	queue := data.cfg.Queues["work"]
	queue.Tiers = map[string]config.TierRoute{"strong": {Models: []string{"small"}}}
	data.cfg.Queues["work"] = queue
	id := submit(t, data.store, data.cfg, strings.Replace(document, `"models":["model"]`,
		`"models":["large"],"min_context":32000},"tier":"strong","x":{`, 1))
	corrupt(t, data, "UPDATE jobs SET state = 'failed'")
	if _, err := jobs.RetryJob(t.Context(), data.store, data.cfg, id, "operator", 3); err != nil {
		t.Fatal(err)
	}
	requireCount(t, data, "SELECT count(*) FROM jobs WHERE model = 'large'", 2)
}
