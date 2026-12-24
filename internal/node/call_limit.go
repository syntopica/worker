package node

import "time"

// callLimit is the longest a call may take in all: a model stuck in a loop is
// never silent.
const callLimit = 2 * time.Hour
