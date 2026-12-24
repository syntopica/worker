package jobs

// retryKey is the idempotency key of a job's retry copy: one per original.
func retryKey(id string) string {
	return "retry:" + id
}
