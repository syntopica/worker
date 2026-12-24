package store

import (
	"os"
	"path/filepath"
)

// WALBytes is the size of the two databases' write-ahead logs together. A log
// that does not exist, as after a clean close, counts as empty.
func (s *Store) WALBytes() int64 {
	total := int64(0)

	for _, name := range []string{metaFile, payloadFile} {
		if info, err := os.Stat(filepath.Join(s.dir, name+"-wal")); err == nil {
			total += info.Size()
		}
	}

	return total
}
