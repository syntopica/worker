package cli

import (
	"context"
	"time"

	"github.com/syntopica/worker/internal/store"
)

// backup copies the metadata database to a new file, or with --daily to the
// day's file in a directory it keeps tidy.
func (c *command) backup(ctx context.Context) (int, error) {
	const keepDays = 14 // How many daily backups stay unless --keep says otherwise.
	flags := c.flags("backup [--daily [--keep N]] DEST")
	daily := flags.Bool("daily", false, "")
	keep := flags.Int("keep", keepDays, "")
	if err := c.parse(flags, 1); err != nil {
		return usageExit, err
	}
	_, state, err := resolvePaths()
	if err != nil {
		return usageExit, err
	}
	if *keep < 1 {
		return usageExit, userError("--keep must be at least 1")
	}
	if *daily {
		err = store.DailyBackup(ctx, state, flags.Arg(0), time.Now(), *keep)
	} else {
		err = store.Backup(ctx, state, flags.Arg(0))
	}
	return backupExit(err)
}
