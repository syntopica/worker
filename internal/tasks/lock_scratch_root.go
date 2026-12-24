package tasks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// errUnsafeRoot is a scratch root that another user made or can enter.
var errUnsafeRoot = errors.New("task scratch root is not private")

// lockScratchRoot creates the scratch root when needed and locks it, so that a
// new attempt's directory is never seen before it is locked itself. The root
// may be in a shared temporary directory, where anyone can take its name first.
func lockScratchRoot(root string) (*os.File, error) {
	if err := os.Mkdir(root, privateDir); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("create task scratch root: %w", err)
	}

	info, err := os.Lstat(root)
	if err != nil {
		return nil, fmt.Errorf("inspect task scratch root: %w", err)
	}

	owner, known := info.Sys().(*syscall.Stat_t)
	if !known || int(owner.Uid) != os.Getuid() || info.Mode() != fs.ModeDir|privateDir {
		return nil, errUnsafeRoot
	}

	return lockDirectory(root, syscall.LOCK_EX)
}
