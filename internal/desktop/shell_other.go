//go:build !windows

package desktop

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

// RunShell draait command met sh in dir, met env als omgeving en stdout en stderr naar out.
func RunShell(ctx context.Context, dir, command string, env []string, out io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 10 * time.Second

	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case ctx.Err() != nil:
		return -1, ctx.Err()
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return exit.ExitCode(), nil
	default:
		return -1, err
	}
}
