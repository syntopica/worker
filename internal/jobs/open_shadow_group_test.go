package jobs_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/jobs"
	"github.com/syntopica/worker/internal/policy"
)

func TestShadowCopiesKeepTheJobsExclusions(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ excluded, pins string }{
		"nothing":       {``, "ollama:comparison openrouter:vendor/m:free original runner:lane"},
		"openrouter":    {`"openrouter"`, "ollama:comparison original runner:lane"},
		"a runner":      {`"lane-cli"`, "ollama:comparison openrouter:vendor/m:free original"},
		"the judge":     {`"judge-cli"`, ""},
		"every target":  {`"openrouter","lane-cli"`, "ollama:comparison original"},
		"another model": {`"other-cli"`, "ollama:comparison openrouter:vendor/m:free original runner:lane"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := shadowExcluding(t, c.excluded)
			finishAnswer(t, data, "model", 1)
			if got := shadowPins(t, data); got != c.pins {
				t.Fatalf("shadow members = %q; want %q", got, c.pins)
			}
		})
	}
}

func TestAnOverrideKeepsAShadowCopyFromAnExcludedRunner(t *testing.T) {
	t.Parallel()
	data := shadowExcluding(t, `"manual-cli"`)
	data.cfg.Profiles["manual"] = config.TaskProfile{Runner: "manual-cli", Privacy: []string{"mail"}, OnDemand: true}
	finishAnswer(t, data, "model", 1)
	override := &policy.LeaseRequest{Node: "local", Kind: "task", Profile: "manual", OverridePins: true}
	requireNoLease(t, data, override, 3)

	if _, err := data.store.ExecContext(t.Context(), "UPDATE jobs SET state = 'succeeded' WHERE producer = '_shadow'"); err != nil {
		t.Fatal(err)
	}
	if _, err := jobs.AdvanceShadowGroups(t.Context(), data.store, data.cfg, 4); err != nil {
		t.Fatal(err)
	}
	requireNoLease(t, data, override, 5)
}

// shadowExcluding queues one job that excludes the quoted providers on a queue
// whose shadow targets span every kind of executor.
func shadowExcluding(t *testing.T, excluded string) jobTestStore {
	t.Helper()
	data := jobTestStore{openJobs(t), jobConfig()}
	configureShadow(t, data)
	if _, err := data.store.ExecContext(t.Context(), "DELETE FROM jobs"); err != nil {
		t.Fatal(err)
	}
	data.cfg.Privacy["mail"] = []string{"ollama", "openrouter", "runner"}
	data.cfg.Queues["work"].Shadow.Targets = []string{"ollama:comparison", "openrouter:vendor/m:free", "runner:lane"}
	data.cfg.Profiles["lane"] = config.TaskProfile{Runner: "lane-cli", Privacy: []string{"mail"}}
	submit(t, data.store, data.cfg, strings.Replace(document, `"models":["model"]`,
		`"models":["model"],"exclude_providers":[`+excluded+`]`, 1))
	return data
}

func shadowPins(t *testing.T, data jobTestStore) string {
	t.Helper()
	rows, err := data.store.QueryContext(t.Context(), "SELECT pin FROM jobs WHERE producer = '_shadow'")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var pins []string
	for rows.Next() {
		var pin string
		if err := rows.Scan(&pin); err != nil {
			t.Fatal(err)
		}
		pins = append(pins, pin)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(pins)
	return strings.Join(pins, " ")
}
