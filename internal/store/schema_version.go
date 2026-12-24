package store

import (
	"context"
	"fmt"
)

// schemaVersion reads the version a store was migrated to, zero for a new one,
// and refuses a newer one than this binary writes.
func schemaVersion(ctx context.Context, conn Conn) (int, error) {
	var found int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&found); err != nil {
		return 0, fmt.Errorf("read store version: %w", err)
	}
	if found > Version {
		return found, ErrNewerStore
	}
	return found, nil
}
