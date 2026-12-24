package cli

import (
	"errors"

	"github.com/syntopica/worker/internal/auth"
)

func (c *command) revokeToken() (int, error) {
	flags := c.flags("token revoke --name NAME")
	name := flags.String("name", "", "principal name")
	if err := c.parse(flags, 0); err != nil {
		return usageExit, err
	}
	if *name == "" {
		flags.Usage()
		return usageExit, errUsage
	}
	_, state, err := resolvePaths()
	if err != nil {
		return usageExit, err
	}
	err = auth.RevokePrincipal(state, *name)
	switch {
	case errors.Is(err, auth.ErrInvalidName):
		return usageExit, userError("invalid principal name")
	case errors.Is(err, auth.ErrUnknownPrincipal):
		return failedExit, userError("no such principal")
	case err != nil:
		return failedExit, err
	}
	return 0, writeJSON(c.out, map[string]string{"revoked": *name}, false)
}
