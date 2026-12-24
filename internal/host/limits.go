package host

// Limits are a node's own thresholds for its host state.
type Limits struct {
	// MaxLoad is the one-minute load above which a server counts as in use;
	// nil means none.
	MaxLoad *float64
	// MinFreePct is the free memory, in percent, below which memory presses.
	MinFreePct float64
}
