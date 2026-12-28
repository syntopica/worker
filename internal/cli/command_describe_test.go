package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//nolint:paralleltest // newInstance sets the environment.
func TestAnUnknownConfigurationFieldIsNamed(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"privcy":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, stderr := invoke(t, "", "status"); !strings.Contains(stderr, `unknown field "privcy"`) {
		t.Errorf("status = %q, want the field named", stderr)
	}
}
