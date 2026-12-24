package jobs

import "errors"

// errNotForRunners is a readable inference input that no runner prompt can be
// made of.
var errNotForRunners = errors.New("jobs: input not usable by runners")
