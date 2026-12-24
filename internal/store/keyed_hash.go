package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
)

//go:embed sql/hash_key.sql
var hashKeySQL string

// KeyedHash is the form a content hash is stored in: the mark of this store's
// key, a colon and the HMAC of the hash. The metadata file is backed up and the
// key is not, since it lives in the payload file, so a backup cannot confirm a
// guess of what a job said. A hash with another mark was made under a key that
// is gone.
func KeyedHash(ctx context.Context, conn Conn, hash string) (string, error) {
	const markBytes = 4

	var key []byte
	if err := conn.QueryRowContext(ctx, hashKeySQL).Scan(&key); err != nil {
		return "", fmt.Errorf("read hash key: %w", err)
	}

	mac := hmac.New(sha256.New, key)
	mark := hex.EncodeToString(mac.Sum(nil)[:markBytes])
	mac.Write([]byte(hash))

	return mark + ":" + hex.EncodeToString(mac.Sum(nil)), nil
}
