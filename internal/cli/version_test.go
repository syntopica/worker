package cli_test

import (
	"strings"
	"testing"
)

func TestVersionIsPrinted(t *testing.T) {
	t.Parallel()

	if code, stdout, _ := invoke(t, "", "--version"); code != 0 || !strings.HasPrefix(stdout, "worker ") {
		t.Errorf("--version = %d, %q", code, stdout)
	}
}
