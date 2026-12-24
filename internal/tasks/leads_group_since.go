package tasks

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	psPath = "/bin/ps"
	psWait = 5 * time.Second
	// startSlack absorbs the whole seconds ps prints and a corrected clock.
	startSlack = 3 * time.Second
)

// leadsGroupSince reports whether pid still is the group leader that started at
// that time. The system reuses process ids, so the id alone proves nothing. A
// group whose leader is gone cannot be told from a stranger's, and is not one.
func leadsGroupSince(ctx context.Context, pid int, started time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, psWait)
	defer cancel()

	cmd := exec.CommandContext(ctx, psPath, "-o", "pgid=,lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = []string{"LC_ALL=C", "TZ=UTC"}

	out, err := cmd.Output()

	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil // no such process
	}

	if err != nil {
		return false, fmt.Errorf("read runner process: %w", err)
	}

	group, start, _ := strings.Cut(strings.TrimSpace(string(out)), " ")

	at, err := time.Parse(time.ANSIC, strings.TrimSpace(start))
	if err != nil {
		return false, fmt.Errorf("read runner start: %w", err)
	}

	return group == strconv.Itoa(pid) && at.Sub(started).Abs() <= startSlack, nil
}
