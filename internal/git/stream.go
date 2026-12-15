package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Progress is één voortgangsmelding van git, zoals "Receiving objects: 45% (450/1000)".
type Progress struct {
	// Phase is wat git aan het doen is, zoals "Receiving objects".
	Phase string
	// Percent is 0 tot en met 100, of -1 als git geen percentage gaf.
	Percent int
	// Text is de hele regel, zonder "remote: " ervoor.
	Text string
}

var progressPattern = regexp.MustCompile(`^(?:remote: )?([^:]+):\s+(\d{1,3})%`)

// ParseProgress leest een regel van git --progress.
func ParseProgress(line string) Progress {
	text := strings.TrimSpace(strings.TrimPrefix(line, "remote: "))
	if m := progressPattern.FindStringSubmatch(line); m != nil {
		percent, _ := strconv.Atoi(m[2])

		return Progress{Phase: strings.TrimSpace(m[1]), Percent: min(percent, 100), Text: text}
	}

	return Progress{Percent: -1, Text: text}
}

// RunProgress voert git uit en geeft elke regel op stderr door aan onProgress, terwijl git loopt.
// git schrijft voortgang met "\r" om dezelfde regel bij te werken; die telt hier ook als einde van
// een regel. Bij een fout bevat Error de laatste regels van stderr.
func (r *Runner) RunProgress(ctx context.Context, dir string, onProgress func(Progress), args ...string) ([]byte, error) {
	binary, err := r.Binary()
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, binary, append(r.baseArgsFor(ctx, dir, false), args...)...)
	cmd.Dir = dir
	cmd.Env = r.environment()
	cmd.SysProcAttr = sysProcAttr()
	cmd.WaitDelay = gitWaitDelay

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}

	started := time.Now()
	if err := cmd.Start(); err != nil {
		r.note(dir, false, args, started, -1, err.Error())

		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}

	// Alleen de laatste regels bewaren: voortgang levert er duizenden op.
	var tail []string
	scanner := bufio.NewScanner(stderrPipe)
	scanner.Split(scanLinesOrCarriageReturns)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if onProgress != nil {
			onProgress(ParseProgress(line))
		}
		if p := ParseProgress(line); p.Percent < 0 || p.Percent == 100 {
			tail = append(tail, line)
			if len(tail) > 20 {
				tail = tail[1:]
			}
		}
	}
	// Lees de rest weg, anders blijft git hangen op een volle pipe.
	_, _ = io.Copy(io.Discard, stderrPipe)

	err = cmd.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		r.note(dir, false, args, started, -1, ctxErr.Error())

		return nil, ctxErr
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		text := message([]byte(strings.Join(tail, "\n")), stdout.Bytes())
		r.note(dir, false, args, started, exitErr.ExitCode(), text)

		return stdout.Bytes(), &Error{Args: args, ExitCode: exitErr.ExitCode(), Stderr: text}
	}
	if err != nil {
		r.note(dir, false, args, started, -1, err.Error())

		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	r.note(dir, false, args, started, 0, "")

	return stdout.Bytes(), nil
}

// scanLinesOrCarriageReturns is bufio.ScanLines, maar dan ook met "\r" als einde van een regel.
func scanLinesOrCarriageReturns(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}

	return 0, nil, nil
}
