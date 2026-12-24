package cli

import "github.com/syntopica/worker/internal/host"

// limits is the node's host limits as configured now. A node the current
// configuration no longer names keeps those it started with.
func (e *executor) limits() host.Limits {
	policy, known := e.current().Nodes[e.name]
	if !known {
		policy = e.policy
	}
	return host.Limits{MaxLoad: policy.MaxLoad, MinFreePct: policy.MinFreePct}
}
