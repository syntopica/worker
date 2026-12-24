package tasks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// RemoveOrphans deletes the scratch directories of attempts whose executor was
// killed, first killing a runner that outlived it, and returns how many it
// deleted. An attempt that is still running holds its lock and is left alone.
func RemoveOrphans(ctx context.Context, root string) (int, error) {
	guard, err := lockScratchRoot(root)
	if err != nil {
		return 0, err
	}

	defer func() { _ = guard.Close() }()

	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, fmt.Errorf("list task scratch: %w", err)
	}

	removed := 0

	var failures []error

	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())

		lock, err := lockDirectory(path, syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			continue
		}

		if err == nil {
			err = removeOrphan(ctx, path)
			_ = lock.Close()
		}

		if err != nil {
			failures = append(failures, err)

			continue
		}

		removed++
	}

	return removed, errors.Join(failures...)
}

// removeOrphan keeps the directory when it cannot tell whether its runner is
// alive, so the next start tries again.
func removeOrphan(ctx context.Context, path string) error {
	var pid, started int64

	raw, err := os.ReadFile(filepath.Join(path, runnerRecord))
	if err == nil {
		_, err = fmt.Sscan(string(raw), &pid, &started)
	}

	// Without a whole record there is no process to look for.
	if err == nil && pid > 1 {
		alive, err := leadsGroupSince(ctx, int(pid), time.Unix(started, 0))
		if err != nil {
			return err
		}

		if alive {
			_ = syscall.Kill(-int(pid), syscall.SIGKILL)
		}
	}

	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove task scratch: %w", err)
	}

	return nil
}
