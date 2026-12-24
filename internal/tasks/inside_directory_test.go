package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestADirectoryIsRecognisedUnderAnotherSpelling(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	state := filepath.Join(root, "state")
	alias := filepath.Join(root, "alias")

	write(t, filepath.Join(state, "tokens", "a.token"), "t")
	write(t, filepath.Join(root, "notes.md"), "n")

	if err := os.Symlink(state, alias); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		directory, path string
		want            bool
	}{
		"its own spelling":    {state, filepath.Join(state, "tokens", "a.token"), true},
		"the directory":       {state, state, true},
		"another spelling":    {state, filepath.Join(alias, "tokens", "a.token"), true},
		"a file beside it":    {state, filepath.Join(root, "notes.md"), false},
		"an absent directory": {filepath.Join(root, "absent"), filepath.Join(root, "notes.md"), false},
	}

	for name, test := range cases {
		if got := insideDirectory(test.directory, test.path); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
