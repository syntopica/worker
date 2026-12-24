package auth

import "errors"

// ErrUnknownPrincipal refuses to revoke a principal that does not exist.
var ErrUnknownPrincipal = errors.New("unknown principal")
