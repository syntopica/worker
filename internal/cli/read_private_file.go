package cli

import (
	"fmt"
	"io"
	"os"
)

const othersMayRead = 0o077

// readPrivateFile reads a credential, and refuses one that the file's group or
// everyone can read.
func readPrivateFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open credential: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect credential: %w", err)
	}
	if info.Mode().Perm()&othersMayRead != 0 {
		return nil, errLooseMode
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read credential: %w", err)
	}
	return data, nil
}
