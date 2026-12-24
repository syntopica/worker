package tasks

import "strconv"

// codexReadScope is the codex options that confine a run's commands to
// reading the workspace, the system's own files and the codex binary, which
// starts its own sandbox helper. "-s read-only" is not enough: it blocks
// writes and lets a command read every file the user can, the worker's tokens
// included (measured on codex 0.180.0, macOS, 2026-12-24).
func codexReadScope(binary string) []string {
	return []string{
		"-c", `default_permissions="worker"`,
		"-c", `permissions.worker.filesystem={":minimal"="read",":tmpdir"="deny",":slash_tmp"="deny",` +
			`":workspace_roots"={"."="read"},` + strconv.Quote(binary) + `="read"}`,
	}
}
