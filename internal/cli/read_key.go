package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func readKey(path string) (string, error) {
	const unreadable = userError("the OpenRouter key file cannot be read")
	if relative, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", unreadable
		}
		path = filepath.Join(home, relative)
	}
	key, err := readPrivateFile(path)
	if errors.Is(err, errLooseMode) {
		return "", errLooseMode
	}
	if err != nil {
		return "", unreadable
	}
	return strings.TrimSpace(string(key)), nil
}
