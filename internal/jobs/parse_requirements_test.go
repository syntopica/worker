package jobs_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
)

func TestAModelTooSmallForTheJobIsPassedOver(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ requirements, model, refusal string }{
		"no minimum":            {`"models":["small","large"]`, "small", ""},
		"null":                  {`"models":["small","large"],"min_context":null`, "small", ""},
		"the first fits":        {`"models":["small","large"],"min_context":8192`, "small", ""},
		"the next fits":         {`"models":["small","large"],"min_context":32000`, "large", ""},
		"none fits":             {`"models":["small","large"],"min_context":99999`, "", "context_too_small"},
		"unknown models":        {`"models":["gone"],"min_context":1`, "", "unknown_model"},
		"not a count":           {`"models":["small"],"min_context":"many"`, "", "bad_requirements"},
		"a negative count":      {`"models":["small"],"min_context":-1`, "", "bad_requirements"},
		"the tier's is smaller": {`"models":["large"],"min_context":32000},"tier":"strong","x":{`, "large", ""},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := jobTestStore{openJobs(t), jobConfig()}
			data.cfg.Models = map[string]config.ModelPin{"small": {NumCtx: 8192}, "large": {NumCtx: 40960}}
			queue := data.cfg.Queues["work"]
			queue.Tiers = map[string]config.TierRoute{"strong": {Models: []string{"small"}}}
			data.cfg.Queues["work"] = queue
			raw := strings.Replace(document, `"models":["model"]`, test.requirements, 1)
			id, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, "producer", []byte(raw), 0)
			if test.refusal != "" {
				requireRefusal(t, err, http.StatusBadRequest, test.refusal)
				return
			}
			var model string
			if err != nil || data.store.QueryRowContext(t.Context(), "SELECT model FROM jobs WHERE id = ?", id).Scan(&model) != nil || model != test.model {
				t.Fatalf("SubmitJob() runs on %q, %v; want %q", model, err, test.model)
			}
		})
	}
}

func TestATaskThatExcludesProvidersIsRefused(t *testing.T) {
	t.Parallel()
	data := taskStore(t)
	raw := strings.Replace(taskDocument("mail", `{"profile":"prompt","prompt":"p"}`), `"kind"`,
		`"requirements":{"exclude_providers":["cli"]},"kind"`, 1)
	_, _, err := jobs.SubmitJob(t.Context(), data.store, data.cfg, "producer", []byte(raw), 0)
	requireRefusal(t, err, http.StatusBadRequest, "exclusions_not_supported")
	submit(t, data.store, data.cfg, strings.Replace(raw, `["cli"]`, `[]`, 1))
}
