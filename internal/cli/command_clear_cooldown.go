package cli

import "context"

func (c *command) clearCooldown(ctx context.Context) (int, error) {
	flags := c.flags("clear-cooldown RUNNER[:MODEL]")
	if err := c.parse(flags, 1); err != nil {
		return usageExit, err
	}
	admin, err := c.client("admin", "admin")
	if err != nil {
		return usageExit, err
	}
	runner := flags.Arg(0)
	if err := admin.ClearCooldown(ctx, runner); err != nil {
		return failedExit, err
	}
	return 0, writeJSON(c.out, map[string]string{"cleared": runner}, false)
}
