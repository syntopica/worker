package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/store"
)

// loadReadableInput returns nil for an input that is lost or cannot be read, so
// that the caller settles that one job instead of failing on it every time.
func loadReadableInput(ctx context.Context, tx store.Conn, id string) (map[string]any, error) {
	input, err := loadJobInput(ctx, tx, id)
	if unreadablePayload(err) {
		input, err = nil, nil
	}
	return input, err
}
