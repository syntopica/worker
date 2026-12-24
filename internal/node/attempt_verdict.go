package node

import "github.com/syntopica/worker/internal/host"

// verdict says whether a running attempt must end now: released for the host,
// or failed because its call outlasted callLimit. An empty outcome lets it run.
func (a *attempt) verdict(state host.State) (how outcome, why reason) {
	if state.Pressure.Pressed() {
		a.pressed++
	} else {
		a.pressed = 0
	}

	runWhen := a.lease.RunWhen
	if a.policy.LocalIdleOnly {
		runWhen = runWhenIdle
	}

	if why = sustainedReleaseReason(state, runWhen, a.pressed); why != "" {
		return preempted, why
	}

	if a.wall() > callLimit.Seconds() {
		return failed, timedOut
	}

	return "", ""
}
