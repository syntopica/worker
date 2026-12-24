package store

import (
	"context"
	_ "embed"
	"fmt"
)

//go:embed sql/plain_hashes.sql
var plainHashesSQL string

//go:embed sql/key_plain_hash.sql
var keyPlainHashSQL string

// keyPlainHashes gives the content hashes of a store from before version 11
// their keyed form.
func keyPlainHashes(ctx context.Context, tx Conn) error {
	rows, err := tx.QueryContext(ctx, plainHashesSQL)
	if err != nil {
		return fmt.Errorf("list plain hashes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	plain := map[string]string{}
	for rows.Next() {
		var id, hash string
		if err := rows.Scan(&id, &hash); err != nil {
			return fmt.Errorf("read plain hash: %w", err)
		}
		plain[id] = hash
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list plain hashes: %w", err)
	}

	for id, hash := range plain {
		keyed, err := KeyedHash(ctx, tx, hash)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, keyPlainHashSQL, keyed, id); err != nil {
			return fmt.Errorf("key plain hash: %w", err)
		}
	}

	return nil
}
