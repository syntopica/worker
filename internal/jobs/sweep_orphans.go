package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/store"
)

// orphanGraceSeconds is how long a payload may lack its job before it is
// deleted: the time to notice that the wrong metadata file was restored.
const orphanGraceSeconds = 7 * daySeconds

// sweepOrphans deletes the payloads that no job or result has named for the
// whole grace period, one batch per pass. Metadata without any job is taken
// for a lost or misplaced file: nothing is deleted, and the time starts again.
func sweepOrphans(ctx context.Context, s *store.Store, now float64) (int, error) {
	return write(ctx, s, func(tx store.Conn) (int, error) {
		if err := run(ctx, tx, "mark_orphans", params{keyNow: now}); err != nil {
			return 0, err
		}

		ids, err := queryStrings(ctx, tx, "old_orphans", params{"before": now - orphanGraceSeconds, keyLimit: retentionBatchLimit})
		if err != nil {
			return 0, err
		}

		for _, id := range ids {
			if err := run(ctx, tx, "delete_orphan", params{keyID: id}); err != nil {
				return 0, err
			}
		}

		return len(ids), nil
	})
}
