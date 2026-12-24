package coordinator_test

import (
	"testing"
	"time"

	"github.com/syntopica/worker/internal/client"
	"github.com/syntopica/worker/internal/store"
)

func TestRetentionRunsWhenTheShadowStepFails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := startServer(t)
	submitInference(t, client.New(f.url, f.producer, nil), "retained")
	f.stop()

	state, err := store.Open(ctx, f.state)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = state.Close() }()
	for _, statement := range []string{
		"UPDATE jobs SET state = 'cancelled', finished = 1, updated = 1",
		"DROP TABLE judgements",
		"CREATE TABLE judgements (queue, created)",
	} {
		if _, err := state.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	f.start(t)

	inputs := 1
	for deadline := time.Now().Add(10 * time.Second); inputs > 0 && time.Now().Before(deadline); {
		if err := state.QueryRowContext(ctx, "SELECT count(*) FROM p.inputs").Scan(&inputs); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if inputs != 0 {
		t.Fatal("retention did not run after the shadow step failed")
	}
}
