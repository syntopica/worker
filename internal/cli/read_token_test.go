package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//nolint:paralleltest // newInstance sets the environment.
func TestTheMissingTokenHintIsACommandThatWorks(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	if err := os.Remove(filepath.Join(root, "state", "tokens", "admin.token")); err != nil {
		t.Fatal(err)
	}

	_, _, stderr := invoke(t, "", "status")
	_, hint, found := strings.Cut(strings.TrimSuffix(strings.TrimSpace(stderr), ")"), "(run: worker ")
	if !found {
		t.Fatalf("status without a token = %q, want a command to run", stderr)
	}
	if code, _, stderr := invoke(t, "", strings.Fields(hint)...); code != 0 {
		t.Errorf("%q = %d, %q", hint, code, stderr)
	}
}
