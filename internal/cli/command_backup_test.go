package cli_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/syntopica/worker/internal/store"
)

func TestBackupCommandExitStatuses(t *testing.T) {
	root := newInstance(t, "127.0.0.1:0")
	dest := filepath.Join(t.TempDir(), "backup.sqlite3")
	assertBackupExit(t, dest, 2, "worker: no metadata store\n")

	state := filepath.Join(root, "state")
	if err := store.Migrate(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	assertBackupExit(t, dest, 0, "")
	assertBackupExit(t, dest, 2, "worker: backup destination already exists\n")

	daily := t.TempDir()
	assertBackupExit(t, daily, 0, "", "--daily", "--keep", "3")
	assertBackupExit(t, daily, 0, "", "--daily")
	assertBackupExit(t, daily, 2, "worker: --keep must be at least 1\n", "--daily", "--keep", "0")
	if entries, err := os.ReadDir(daily); err != nil || len(entries) != 1 {
		t.Fatalf("daily backups = %v, %v; want one for today", entries, err)
	}

	if err := os.WriteFile(filepath.Join(state, "meta.sqlite3"), []byte("unparseable fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertBackupExit(t, filepath.Join(t.TempDir(), "another.sqlite3"), 1, "worker: backup failed\n")
}

func TestServeSaysTheStoreIsNewer(t *testing.T) {
	state := filepath.Join(newInstance(t, "127.0.0.1:0"), "state")
	if err := store.Migrate(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	database, err := sql.Open("sqlite", filepath.Join(state, "meta.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(t.Context(), "PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	if err = database.Close(); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := invoke(t, "", "serve")
	if code != 2 || stderr != "worker: the store was migrated by a newer worker; run that version or later\n" {
		t.Fatalf("serve = %d, %q", code, stderr)
	}
}

func assertBackupExit(t *testing.T, dest string, wantCode int, wantDiagnostic string, flags ...string) {
	t.Helper()
	code, stdout, stderr := invoke(t, "", append([]string{"backup", dest}, flags...)...)
	if code != wantCode || stdout != "" || stderr != wantDiagnostic {
		t.Fatalf("backup = %d, %q, %q", code, stdout, stderr)
	}
}
