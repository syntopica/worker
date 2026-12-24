package tasks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/contract"
	"github.com/syntopica/worker/internal/link"
)

const (
	agyQuota = "error: Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 2h5m."
	// outOfUsage is the sentence cursor prints when its account is spent.
	outOfUsage = "ActionRequiredError: Increase limits for faster responses You're out of usage. " +
		"Switch to Auto, or ask your admin to increase your limit to continue."
	outOfCredits = "Your workspace is out of credits. Ask your workspace owner to refill in order to continue."
	// codexQuote is a model message that repeats the sentence.
	codexQuote = `{"type": "item.completed", "item": {"type": "agent_message", "text": "` + outOfCredits + ` Resets in 300h."}}`
	// codexReports answers with whether its reads are confined, the workspace's entries
	// and whether HOME reached the runner.
	codexReports = `case "$*" in *'default_permissions="worker"'*) flags=confined ;; *) flags=open ;; esac; seen=$(ls | tr '\n' ' ')
while [ $# -gt 1 ]; do [ "$1" = "-o" ] && out=$2; shift; done
printf '{"flags": "%s", "seen": "%s", "home": "%s"}' "$flags" "$seen" "${HOME-unset}" > "$out"`
)

// attempted runs one task under a profile and returns its report and log.
func attempted(
	ctx context.Context, profile *config.TaskProfile, input string, coordinator *fakeLink,
) (report *link.Completion, log string) {
	loop, written := testLoop(coordinator, testConfig(profile))
	lease := testLease(testProfile)
	lease.Input = json.RawMessage(input)

	report = (&attempt{
		loop: loop, lease: lease, profile: profile, started: loop.Now(),
		executor: contract.Executor{Node: testNode, Provider: profile.Runner, Model: profile.Model},
	}).run(ctx)

	return report, written.String()
}

// ending is a report as "outcome/error_code".
func endingOf(report *link.Completion) string {
	if report == nil {
		return "fenced"
	}

	if report.ErrorCode == nil {
		return report.Outcome + "/"
	}

	return report.Outcome + "/" + *report.ErrorCode
}

// answerOf is a report's JSON answer, decoded.
func answerOf(t *testing.T, report *link.Completion) map[string]any {
	t.Helper()

	raw, _ := report.Output["json"].(json.RawMessage)

	var answer map[string]any
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("answer %q: %v", raw, err)
	}

	return answer
}

func TestCodexRunsReadOnlyInAWorkspaceHoldingOnlyTheManifest(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, filepath.Join(root, "d", "a.md"), "A")
	write(t, filepath.Join(root, "b.md"), "B")

	profile := fake(t, "codex", codexReports)
	profile.InputRoot, profile.EnvUnset = root, []string{"HOME"}

	report, _ := attempted(t.Context(), profile, `{"prompt": "p", "inputs": ["d/a.md"], "output_schema": {"type": "object"}}`, &fakeLink{})
	if endingOf(report) != "succeeded/" {
		t.Fatalf("ended %s", endingOf(report))
	}

	want := map[string]any{"flags": "confined", "seen": "d ", "home": "unset"}
	if got := answerOf(t, report); !reflect.DeepEqual(got, want) {
		t.Errorf("answer %v", got)
	}
}

func TestATaskThatCannotStartIsRefusedWithItsCode(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	write(t, outside, "x")

	if err := os.Symlink(outside, filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}

	rooted := fake(t, "codex", "")
	rooted.InputRoot = root

	absent := fake(t, "codex", "")
	absent.Command = filepath.Join(root, "absent")

	cases := map[string]struct {
		profile *config.TaskProfile
		input   string
		want    string
	}{
		"a link out of the root": {rooted, `{"prompt": "p", "inputs": ["link.md"]}`, "failed/input_missing"},
		"inputs without a root":  {fake(t, "codex", ""), `{"prompt": "p", "inputs": ["a.md"]}`, "failed/inputs_not_allowed"},
		"a missing binary":       {absent, `{"prompt": "p"}`, "failed/runner_failed"},
		"an unreadable input":    {fake(t, "codex", ""), `[1]`, "failed/node_error"},
	}

	for name, test := range cases {
		report, _ := attempted(t.Context(), test.profile, test.input, &fakeLink{})
		if endingOf(report) != test.want || report.WallS != 0 {
			t.Errorf("%s: %s wall %v", name, endingOf(report), report.WallS)
		}
	}
}

func TestRunnersEndings(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		runner, body, want string
	}{
		"codex credit wall": {
			"codex", `echo "ERROR: ` + outOfCredits + `" >&2; exit 1`, "failed/quota_wall",
		},
		"codex credit wall event": {
			"codex", `echo '{"type": "error", "message": "` + outOfCredits + `"}'; exit 1`, "failed/quota_wall",
		},
		"codex quoting its wall": {
			"codex", `echo '` + codexQuote + `'; ` + codexAnswers, "succeeded/",
		},
		"codex quoting its wall unanswered": {
			"codex", `echo '` + codexQuote + `'; exit 1`, "failed/runner_failed",
		},
		"codex without an answer": {"codex", "exit 3", "failed/runner_failed"},
		"codex blank answer":      {"codex", `while [ $# -gt 1 ]; do [ "$1" = "-o" ] && printf ' ' > "$2"; shift; done`, "failed/no_output"},
		"codex failure event": {
			"codex", `echo '{"type": "turn.failed", "error": {"message": "429 Too Many Requests"}}'; exit 1`, "failed/rate_limited",
		},
		"agy silent wall":                  {"agy", `echo '{"response": null}'`, "failed/quota_wall"},
		"agy incomplete stream":            {"agy", `echo '{"event": "step_update", "text": "partial"}'`, "failed/no_output"},
		"agy incomplete, exit 1":           {"agy", `echo '{"event": "step_update", "text": "partial"}'; exit 1`, "failed/runner_failed"},
		"agy incomplete, exit 2":           {"agy", `echo '{"event": "step_update", "text": "partial"}'; exit 2`, "failed/runner_failed"},
		"agy rate limit in its result":     {"agy", `echo '{"event": "result", "result": {"status": "ERROR", "error": "429 Too Many Requests", "response": "x"}}'; exit 1`, "failed/rate_limited"},
		"agy sign-in in its result":        {"agy", `echo '{"event": "result", "result": {"status": "ERROR", "error": "401 Unauthorized", "response": "x"}}'; exit 1`, "failed/runner_auth"},
		"agy unserved model in its result": {"agy", `echo '{"event": "result", "result": {"status": "ERROR", "error": "m-1 is not recognized as a known model", "response": "x"}}'; exit 1`, "failed/unknown_model"},
		"agy outage in its result":         {"agy", `echo '{"event": "result", "result": {"status": "ERROR", "error": "503 service unavailable", "response": "x"}}'; exit 1`, "failed/runner_unavailable"},
		"agy other error in its result":    {"agy", `echo '{"event": "result", "result": {"status": "ERROR", "error": "boom", "response": "x"}}'; exit 1`, "failed/runner_failed"},
		"agy quoting an error": {
			"agy", `echo '{"event": "step_update", "text": "429 Too Many Requests"}'; exit 1`, "failed/runner_failed",
		},
		"agy unknown model": {
			"agy", `echo 'model m-1 is not recognized as a known model or custom model in settings' >&2; exit 1`, "failed/unknown_model",
		},
		"claude unknown model": {
			"claude", `echo '{"is_error": true, "result": "There is an issue with the selected model (m-1). It may not exist"}'; exit 1`,
			"failed/unknown_model",
		},
		"cursor out of usage": {"cursor", `printf '%s' "` + outOfUsage + `" >&2; exit 1`, "failed/quota_wall"},
		"cursor quoting its wall": {
			"cursor", `printf '{"is_error": false, "result": "{\\"s\\": \\"%s\\"}"}' "` + outOfUsage + `"`, "succeeded/",
		},
	}

	for name, test := range cases {
		report, _ := attempted(t.Context(), fake(t, test.runner, test.body), `{"prompt": "classify"}`, &fakeLink{})
		if endingOf(report) != test.want {
			t.Errorf("%s: %s", name, endingOf(report))
		}

		if _, resets := report.Usage["wall_resets_in_s"]; resets {
			t.Errorf("%s: a reset nobody named", name)
		}
	}
}

func TestAgyReadsStructuredOutputAndUsageThroughStdin(t *testing.T) {
	t.Parallel()

	body := `stdin=$(cat)
case "$stdin" in *'--help\nclassify"}}') ;; *) exit 9 ;; esac
case " $* " in *" --help "*|*" --dangerously-skip-permissions "*) exit 8 ;; esac
case " $* " in *" --sandbox "*" --json-schema "*) ;; *) exit 7 ;; esac
echo '{"event": "result", "result": {"status": "SUCCESS", "response": "prose", "structured_output": {"ok": true},
 "usage": {"input_tokens": 3, "output_tokens": 2}}}' | tr -d '\n'`

	report, _ := attempted(
		t.Context(), fake(t, "agy", body), `{"prompt": "--help\nclassify", "output_schema": {"type": "object"}}`, &fakeLink{},
	)
	if endingOf(report) != "succeeded/" {
		t.Fatalf("ended %s", endingOf(report))
	}

	if got := answerOf(t, report); !reflect.DeepEqual(got, map[string]any{"ok": true}) {
		t.Errorf("answer %v", got)
	}

	if !reflect.DeepEqual(report.Usage, map[string]any{"tokens_in": int64(3), "tokens_out": int64(2)}) {
		t.Errorf("usage %v", report.Usage)
	}
}

func TestCursorTakesThePromptOnStdinAndTheLastObjectOfItsResult(t *testing.T) {
	t.Parallel()

	body := `printf '{"is_error": false, "result": "narrating {not json} then {\\"echo\\": \\"%s\\"}"}' "$(cat)"`

	// The prompt's credential never reaches the runner.
	secret := "sk-" + strings.Repeat("a", 40)

	prompt := `{"prompt": "big ` + secret + ` prompt. Your code is ٤８2913"}`
	report, _ := attempted(t.Context(), fake(t, "cursor", body), prompt, &fakeLink{})
	if endingOf(report) != "succeeded/" {
		t.Fatalf("ended %s", endingOf(report))
	}

	echo, _ := answerOf(t, report)["echo"].(string)
	if echo != "big [REDACTED] prompt. Your code is [REDACTED]" {
		t.Errorf("echo %q", echo)
	}
}

func TestAWallReportsWhenItResetsAndAnUnmatchedFailureStaysOutOfTheLog(t *testing.T) {
	t.Parallel()

	report, _ := attempted(t.Context(), fake(t, "agy", `printf '%s' "`+agyQuota+`" >&2; exit 1`), `{"prompt": "p"}`, &fakeLink{})
	if endingOf(report) != "failed/quota_wall" || report.Usage["wall_resets_in_s"] != 7500.0 {
		t.Errorf("%s usage %v", endingOf(report), report.Usage)
	}

	report, log := attempted(
		t.Context(), fake(t, "agy", `echo "model gemini-x is not available" >&2; exit 1`), `{"prompt": "p"}`, &fakeLink{},
	)
	if endingOf(report) != "failed/runner_failed" || log != "worker: runner_failed agy:m-1\n" {
		t.Errorf("%s log %q", endingOf(report), log)
	}
}

func TestAttemptReportsOverrunFencingAndShutdown(t *testing.T) {
	t.Parallel()

	overrunning := fake(t, "agy", "sleep 60")
	overrunning.Timeout = 200 * time.Millisecond

	cases := map[string]struct {
		profile     *config.TaskProfile
		coordinator *fakeLink
		want        string
		cancel      bool
	}{
		"overrun": {overrunning, &fakeLink{}, "failed/timeout", false},
		"fenced":  {fake(t, "agy", "sleep 60"), &fakeLink{fenced: true}, "fenced", false},
		"stopped": {fake(t, "codex", "sleep 60"), &fakeLink{}, "preempted/node_shutdown", true},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			if test.cancel {
				timer := time.AfterFunc(100*time.Millisecond, stop)
				defer timer.Stop()
			}
			started := time.Now()

			report, _ := attempted(ctx, test.profile, `{"prompt":"fixture prompt"}`, test.coordinator)
			if endingOf(report) != test.want || time.Since(started) > 10*time.Second {
				t.Errorf("%s after %s, want %s", endingOf(report), time.Since(started), test.want)
			}
		})
	}
}

func TestAFencedTaskIsLoggedAndNeverCompleted(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{fenced: true, leases: []*contract.Lease{testLease(testProfile)}}
	loop, log := testLoop(coordinator, testConfig(fake(t, "codex", "sleep 60")))

	if resting, err := loop.step(t.Context(), loop.Config()); resting || err != nil {
		t.Fatalf("resting %v, err %v", resting, err)
	}

	if len(coordinator.completed) != 0 || log.String() != "worker: task fenced job=j\n" {
		t.Errorf("completed %d, log %q", len(coordinator.completed), log.String())
	}
}

func TestOnDemandDrainsItsProfileThenFlushes(t *testing.T) {
	t.Parallel()

	before := 12.5
	coordinator := &fakeLink{leases: []*contract.Lease{testLease(testProfile), testLease(testProfile), testLease(testProfile)}}
	cfg := testConfig(fake(t, "codex", codexAnswers))

	drain := func() *OnDemand {
		loop, _ := testLoop(coordinator, cfg)
		loop.Sample = nil

		return &OnDemand{Loop: loop, Profile: testProfile, OverridePins: true, CreatedBefore: &before}
	}

	if ran := RunOnDemand(t.Context(), []*OnDemand{drain(), drain()}); ran != 3 {
		t.Errorf("ran %d", ran)
	}

	if got := coordinator.ended(); got != strings.Repeat(" succeeded/", 3)[1:] || coordinator.flushed != 2 {
		t.Errorf("ended %q, flushed %d", got, coordinator.flushed)
	}

	request := coordinator.requests[0]
	if request.Profile != testProfile || !request.OverridePins || request.CreatedBefore != &before || request.UserActive {
		t.Errorf("request %+v", request)
	}
}

func TestASlotThatKeepsFailingWithOneCodeRests(t *testing.T) {
	t.Parallel()

	leases := make([]*contract.Lease, 5)
	for i := range leases {
		leases[i] = testLease(testProfile)
		leases[i].JobID = strconv.Itoa(i)
	}

	coordinator := &fakeLink{leases: leases}
	loop, _ := testLoop(coordinator, testConfig(fake(t, "codex", "exit 1")))
	now := time.Unix(1000, 0)
	loop.Now = func() time.Time { return now }

	steps := []struct {
		after   time.Duration
		resting bool
		ran     int
	}{{0, false, 1}, {0, false, 2}, {0, true, 3}, {299 * time.Second, true, 3}, {time.Second, true, 4}}
	for i, step := range steps {
		now = now.Add(step.after)
		if resting, err := loop.step(t.Context(), loop.Config()); resting != step.resting || err != nil || len(coordinator.completed) != step.ran {
			t.Fatalf("step %d: resting %v, err %v, ran %d; want %+v", i, resting, err, len(coordinator.completed), step)
		}
	}

	if ran := (&OnDemand{Loop: loop, Profile: testProfile}).Run(t.Context()); ran != 1 {
		t.Errorf("ran %d; want the drain to stop on the same failure", ran)
	}
}

func TestAJobsOwnFaultNeverRestsTheSlot(t *testing.T) {
	t.Parallel()

	loop, _ := testLoop(&fakeLink{}, testConfig(fake(t, "codex", codexAnswers)))

	for i := range 5 {
		for _, code := range []reason{inputMissing, quotaWall, runnerAuth} {
			if loop.mustRest(strconv.Itoa(i), &link.Completion{ErrorCode: new(string(code))}) {
				t.Fatalf("%s rested the slot", code)
			}
		}
	}
}

func TestARateLimitRestsTheSlotAndEndsTheOnDemandDrain(t *testing.T) {
	t.Parallel()

	const limited = `echo '{"type": "turn.failed", "error": {"message": "429 Too Many Requests"}}'; exit 1`

	coordinator := &fakeLink{leases: []*contract.Lease{testLease(testProfile), testLease(testProfile), testLease(testProfile)}}
	loop, _ := testLoop(coordinator, testConfig(fake(t, "codex", limited)))

	if resting, err := loop.step(t.Context(), loop.Config()); !resting || err != nil {
		t.Errorf("resting %v, err %v; want a rest", resting, err)
	}

	if ran := (&OnDemand{Loop: loop, Profile: testProfile}).Run(t.Context()); ran != 1 || coordinator.flushed != 2 {
		t.Errorf("ran %d, flushed %d; want the drain to stop after one", ran, coordinator.flushed)
	}

	if got := coordinator.ended(); got != strings.Repeat(" failed/rate_limited", 2)[1:] {
		t.Errorf("ended %q", got)
	}
}
