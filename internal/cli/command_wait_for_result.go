package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/syntopica/worker/internal/client"
	"github.com/syntopica/worker/internal/contract"
)

// waitForResult polls until the job has a result or the wait is over.
func (c *command) waitForResult(ctx context.Context, cl *client.Client, id string, args producerArgs) (int, error) {
	const (
		parkedExit  = 3
		pendingExit = 4
	)
	deadline := time.Now().Add(args.wait)
	for ctx.Err() == nil {
		job, err := c.poll(ctx, cl, id, deadline, args)
		if errors.Is(err, errNoAnswer) {
			_, _ = fmt.Fprintf(c.errOut, "worker job %s is unknown: no answer from the coordinator within %gs\n", id, args.wait.Seconds())
			return pendingExit, nil
		}
		if err != nil {
			return failedExit, err
		}
		if code, finished, err := c.collect(ctx, cl, id, job.Result); finished {
			return code, err
		}
		if job.Result == nil && terminal(job.State) {
			_, _ = fmt.Fprintf(c.errOut, "worker job %s is %s with nothing to collect\n", id, job.State)
			return failedExit, nil
		}
		if job.CoolingUntil != nil {
			_, _ = fmt.Fprintf(c.errOut, "worker job %s is parked behind a quota wall\n", id)
			return parkedExit, nil
		}
		left := time.Until(deadline)
		if left <= 0 {
			_, _ = fmt.Fprintf(c.errOut, "worker job %s still %s after %gs\n", id, job.State, args.wait.Seconds())
			return pendingExit, nil
		}
		pause(ctx, min(left, args.poll))
	}
	return failedExit, fmt.Errorf("wait for job: %w", ctx.Err())
}

// poll reads the job's state once. A read the coordinator does not answer, as
// while it restarts, says nothing about the job and is made again.
func (*command) poll(ctx context.Context, cl *client.Client, id string, deadline time.Time, args producerArgs) (runJob, error) {
	for {
		job, err := readRunJob(ctx, cl, id)
		if !unanswered(err) || ctx.Err() != nil {
			return job, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return job, errNoAnswer
		}
		pause(ctx, min(left, args.poll))
	}
}

func (c *command) collect(ctx context.Context, cl *client.Client, id string, result *runResult) (code int, finished bool, err error) {
	if result == nil {
		return 0, false, nil
	}
	split := result.Control != nil && *result.Control == "split_requested"
	if !split {
		// An acknowledged result cannot be read again, so it is shown first.
		if code, err = c.printResult(id, result); err != nil {
			return code, true, err
		}
	}
	if ackErr := cl.Ack(ctx, id, contract.Ack{ResultID: result.ResultID, Decline: split}); ackErr != nil {
		return failedExit, true, ackErr
	}
	return code, !split, nil
}
