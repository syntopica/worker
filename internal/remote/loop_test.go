package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/contract"
	"github.com/syntopica/worker/internal/link"
)

const (
	testNode  = "node-a"
	testModel = "vendor/model:free"
	testQueue = "pa.bulk"
)

// fakeLink hands out one lease and records what the loop sends.
type fakeLink struct {
	mu        sync.Mutex
	flushes   int
	lease     *contract.Lease
	fenced    bool
	completed []*link.Completion
}

func (f *fakeLink) LeaseRemote(context.Context) *contract.Lease {
	f.mu.Lock()
	defer f.mu.Unlock()

	lease := f.lease
	f.lease = nil

	return lease
}

func (f *fakeLink) Flush(context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.flushes++
}

func (f *fakeLink) Heartbeat(context.Context, string, int64, bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return !f.fenced
}

func (f *fakeLink) Complete(_ context.Context, _ string, _ int64, report *link.Completion) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.completed = append(f.completed, report)
}

// ended lists each completion as "outcome/error_code".
func (f *fakeLink) ended() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]string, 0, len(f.completed))

	for _, report := range f.completed {
		code := ""
		if report.ErrorCode != nil {
			code = *report.ErrorCode
		}

		out = append(out, report.Outcome+"/"+code)
	}

	return strings.Join(out, " ")
}

// fakeProvider answers every call the same way, after wait is closed when set.
type fakeProvider struct {
	mu     sync.Mutex
	left   int
	known  bool
	answer *Answer
	code   string
	wait   chan struct{}
	bodies []map[string]any
}

func (f *fakeProvider) Headroom(context.Context) (left int, known bool) {
	return f.left, f.known
}

func (f *fakeProvider) Post(ctx context.Context, body map[string]any) (answer *Answer, code string) {
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	f.mu.Unlock()

	if f.wait != nil {
		select {
		case <-f.wait:
		case <-ctx.Done():
			return nil, string(transportError)
		}
	}

	return f.answer, f.code
}

func testLease(privacy string) *contract.Lease {
	return &contract.Lease{
		JobID: "j", AttemptID: "a", Generation: 1, Model: testModel, Queue: testQueue, Privacy: privacy,
		Input: json.RawMessage(`{"messages": [{"role": "user", "content": "hi"}]}`),
	}
}

func testConfig() *config.Config {
	return &config.Config{
		MaxPayloadBytes: 10000,

		Nodes:   map[string]config.NodePolicy{testNode: {Name: testNode, Trust: "owner"}},
		Queues:  map[string]config.QueuePolicy{testQueue: {Name: testQueue}},
		Privacy: map[string][]string{"public": {provider}, "internal": {"ollama"}},
		Trust:   map[string][]string{"public": {"owner"}, "internal": {"owner"}},
	}
}

func testLoop(coordinator *fakeLink, remote Provider, cfg *config.Config) (*Loop, *bytes.Buffer) {
	log := &bytes.Buffer{}

	return &Loop{
		Name:   testNode,
		Config: func() *config.Config { return cfg },
		Link:   coordinator,
		Remote: remote,
		Pace:   &Pacer{},
		Now:    time.Now,
		Sleep:  func(context.Context, time.Duration) {},
		Beat:   time.Millisecond,
		Log:    log,
	}, log
}

func TestNoHeadroomOrUnknownHeadroomRestsWithoutLeasing(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{lease: testLease("public")}

	for _, remote := range []*fakeProvider{{left: 0, known: true}, {left: 9, known: false}} {
		loop, _ := testLoop(coordinator, remote, testConfig())
		if rest, err := loop.step(t.Context()); rest != noHeadroomRest || err != nil {
			t.Errorf("rest %v err %v", rest, err)
		}
	}

	if coordinator.lease == nil || coordinator.ended() != "" {
		t.Error("the lease was taken")
	}

	if coordinator.flushes != 2 {
		t.Errorf("held completions were sent %d times", coordinator.flushes)
	}
}

func TestNothingToEscalateRestsBriefly(t *testing.T) {
	t.Parallel()

	loop, _ := testLoop(&fakeLink{}, &fakeProvider{left: 3, known: true}, testConfig())
	if rest, err := loop.step(t.Context()); rest != idleRest || err != nil {
		t.Errorf("rest %v err %v", rest, err)
	}
}

func TestSlotsThatShareAKeyTakeTurns(t *testing.T) {
	t.Parallel()

	now := time.Now()
	remote := &fakeProvider{left: 3, known: true, code: string(rateLimited)}
	first, _ := testLoop(&fakeLink{lease: testLease("public")}, remote, testConfig())
	other, _ := testLoop(&fakeLink{lease: testLease("public")}, remote, testConfig())
	other.Pace = first.Pace
	first.Now = func() time.Time { return now }
	other.Now = first.Now

	for _, turn := range []struct {
		loop  *Loop
		after time.Duration
		want  time.Duration
		calls int
	}{
		{first, 0, rateLimitedRest, 1},
		{other, time.Second, rateLimitedRest - time.Second, 1},
		{other, rateLimitedRest - time.Second, rateLimitedRest, 2},
	} {
		now = now.Add(turn.after)
		if rest, err := turn.loop.step(t.Context()); rest != turn.want || err != nil || len(remote.bodies) != turn.calls {
			t.Fatalf("rest %v err %v after %d calls, want %v and %d", rest, err, len(remote.bodies), turn.want, turn.calls)
		}
	}
}

func TestAModelThatIsNotFreeIsNeverCalled(t *testing.T) {
	t.Parallel()

	for _, paid := range []string{"lease", "fallback"} {
		coordinator := &fakeLink{lease: testLease("public")}
		cfg := testConfig()
		if paid == "lease" {
			coordinator.lease.Model = "vendor/model"
		} else {
			cfg.Queues[testQueue] = config.QueuePolicy{
				OpenRouter: &config.OpenRouterRoute{Fallbacks: []string{"vendor/model"}},
			}
		}

		remote := &fakeProvider{left: 3, known: true}
		loop, _ := testLoop(coordinator, remote, cfg)
		if _, err := loop.step(t.Context()); err != nil {
			t.Fatal(err)
		}

		if coordinator.ended() != "failed/model_not_free" || len(remote.bodies) != 0 {
			t.Errorf("%s: ended %q, %d calls", paid, coordinator.ended(), len(remote.bodies))
		}
	}
}

func TestAnAnswerOverThePayloadLimitKeepsItsCost(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{lease: testLease("public")}
	cfg := testConfig()
	cfg.MaxPayloadBytes = 10
	loop, log := testLoop(coordinator, &fakeProvider{left: 3, known: true, answer: &Answer{Content: "{}", CostUSD: 0.5}}, cfg)

	if rest, err := loop.step(t.Context()); rest != costRest || err != nil || loop.Pace.Claim(time.Now()) <= minGap {
		t.Errorf("a charged call rested the key %v, err %v", rest, err)
	}

	if !strings.HasSuffix(log.String(), "worker: remote cost_reported job=j\n") {
		t.Errorf("log %q", log)
	}

	if got := coordinator.ended(); got != "failed/output_too_large" || coordinator.completed[0].Usage["cost_usd"] != 0.5 {
		t.Errorf("ended %q usage %v", got, coordinator.completed[0].Usage)
	}
}

func TestARunReportsTheRemoteExecutorAndTheModelActuallyUsed(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{lease: testLease("public")}
	remote := &fakeProvider{left: 3, known: true, answer: &Answer{Model: "vendor/other:free", Content: "{}", TokensIn: 7}}
	loop, log := testLoop(coordinator, remote, testConfig())

	if rest, err := loop.step(t.Context()); rest != minGap || err != nil {
		t.Fatalf("rest %v err %v", rest, err)
	}

	done := coordinator.completed[0]
	if done.Outcome != string(succeeded) || done.ErrorCode != nil || done.Usage["tokens_in"] != 7 {
		t.Errorf("completion %+v", done)
	}

	if done.Executor != (contract.Executor{Node: testNode, Provider: provider, Model: "vendor/other:free"}) {
		t.Errorf("executor %+v", done.Executor)
	}

	if _, zdr := remote.bodies[0]["provider"]; zdr || log.Len() != 0 {
		t.Errorf("public job sent with zdr, or logged: %q", log)
	}
}

func TestARateLimitedCallRestsTheLoopFiveMinutes(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{lease: testLease("public")}
	loop, log := testLoop(coordinator, &fakeProvider{left: 3, known: true, code: string(rateLimited)}, testConfig())

	if rest, err := loop.step(t.Context()); rest != rateLimitedRest || err != nil {
		t.Errorf("rest %v err %v", rest, err)
	}

	if coordinator.ended() != "failed/rate_limited" || log.String() != "worker: remote failed: rate_limited job=j\n" {
		t.Errorf("ended %q log %q", coordinator.ended(), log)
	}
}

func TestARemoteThatKeepsFailingWithOneCodeRestsLonger(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{}
	remote := &fakeProvider{left: 3, known: true, code: "http_402"}
	loop, _ := testLoop(coordinator, remote, testConfig())
	now := time.Now()
	loop.Now = func() time.Time {
		now = now.Add(minGap)

		return now
	}

	for i, want := range []time.Duration{minGap, minGap, 5 * time.Minute, 10 * time.Minute} {
		coordinator.lease = testLease("public")
		coordinator.lease.JobID = strconv.Itoa(i)
		if rest, err := loop.step(t.Context()); rest != want || err != nil {
			t.Fatalf("step %d: rest %v err %v, want %v", i, rest, err, want)
		}
	}

	if rest := loop.restAfter("j", failed, nodeError); rest != minGap {
		t.Errorf("an input that cannot be sent rested the loop %v", rest)
	}

	remote.code, remote.answer = "", &Answer{Content: "{}"}
	coordinator.lease = testLease("public")
	if rest, err := loop.step(t.Context()); rest != minGap || err != nil {
		t.Errorf("rest %v err %v after a success", rest, err)
	}
}

func TestALeaseThisNodeMayNotSendRemoteIsRefusedUnrun(t *testing.T) {
	t.Parallel()

	coordinator := &fakeLink{lease: testLease("internal")}
	remote := &fakeProvider{left: 3, known: true}
	loop, _ := testLoop(coordinator, remote, testConfig())

	if rest, err := loop.step(t.Context()); rest != minGap || err != nil {
		t.Errorf("rest %v err %v", rest, err)
	}

	if coordinator.ended() != "failed/privacy_refused" || len(remote.bodies) != 0 {
		t.Errorf("ended %q, %d calls", coordinator.ended(), len(remote.bodies))
	}
}

func TestAnUnknownNodeFailsTheIterationAndTheLoopRests(t *testing.T) {
	t.Parallel()

	loop, log := testLoop(&fakeLink{}, &fakeProvider{}, testConfig())
	loop.Name = "node-z"

	ctx, cancel := context.WithCancel(t.Context())

	var rested time.Duration

	loop.Sleep = func(_ context.Context, wait time.Duration) {
		rested = wait

		cancel()
	}

	if err := loop.Run(ctx); err == nil || rested != errorRest {
		t.Errorf("err %v rested %v", err, rested)
	}

	if log.String() != "worker: remote iteration failed: unknown_node\n" {
		t.Errorf("log %q", log)
	}
}

// as is a decoded JSON value of the type the test expects.
func as[T any](t *testing.T, value any) T {
	t.Helper()

	typed, ok := value.(T)
	if !ok {
		t.Fatalf("%v is a %T", value, value)
	}

	return typed
}
