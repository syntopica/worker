package tasks

import (
	"os"
	"path/filepath"
)

// insideDirectory reports whether path is directory or lies under it, by file
// identity: on a file system that ignores letter case, one directory has many
// spellings.
func insideDirectory(directory, path string) bool {
	wanted, err := os.Stat(directory)
	if err != nil {
		return false
	}

	for {
		if here, err := os.Stat(path); err == nil && os.SameFile(wanted, here) {
			return true
		}

		parent := filepath.Dir(path)
		if parent == path {
			return false
		}

		path = parent
	}
}
