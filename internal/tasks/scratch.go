package tasks

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// scratch is one attempt's private directory, locked while the attempt runs.
type scratch struct {
	path string
	lock *os.File
}

func newScratch(root string) (*scratch, error) {
	guard, err := lockScratchRoot(root)
	if err != nil {
		return nil, err
	}

	defer func() { _ = guard.Close() }()

	path, err := os.MkdirTemp(root, "attempt-")
	if err != nil {
		return nil, fmt.Errorf("create task scratch: %w", err)
	}

	lock, err := lockDirectory(path, syscall.LOCK_EX)
	if err != nil {
		_ = os.RemoveAll(path)

		return nil, err
	}

	return &scratch{path: path, lock: lock}, nil
}

// record notes the runner's process group and when it started.
func (s *scratch) record(pid int, started time.Time) error {
	line := fmt.Sprintf("%d %d\n", pid, started.Unix())
	if err := os.WriteFile(filepath.Join(s.path, runnerRecord), []byte(line), privateFile); err != nil {
		return fmt.Errorf("record runner: %w", err)
	}

	return nil
}

// remove deletes the directory, so no task input outlives its attempt on disk.
func (s *scratch) remove() {
	_ = os.RemoveAll(s.path)
	_ = s.lock.Close()
}
