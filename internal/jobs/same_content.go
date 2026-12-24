package jobs

import (
	"context"
	"fmt"
	"strings"

	"github.com/syntopica/worker/internal/store"
)

// sameContent reports whether a repeated idempotency key repeats its job. A
// stored hash under a key that is gone, as after a restore, cannot be compared:
// the idempotency key alone then says it is the same job.
func sameContent(ctx context.Context, tx store.Conn, stored, digest string) (bool, error) {
	keyed, err := store.KeyedHash(ctx, tx, digest)
	if err != nil {
		return false, fmt.Errorf("jobs: same_content: %w", err)
	}
	mark, _, _ := strings.Cut(keyed, ":")

	return stored == keyed || !strings.HasPrefix(stored, mark+":"), nil
}
