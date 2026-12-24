package cli

import (
	"errors"
	"io/fs"

	"github.com/syntopica/worker/internal/store"
)

// backupExit is the exit status of a backup and what to say about it.
func backupExit(err error) (int, error) {
	switch {
	case err == nil:
		return 0, nil
	case errors.Is(err, store.ErrBackupSourceMissing):
		return usageExit, userError("no metadata store")
	case errors.Is(err, store.ErrBackupDestination) && errors.Is(err, fs.ErrExist):
		return usageExit, userError("backup destination already exists")
	case errors.Is(err, store.ErrBackupDestination):
		return usageExit, userError("backup destination cannot be created")
	default:
		return failedExit, err
	}
}
