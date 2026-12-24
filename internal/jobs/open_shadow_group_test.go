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
}

func TestAnOverrideKeepsAJudgeFromAnExcludedRunner(t *testing.T) {
	t.Parallel()
	for excluded, leased := range map[string]bool{`"manual-cli"`: false, ``: true} {
		data := shadowExcluding(t, excluded)
		data.cfg.Queues["work"].Shadow.Targets = []string{"ollama:comparison"}
		data.cfg.Profiles["manual"] = config.TaskProfile{Runner: "manual-cli", Privacy: []string{"mail"}, OnDemand: true}
		finishAnswer(t, data, "model", 1)
		finishAnswer(t, data, "comparison", 3)
		assertAdvanced(t, data, 5, 1)
		assertJudgeState(t, data, "queued")
		override := &policy.LeaseRequest{Node: "local", Kind: "task", Profile: "manual", OverridePins: true}
		lease, err := jobs.LeaseJob(t.Context(), data.store, data.cfg, override, at(6))
		if err != nil || (lease != nil) != leased {
			t.Errorf("excluding [%s]: judge lease %v, %v; want leased %v", excluded, lease, err, leased)
		}
	}
}

func TestShadowCopiesStayWithinTheJobsPrivacyClass(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		change func(*config.Config)
		pins   string
	}{
		"executor not allowed": {
			func(cfg *config.Config) { cfg.Privacy["mail"] = []string{"ollama", "runner"} },
			"ollama:comparison original runner:lane",
		},
		"profile does not accept the class": {
			func(cfg *config.Config) { cfg.Profiles["lane"] = config.TaskProfile{Runner: "lane-cli"} },
			"ollama:comparison openrouter:vendor/m:free original",
		},
		"judge does not accept the class": {
			func(cfg *config.Config) { cfg.Profiles["judge"] = config.TaskProfile{Runner: "judge-cli"} }, "",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := shadowExcluding(t, ``)
			c.change(data.cfg)
			finishAnswer(t, data, "model", 1)
			if got := shadowPins(t, data); got != c.pins {
				t.Fatalf("shadow members = %q; want %q", got, c.pins)
			}
		})
	}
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
