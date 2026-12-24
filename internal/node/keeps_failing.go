package node

import "time"

// keepsFailing counts the attempt's end towards the node's breaker and reports
// whether the node must rest. A released or fenced attempt says nothing about
// the backend, transport_error has its own backoff, and node_error is an input
// that cannot be sent.
func keepsFailing(m *memory, job string, how outcome, why reason, now time.Time) bool {
	if how != succeeded && (how != failed || why == transportError || why == nodeError) {
		return false
	}

	pause := m.failures.Record(job, string(why))
	m.failureUntil = now.Add(pause)

	return pause > 0
}
