//go:build !windows

package services

import (
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// runShell draait command met sh in dir.
func runShell(ctx context.Context, dir, command string, out io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = ShellEnv()
	// Eigen procesgroep, zodat bij annuleren ook npm test of go test stopt en niet alleen sh.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second

	return exitCode(cmd.Run())
}
