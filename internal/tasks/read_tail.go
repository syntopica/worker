package tasks

import (
	"io"
	"os"
)

// readTail is the last limit bytes of a file's text; a file that cannot be read
// is empty.
func readTail(path string, limit int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}

	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return ""
	}

	text, _ := io.ReadAll(io.NewSectionReader(file, max(0, info.Size()-limit), limit))

	return string(text)
}
