package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// ReadInto is Read, maar schrijft stdout alleen naar w terwijl git loopt en bewaart niets: voor uitvoer die te groot kan
// zijn om in het geheugen te houden, zoals de patches van veel commits. w mag niet falen.
func (r *Runner) ReadInto(ctx context.Context, dir string, w io.Writer, args ...string) error {
	binary, err := r.Binary()
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, binary, append(r.baseArgsFor(ctx, dir, true), withSafeDiff(args)...)...)
	cmd.Dir = dir
	cmd.Env = r.environment()
	cmd.SysProcAttr = sysProcAttr()
	cmd.WaitDelay = gitWaitDelay

	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr

	shown := shownArgs(ctx, args)
	started := time.Now()
	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		r.note(dir, true, shown, started, -1, ctxErr.Error())

		return ctxErr
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		text := message(stderr.Bytes(), nil)
		r.note(dir, true, shown, started, exitErr.ExitCode(), text)

		return &Error{Args: shown, ExitCode: exitErr.ExitCode(), Stderr: text}
	}
	if err != nil {
		r.note(dir, true, shown, started, -1, err.Error())

		return fmt.Errorf("git %s: %w", strings.Join(shown, " "), err)
	}
	r.note(dir, true, shown, started, 0, "")

	return nil
}
