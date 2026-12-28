package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestACredentialOpenToOthersIsRefused(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	path := filepath.Join(state, "tokens", "node-a.token")
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("value\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		mode os.FileMode
		text string
		want error
	}{{0o600, "value", nil}, {0o400, "value", nil}, {0o640, "", errLooseMode}, {0o604, "", errLooseMode}} {
		if err := os.Chmod(path, test.mode); err != nil {
			t.Fatal(err)
		}
		if token, err := readToken(state, nodeCommand, "node-a"); token != test.text || !errors.Is(err, test.want) {
			t.Errorf("mode %o: readToken() = %q, %v; want %q, %v", test.mode, token, err, test.text, test.want)
		}
		if key, err := readKey(path); key != test.text || !errors.Is(err, test.want) {
			t.Errorf("mode %o: readKey() = %q, %v; want %q, %v", test.mode, key, err, test.text, test.want)
		}
	}
}
