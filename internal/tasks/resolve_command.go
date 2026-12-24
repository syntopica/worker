package tasks

import (
	"os/exec"
	"path/filepath"
)

// resolveCommand is the file a command name runs, with its links followed, or
// the name itself when there is none: starting it then reports the failure.
func resolveCommand(name string) string {
	found, err := exec.LookPath(name)
	if err != nil {
		return name
	}

	file, err := filepath.EvalSymlinks(found)
	if err != nil {
		return name
	}

	return file
}
