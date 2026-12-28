package cli

import (
	"errors"

	"github.com/syntopica/worker/internal/config"
)

// describe words a local failure, naming only errors that are safe to print.
func (c *command) describe(err error) string {
	var known userError
	var unknown config.UnknownFieldError
	var invalid *config.InvalidError
	switch {
	case errors.As(err, &unknown):
		return unknown.Error()
	case errors.As(err, &invalid):
		return invalid.Problem
	case errors.As(err, &known):
		return known.Error()
	default:
		return c.name + " failed"
	}
}
