//go:build !windows

package services

import (
	"context"
	"io"
	"os/exec"
	"time"
)

// runShell draait command met sh in dir.
func runShell(ctx context.Context, dir, command string, out io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = ShellEnv()
	cmd.WaitDelay = 10 * time.Second

	return exitCode(cmd.Run())
}
