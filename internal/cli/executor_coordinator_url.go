package cli

// coordinatorURL is how this node reaches the coordinator: its own
// coordinator_url, else the configured listen address.
func (e *executor) coordinatorURL() string {
	if e.policy.CoordinatorURL != "" {
		return e.policy.CoordinatorURL
	}
	return baseURL(e.cfg)
}
