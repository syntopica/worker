package tasks

import (
	"os"
	"path/filepath"
	"strconv"
)

// ScratchRoot is the directory that holds this user's task attempts. It is
// outside the instance, so a runner never works inside its files.
func ScratchRoot() string {
	return filepath.Join(os.TempDir(), "worker-tasks-"+strconv.Itoa(os.Getuid()))
}
