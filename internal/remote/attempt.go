package remote

import (
	"context"
	"slices"
	"time"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/contract"
	"github.com/syntopica/worker/internal/link"
)

// publicClass is the privacy class that needs no zero data retention.
const publicClass = "public"

// attempt is one leased inference job on its way through the remote endpoint.
type attempt struct {
	loop     *Loop
	lease    *contract.Lease
	executor contract.Executor
	started  time.Time
	cost     float64
}

// posted is what a chat completion call came back with.
type posted struct {
	answer *Answer
	code   string
}

// run sends the job and heartbeats its lease while the call runs. The
// completion is reported unless the attempt was fenced out; why is the
// reported error code.
// A stopped loop hands the job back as a shutdown.
func (a *attempt) run(ctx context.Context, cfg *config.Config) (how outcome, why reason) {
	body, why := a.body(cfg)
	if why != "" {
		a.complete(ctx, failed, why, nil)

		return failed, why
	}

	// A fenced or stopped attempt cancels its call.
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan posted, 1)

	go func() {
		answer, code := a.loop.Remote.Post(callCtx, body)
		done <- posted{answer, code}
	}()

	beat := time.NewTicker(a.loop.Beat)
	defer beat.Stop()

	for {
		select {
		case got := <-done:
			return a.settle(ctx, got)
		case <-ctx.Done():
			return a.settle(ctx, posted{})
		case <-beat.C:
			if !a.loop.Link.Heartbeat(ctx, a.lease.AttemptID, a.lease.Generation, false) {
				return fenced, ""
			}
		}
	}
}

// body is the request the job makes, or the code of what keeps it from being
// sent.
//
// Non-public jobs go to zero-data-retention endpoints unless the queue's
// route turns that off. A pinned job asks its own model only, never the
// route's fallbacks. The configuration already refuses a model that is not
// free; this is the last check before a request leaves.
func (a *attempt) body(cfg *config.Config) (body map[string]any, why reason) {
	route := cfg.Queues[a.lease.Queue].OpenRouter
	if route == nil {
		route = &config.OpenRouterRoute{ZDR: true}
	}

	models := []string{a.lease.Model}
	if !a.lease.Pinned {
		models = append(models, route.Fallbacks...)
	}

	if slices.ContainsFunc(models, func(model string) bool { return !config.FreeModel(model) }) {
		return nil, modelNotFree
	}

	body, err := RequestBody(a.lease.Model, a.lease.Input, route.ZDR && a.lease.Privacy != publicClass, models[1:])
	if err != nil {
		return nil, nodeError
	}

	if route.MaxTokens != nil {
		body["max_tokens"] = *route.MaxTokens
	}

	return body, ""
}

// settle reports the attempt's end. A call that did not answer on a stopped
// loop is handed back, which charges nothing; if the coordinator cannot be
// reached the lease simply expires.
func (a *attempt) settle(ctx context.Context, got posted) (how outcome, why reason) {
	switch {
	case got.answer != nil:
		if got.answer.Model != "" {
			a.executor.Model = got.answer.Model
		}

		how, a.cost = succeeded, got.answer.CostUSD
	case ctx.Err() != nil:
		how, why = preempted, nodeShutdown
	default:
		how, why = failed, reason(got.code)
	}

	a.complete(ctx, how, why, got.answer)

	return how, why
}

// complete reports how the attempt ended.
func (a *attempt) complete(ctx context.Context, how outcome, why reason, answer *Answer) {
	report := &link.Completion{
		Outcome:  string(how),
		Usage:    map[string]any{},
		Executor: a.executor,
		WallS:    a.loop.Now().Sub(a.started).Seconds(),
	}

	if why != "" {
		report.ErrorCode = new(string(why))
	}

	if answer != nil {
		report.Output, report.Usage = answer.Output(), answer.Usage()
	}

	report.CapAnswer(a.loop.Config().MaxPayloadBytes)
	a.loop.Link.Complete(ctx, a.lease.AttemptID, a.lease.Generation, report)
}
