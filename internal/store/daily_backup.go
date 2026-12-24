package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var dailyName = regexp.MustCompile(`^worker-meta-\d{4}-\d{2}-\d{2}\.sqlite3$`)

// DailyBackup writes the day's metadata backup into the directory dest and
// removes the oldest of its own daily files beyond keep. A day already backed
// up is left as it is, and a failed backup removes nothing.
func DailyBackup(ctx context.Context, dir, dest string, day time.Time, keep int) error {
	if err := os.MkdirAll(dest, privateDir); err != nil {
		return fmt.Errorf("%w: %w", ErrBackupDestination, err)
	}
	err := Backup(ctx, dir, filepath.Join(dest, "worker-meta-"+day.Format(time.DateOnly)+".sqlite3"))
	if err != nil && (!errors.Is(err, ErrBackupDestination) || !errors.Is(err, fs.ErrExist)) {
		return err
	}
	return removeOldDays(dest, keep)
}

func removeOldDays(dest string, keep int) error {
	entries, err := os.ReadDir(dest) // Sorted by name, and so by day.
	if err != nil {
		return fmt.Errorf("list daily backups: %w", err)
	}
	var days []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && dailyName.MatchString(entry.Name()) {
			days = append(days, entry.Name())
		}
	}
	for _, name := range days[:max(0, len(days)-keep)] {
		if err := os.Remove(filepath.Join(dest, name)); err != nil {
			return fmt.Errorf("remove an old daily backup: %w", err)
		}
	}
	return nil
}
