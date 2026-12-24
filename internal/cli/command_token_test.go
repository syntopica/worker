package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestATokenIsAddedAndRevoked(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	file := filepath.Join(root, "state", "tokens", "guest.token")

	code, stdout, stderr := invoke(t, "", "token", "add", "--kind", "node", "--name", "guest")
	stored, err := os.ReadFile(file)
	if code != 0 || err != nil || stdout != string(stored)+"\n" {
		t.Fatalf("token add = %d, %q, %v", code, stderr, err)
	}

	code, stdout, stderr = invoke(t, "", "token", "revoke", "--name", "guest")
	if code != 0 || stdout != "{\"revoked\":\"guest\"}\n" {
		t.Fatalf("token revoke = %d, %q, %q", code, stdout, stderr)
	}
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the revoked token file: %v, want it gone", err)
	}

	code, _, stderr = invoke(t, "", "token", "revoke", "--name", "guest")
	if code != 1 || !strings.Contains(stderr, "no such principal") {
		t.Fatalf("a second revocation = %d, %q", code, stderr)
	}
}

func TestTokenWithoutAKnownActionPrintsItsUsage(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"token"}, {"token", "drop"}, {"token", "revoke"}} {
		if code, _, stderr := invoke(t, "", args...); code != 2 || !strings.Contains(stderr, "usage: worker token") {
			t.Errorf("%v = %d, %q; want the usage", args, code, stderr)
		}
	}
	if code, stdout, _ := invoke(t, "", "token", "--help"); code != 0 || !strings.Contains(stdout, "revoke") {
		t.Errorf("token --help = %d, %q; want the usage", code, stdout)
	}
}
