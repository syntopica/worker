package tasks

import (
	"fmt"
	"os"
	"syscall"
)

// lockDirectory opens a directory and locks it until the file is closed; how
// is a flock operation. The lock ends with the process, however it ends, and
// a runner does not inherit it.
func lockDirectory(path string, how int) (*os.File, error) {
	directory, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open task scratch: %w", err)
	}

	if err := syscall.Flock(int(directory.Fd()), how); err != nil {
		_ = directory.Close()

		return nil, fmt.Errorf("lock task scratch: %w", err)
	}

	return directory, nil
}
