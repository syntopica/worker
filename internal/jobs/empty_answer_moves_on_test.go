package jobs_test

import (
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

const (
	brokenSchema = "schema_violation"
	noAnswer     = "no_output"
)

// laddered is a store whose one queue goes to a runner, OpenRouter and then,
// after an hour, the local model; only the executors given may take the class.
func laddered(t *testing.T, executors ...string) jobTestStore {
	t.Helper()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = executors
	data.cfg.Profiles = map[string]config.TaskProfile{"auto": {Name: "auto", Runner: "auto-cli", Privacy: []string{"mail"}}}
	queue := data.cfg.Queues["work"]
	queue.LocalAfter = 3600e9
	queue.Runner = &config.RunnerRoute{Profile: "auto"}
	queue.OpenRouter = &config.OpenRouterRoute{Models: map[string]string{"model": "vendor/model:free"}}
	data.cfg.Queues["work"] = queue
	return data
}

// answerBadly leases the job for one executor kind and ends it with code.
func answerBadly(t *testing.T, data jobTestStore, request *policy.LeaseRequest, provider, code string, now float64) string {
	t.Helper()
	lease := leaseAt(t, request, data, now)
	report := &jobs.CompletionReport{Outcome: "failed", ErrorCode: code, Executor: map[string]any{"provider": provider}}
	if code == brokenSchema {
		report.Outcome, report.ErrorCode, report.Output = "succeeded", "", map[string]any{"text": "{}", "json": map[string]any{}}
	}
	state, err := jobs.CompleteAttempt(t.Context(), data.store, data.cfg, lease.AttemptID, lease.Generation, "local", report, now)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

const strictDocument = `{"contract":1,"kind":"inference","privacy":"mail","queue":"work","idempotency_key":"s","max_attempts":3,` +
	`"requirements":{"models":["model"]},"input":{"messages":[{"role":"user","content":"test"}],` +
	`"schema":{"type":"object","required":["a"]}}}`

func TestAnUnusableAnswerMovesTheJobToTheNextExecutor(t *testing.T) {
	t.Parallel()
	runner := &policy.LeaseRequest{Node: "local", Kind: "task"}
	remote := &policy.LeaseRequest{Node: "local", Kind: "openrouter"}
	for _, code := range []string{brokenSchema, noAnswer} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			data := laddered(t, "ollama", "openrouter", "runner")
			submit(t, data.store, data.cfg, strictDocument)
			answerBadly(t, data, runner, "auto-cli", code, 1)
			requireNoLease(t, data, runner, 100)
			answerBadly(t, data, remote, "openrouter", code, 100)
			requireNoLease(t, data, runner, 1000)
			requireNoLease(t, data, remote, 1000)
			leaseAt(t, localLeaseRequest(), data, 1000)
		})
	}
}

func TestAJobWithNoOtherExecutorStaysWithTheRunner(t *testing.T) {
	t.Parallel()
	data := laddered(t, "runner")
	submit(t, data.store, data.cfg, strictDocument)
	runner := &policy.LeaseRequest{Node: "local", Kind: "task"}
	codes := []string{brokenSchema, noAnswer, noAnswer}
	for turn, want := range []string{"queued", "queued", "failed"} {
		if state := answerBadly(t, data, runner, "auto-cli", codes[turn], float64(1+turn*1000)); state != want {
			t.Fatalf("attempt %d left the job %s; want %s", turn+1, state, want)
		}
	}
}

func TestAnUnusableAnswerIsForgottenAfterSixHours(t *testing.T) {
	t.Parallel()
	data := laddered(t, "ollama", "runner")
	submit(t, data.store, data.cfg, strictDocument)
	runner := &policy.LeaseRequest{Node: "local", Kind: "task"}
	answerBadly(t, data, runner, "auto-cli", brokenSchema, 1)
	requireNoLease(t, data, runner, 6*3600)
	leaseAt(t, runner, data, 6*3600+2)
}

func TestOnlyARunnersEmptyAnswerIsFree(t *testing.T) {
	t.Parallel()
	data := laddered(t, "ollama")
	id := submit(t, data.store, data.cfg, strictDocument)
	answerBadly(t, data, localLeaseRequest(), "ollama", noAnswer, 1)
	var charged int
	if err := data.store.QueryRowContext(t.Context(), "SELECT attempts FROM jobs WHERE id = ?", id).Scan(&charged); err != nil || charged != 1 {
		t.Fatalf("charged %d attempts, %v; want 1", charged, err)
	}
}
