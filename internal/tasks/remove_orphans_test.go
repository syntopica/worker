package tasks

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveOrphansKillsTheRunnerOfAKilledExecutor(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "scratch")
	left, runner := orphan(t, root, time.Now())

	assertRemoved(t, root, 1)

	select {
	case <-runner.done:
		assertProcessKilled(t, runner)
	case <-time.After(10 * time.Second):
		t.Fatal("the orphan runner is still alive")
	}

	if _, err := os.Stat(left.path); !os.IsNotExist(err) {
		t.Fatalf("stale scratch still exists: %v", err)
	}
}

func TestRemoveOrphansSparesAReusedProcessID(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "scratch")
	_, runner := orphan(t, root, time.Now().Add(-time.Hour))

	assertRemoved(t, root, 1)

	select {
	case <-runner.done:
		t.Fatal("a process that started at another time was killed")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestRemoveOrphansLeavesARunningAttempt(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "scratch")

	running, err := newScratch(root)
	if err != nil {
		t.Fatal(err)
	}

	assertRemoved(t, root, 0)

	if _, err = os.Stat(running.path); err != nil {
		t.Fatalf("a running attempt lost its scratch: %v", err)
	}

	running.remove()

	// An executor killed before it started a runner leaves no record.
	bare, err := newScratch(root)
	if err != nil {
		t.Fatal(err)
	}

	_ = bare.lock.Close()

	assertRemoved(t, root, 1)
}

func TestScratchRefusesARootThatIsNotPrivate(t *testing.T) {
	t.Parallel()

	private, linked, open := t.TempDir(), filepath.Join(t.TempDir(), "link"), filepath.Join(t.TempDir(), "open")
	if err := os.Symlink(private, linked); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(open, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, root := range []string{linked, open} {
		if _, err := newScratch(root); err == nil {
			t.Errorf("%s was accepted", filepath.Base(root))
		}
	}
}

// orphan is what a killed executor leaves: a live runner, its record and an
// unlocked scratch directory.
func orphan(t *testing.T, root string, started time.Time) (*scratch, *process) {
	t.Helper()

	left, err := newScratch(root)
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := streams(left.path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = stdout.Close(), stderr.Close() }()

	profile := fake(t, "codex", "exec sleep 60")

	runner, err := startProcess(profile, &invocation{argv: []string{profile.Command}}, left.path, stdout, stderr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(runner.kill)

	if err := left.record(runner.cmd.Process.Pid, started); err != nil {
		t.Fatal(err)
	}

	_ = left.lock.Close()

	return left, runner
}

// assertRemoved allows for a parallel test's fork, whose child shares every
// lock of this process until it runs its command.
func assertRemoved(t *testing.T, root string, want int) {
	t.Helper()

	total := 0

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		removed, err := RemoveOrphans(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}

		if total += removed; total >= want || time.Now().After(deadline) {
			break
		}
	}

	if total != want {
		t.Fatalf("RemoveOrphans() removed %d; want %d", total, want)
	}
}
