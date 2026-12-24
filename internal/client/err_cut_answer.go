package client

import "errors"

// ErrCutAnswer is an answer whose body could not be read to its end.
var ErrCutAnswer = errors.New("read answer")
