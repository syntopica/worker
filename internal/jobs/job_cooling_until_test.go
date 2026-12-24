package jobs_test

import (
	"fmt"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
)

func TestCoolingUntilCountsOnlyTheProfilesThatTakeTheClass(t *testing.T) {
	t.Parallel()
	for name, narrowed := range map[string]bool{"both take the class": false, "the first no longer does": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := taskStore(t)
			first := data.cfg.Profiles["prompt"]
			first.Runner, first.Privacy = "cli-p", []string{"mail"}
			data.cfg.Profiles["prompt"] = first
			data.cfg.Profiles["other"] = config.TaskProfile{Name: "other", Runner: "cli-o", Privacy: []string{"mail"}}
			queue := data.cfg.Queues["work"]
			queue.Fallbacks = map[string][]string{"prompt": {"other"}}
			data.cfg.Queues["work"] = queue
			id := submit(t, data.store, data.cfg, taskDocument("mail", `{"profile":"prompt","prompt":"p"}`))
			execute(t, data, "INSERT INTO cooldowns (runner, until) VALUES ('cli-o', 1000)")
			if narrowed {
				first.Privacy = []string{"public"}
				data.cfg.Profiles["prompt"] = first
			}
			job, err := jobs.GetJob(t.Context(), data.store, data.cfg, "producer", id, 10)
			if err != nil {
				t.Fatal(err)
			}
			got := "none"
			if job.CoolingUntil != nil {
				got = fmt.Sprint(*job.CoolingUntil)
			}
			if want := map[bool]string{false: "none", true: "1000"}[narrowed]; got != want {
				t.Errorf("cooling until %s, want %s", got, want)
			}
		})
	}
}
