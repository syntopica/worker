package cli

import "errors"

// errNoAnswer is a coordinator that did not answer before the wait was over.
var errNoAnswer = errors.New("no answer")
