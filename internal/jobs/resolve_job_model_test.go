package jobs_test

import (
	"net/http"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func taskStore(t *testing.T) jobTestStore {
	t.Helper()
	data := jobTestStore{openJobs(t), jobConfig()}
	data.cfg.Privacy["mail"] = []string{"ollama", "runner"}
	data.cfg.Trust["internal"] = []string{"owner"}
	data.cfg.Profiles = map[string]config.TaskProfile{
		"files":  {Runner: "cli", Privacy: []string{"mail"}, InputRoot: "/data"},
		"prompt": {Runner: "cli", Privacy: []string{"mail"}},
		"other":  {Runner: "cli", Privacy: []string{"mail"}},
		"manual": {Runner: "lane", Model: "large", Privacy: []string{"mail"}, OnDemand: true},
	}
	queue := data.cfg.Queues["work"]
	queue.Profiles = []string{"files", "prompt"}
	data.cfg.Queues["work"] = queue
	return data
}

func taskDocument(privacy, input string) string {
	return `{"contract":1,"kind":"task","privacy":"` + privacy + `","queue":"work","idempotency_key":"task","input":` + input + `}`
}

func TestATaskIsRefusedOutsideItsGrant(t *testing.T) {
	t.Parallel()
	forbidden, invalid := http.StatusForbidden, http.StatusBadRequest
	cases := map[string]struct {
		privacy, input string
		status         int
		code           string
	}{
		"profile not granted":  {"mail", `{"profile":"other","prompt":"p"}`, forbidden, "profile_not_granted"},
		"unknown profile":      {"mail", `{"profile":"gone","prompt":"p"}`, forbidden, "profile_not_granted"},
		"another runner":       {"mail", `{"profile":"prompt","runner":"other","prompt":"p"}`, invalid, "runner_mismatch"},
		"class not accepted":   {"internal", `{"profile":"prompt","prompt":"p"}`, forbidden, "privacy_not_allowed"},
		"files without root":   {"mail", `{"profile":"prompt","prompt":"p","inputs":["a.md"]}`, invalid, "inputs_not_allowed"},
		"absolute path":        {"mail", `{"profile":"files","prompt":"p","inputs":["/etc/x"]}`, invalid, "bad_input"},
		"parent directory":     {"mail", `{"profile":"files","prompt":"p","inputs":["a/../../x"]}`, invalid, "bad_input"},
		"current directory":    {"mail", `{"profile":"files","prompt":"p","inputs":["./x"]}`, invalid, "bad_input"},
		"backslash":            {"mail", `{"profile":"files","prompt":"p","inputs":["a\\..\\x"]}`, invalid, "bad_input"},
		"NUL":                  {"mail", `{"profile":"files","prompt":"p","inputs":["a\u0000"]}`, invalid, "bad_input"},
		"path of another type": {"mail", `{"profile":"files","prompt":"p","inputs":[1]}`, invalid, "bad_input"},
		"unknown member":       {"mail", `{"profile":"files","prompt":"p","command":"x"}`, invalid, "bad_input"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := taskStore(t)
			_, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, "producer", []byte(taskDocument(c.privacy, c.input)), 0)
			requireRefusal(t, err, c.status, c.code)
		})
	}
	data := taskStore(t)
	submit(t, data.store, data.cfg, taskDocument("mail", `{"profile":"files","runner":"cli","prompt":"p","inputs":["a/b.md"]}`))
}

func TestAnOnDemandProfileTakesNeitherFilesNorItsOwnAnswers(t *testing.T) {
	t.Parallel()
	drain := &policy.LeaseRequest{Node: "local", Kind: "task", Profile: "manual"}
	files := taskStore(t)
	submit(t, files.store, files.cfg, taskDocument("mail", `{"profile":"files","prompt":"p","inputs":["a.md"]}`))
	requireNoLease(t, files, drain, 1)

	for label, leased := range map[string]bool{
		`"provider":"lane","model":"large"`: false,
		`"provider":"lane","model":"small"`: true,
		`"provider":"cli","model":"large"`:  true,
	} {
		data := taskStore(t)
		submit(t, data.store, data.cfg, taskDocument("mail", `{"profile":"prompt","prompt":"p"}`))
		corrupt(t, data, "UPDATE jobs SET pin = 'judge'")
		corrupt(t, data, `UPDATE p.inputs SET body = '{"input":{"prompt":"p","labels":{"A":{`+label+`}}}}'`)
		lease, err := jobs.LeaseJob(t.Context(), data.store, data.cfg, drain, at(1))
		if err != nil || (lease != nil) != leased {
			t.Errorf("judging an answer of %s: lease %v, %v; want leased %v", label, lease, err, leased)
		}
	}
}
