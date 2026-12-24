package store

import "errors"

// ErrNewerStore refuses a store that a newer binary has migrated: this one
// does not know what its rows mean.
var ErrNewerStore = errors.New("store schema is newer than this worker")
