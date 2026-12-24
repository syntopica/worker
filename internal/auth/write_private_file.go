package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const privateFile = 0o600

// writePrivateFile writes a sibling temporary file that is 0600 from its
// first byte and renames it into place.
func writePrivateFile(path string, data []byte) error {
	temporary := path + ".tmp"
	err := os.Remove(temporary)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}

	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_WRONLY|os.O_EXCL, privateFile)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(path), err)
	}
	_, err = file.Write(data)
	err = errors.Join(err, file.Close())
	if err == nil {
		err = os.Rename(temporary, path)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}
