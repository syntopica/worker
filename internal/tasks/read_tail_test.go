package tasks

import (
	"path/filepath"
	"testing"
)

func TestReadTailKeepsTheEndOfALongFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "stdout")
	write(t, path, "0123456789")

	for limit, want := range map[int64]string{4: "6789", 10: "0123456789", 100: "0123456789"} {
		if got := readTail(path, limit); got != want {
			t.Errorf("readTail(%d) = %q, want %q", limit, got, want)
		}
	}

	if got := readTail(path+".absent", 4); got != "" {
		t.Errorf("an absent file read as %q", got)
	}
}
