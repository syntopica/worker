package auth_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/syntopica/worker/internal/auth"
)

func TestARevokedPrincipalLosesItsTokenAndNobodyElseDoes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	revoked, err := auth.AddPrincipal(dir, "node", "node-a")
	if err != nil {
		t.Fatal(err)
	}

	kept, err := auth.AddPrincipal(dir, "node", "node-b")
	if err != nil {
		t.Fatal(err)
	}

	if err = auth.RevokePrincipal(dir, "node-a"); err != nil {
		t.Fatal(err)
	}

	if _, err = auth.Authenticate(dir, "Bearer "+revoked); err == nil {
		t.Error("the revoked token still authenticates")
	}

	if _, err = os.Stat(filepath.Join(dir, "tokens", "node-a.token")); !os.IsNotExist(err) {
		t.Errorf("the revoked token file: %v, want it gone", err)
	}

	if _, err = auth.Authenticate(dir, "Bearer "+kept); err != nil {
		t.Errorf("the other principal: %v", err)
	}

	if err = auth.RevokePrincipal(dir, "node-a"); !errors.Is(err, auth.ErrUnknownPrincipal) {
		t.Errorf("a second revocation = %v, want ErrUnknownPrincipal", err)
	}

	if err = auth.RevokePrincipal(dir, "../node-b"); !errors.Is(err, auth.ErrInvalidName) {
		t.Errorf("an unsafe name = %v, want ErrInvalidName", err)
	}
}

func TestRevokingFinishesAnInterruptedRevocation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if _, err := auth.AddPrincipal(dir, "node", "node-a"); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "principals.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := auth.RevokePrincipal(dir, "node-a"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "tokens", "node-a.token")); !os.IsNotExist(err) {
		t.Errorf("the leftover token file: %v, want it gone", err)
	}
}
