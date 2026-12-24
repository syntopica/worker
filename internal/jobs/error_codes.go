package jobs

// errorCodes is the fixed vocabulary of reported error codes, http_<status>
// aside. contract/README.md says which of them a result can carry.
func errorCodes() []string {
	return []string{
		"bad_response", stateCancelled, "context_too_small", "drain_failed", codeExecutorError, "host_state_unreadable",
		"input_denied", "input_missing", "input_too_large", "inputs_not_allowed", "lease_lost",
		"memory_pressure", "model_not_free", codeNoOutput, "node_error", "node_shutdown", "on_battery",
		"output_too_large", "privacy_refused",
		codeQuotaWall, codeRateLimited, codeRunnerAuth, "runner_failed", "runner_unavailable",
		codeSchemaViolation, "timeout", "transport_error", codeUnknownModel, "unknown_profile", "user_active",
	}
}
