package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/syntopica/worker/internal/store"
)

func TestDailyBackupKeepsABoundedNumberOfDays(t *testing.T) {
	t.Parallel()

	state, dest := t.TempDir(), filepath.Join(t.TempDir(), "backups")
	day := time.Date(2026, 1, 30, 4, 0, 0, 0, time.UTC)

	if err := store.DailyBackup(t.Context(), state, dest, day, 2); !errors.Is(err, store.ErrBackupSourceMissing) {
		t.Fatalf("without a store: %v", err)
	}

	if err := store.Migrate(t.Context(), state); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"notes.sqlite3", "worker-meta-2020-01-01.sqlite3.old"} {
		if err := os.WriteFile(filepath.Join(dest, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, days := range []int{0, 1, 1, 2} {
		if err := store.DailyBackup(t.Context(), state, dest, day.AddDate(0, 0, days), 2); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"notes.sqlite3", "worker-meta-2020-01-01.sqlite3.old",
		"worker-meta-2026-01-31.sqlite3", "worker-meta-2026-02-01.sqlite3",
	}
	if names := namesIn(t, dest); !slices.Equal(names, want) {
		t.Errorf("kept %v, want %v", names, want)
	}
}

func TestDailyBackupKeepsTheFileItWrote(t *testing.T) {
	t.Parallel()

	state, dest := t.TempDir(), t.TempDir()
	if err := store.Migrate(t.Context(), state); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dest, "worker-meta-2030-01-01.sqlite3"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	day := time.Date(2026, 1, 30, 4, 0, 0, 0, time.UTC)
	if err := store.DailyBackup(t.Context(), state, dest, day, 1); err != nil {
		t.Fatal(err)
	}

	if names := namesIn(t, dest); !slices.Equal(names, []string{"worker-meta-2026-01-30.sqlite3"}) {
		t.Errorf("kept %v, want the day's file", names)
	}
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}
