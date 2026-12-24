package node

import (
	"strconv"
	"testing"
	"time"
)

func at(seconds int64) time.Time { return time.Unix(seconds, 0) }

func TestTheBackoffDoublesCapsAtTwoHoursAndResetsOnSuccess(t *testing.T) {
	t.Parallel()

	m := newMemory()

	for _, want := range []int64{900, 1800, 3600, 7200, 7200} {
		settleAttempt(m, testModel, true, preempted, memoryPressure, at(0))

		if !m.backoffUntil.Equal(at(want)) || m.pressureStreak != pressureSamples {
			t.Fatalf("backoff until %v, want %d", m.backoffUntil, want)
		}
	}

	settleAttempt(m, testModel, true, succeeded, "", at(10))
	settleAttempt(m, testModel, true, preempted, memoryPressure, at(10))

	if !m.backoffUntil.Equal(at(910)) {
		t.Fatalf("backoff until %v", m.backoffUntil)
	}
}

func TestOnlyAFailureThatRanOwnsItsModel(t *testing.T) {
	t.Parallel()

	for _, why := range []reason{timedOut, contextTooSmall, transportError, "http_500"} {
		m := newMemory()
		settleAttempt(m, testModel, false, failed, why, at(0))

		if want := why == timedOut || why == contextTooSmall; m.owned[testModel] != want {
			t.Errorf("%s: owned %v, want %v", why, m.owned[testModel], want)
		}
	}
}

func TestConsecutiveTransportFailuresBackOffAndSuccessResets(t *testing.T) {
	t.Parallel()

	m := newMemory()
	m.normalSince = new(at(0))

	for _, want := range []int64{1030, 1060, 1120, 1240, 1480, 1960} {
		if !settleAttempt(m, testModel, true, failed, transportError, at(1000)) || !m.transportUntil.Equal(at(want)) {
			t.Fatalf("transport until %v, want %d", m.transportUntil, want)
		}
	}

	if nodeBlock(m, idleState(), at(1959), false) != transportBackoff || nodeBlock(m, idleState(), at(1960), false) != "" {
		t.Fatal("the transport backoff does not end at its time")
	}

	if settleAttempt(m, testModel, true, failed, "http_500", at(2000)) || m.transportFailures != 0 {
		t.Fatal("another failure counted as transport")
	}

	settleAttempt(m, testModel, true, failed, transportError, at(2800))
	settleAttempt(m, testModel, true, succeeded, "", at(2830))
	if !settleAttempt(m, testModel, true, failed, transportError, at(2831)) || !m.transportUntil.Equal(at(2861)) {
		t.Fatalf("transport until %v after success, want %v", m.transportUntil, at(2861))
	}
}

func TestANodeThatKeepsFailingWithOneCodeRests(t *testing.T) {
	t.Parallel()

	m := newMemory()
	m.normalSince = new(at(0))

	for i, why := range []reason{nodeError, nodeError, nodeError, transportError, transportError, transportError} {
		if keepsFailing(m, strconv.Itoa(i), failed, why, at(1000)) {
			t.Fatalf("%s tripped the breaker", why)
		}
	}

	for i, want := range []bool{false, false, true} {
		if got := keepsFailing(m, strconv.Itoa(i), failed, "http_404", at(1000)); got != want {
			t.Fatalf("failure %d: rest %v, want %v", i+1, got, want)
		}
	}

	if keepsFailing(m, "j", preempted, userActive, at(1001)) {
		t.Fatal("a preemption counted as a failure")
	}

	if nodeBlock(m, idleState(), at(1299), false) != failureBackoff || nodeBlock(m, idleState(), at(1300), false) != "" {
		t.Fatal("the failure backoff does not end at its time")
	}

	if keepsFailing(m, "j", succeeded, "", at(1300)) || keepsFailing(m, "k", failed, "http_404", at(1301)) {
		t.Fatal("a success did not reset the count")
	}
}

func TestTransportBackoffRemainsCappedThrough85Failures(t *testing.T) {
	t.Parallel()

	m := newMemory()

	for range 6 {
		settleAttempt(m, testModel, true, failed, transportError, at(1000))
	}

	for failure := 7; failure <= 85; failure++ {
		settleAttempt(m, testModel, true, failed, transportError, at(1000))
		if !m.transportUntil.Equal(at(2800)) {
			t.Fatalf("failure %d: transport until %v, want %v", failure, m.transportUntil, at(2800))
		}
	}
}

func TestOnlyAnAttemptThatRanMakesTheModelTheNodesOwn(t *testing.T) {
	t.Parallel()

	m := newMemory()

	for _, why := range []reason{transportError, nodeError, "http_404"} {
		settleAttempt(m, testModel, false, failed, why, at(0))
	}

	if len(m.owned) != 0 {
		t.Fatal("a failed attempt owns the model")
	}

	settleAttempt(m, testModel, false, drainFailed, userActive, at(0))

	if !m.owned[testModel] || m.failedModel != testModel {
		t.Fatalf("memory: %+v", m)
	}
}
