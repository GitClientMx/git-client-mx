package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrNotRepository betekent dat een map niet in een git-werkmap ligt. Een bare repository telt
// ook niet: daar is geen werkmap om wijzigingen in te tonen.
var ErrNotRepository = errors.New("git: not inside a work tree")

// Head beschrijft waar HEAD naar wijst.
type Head struct {
	// Branch is de korte naam van de huidige branch; leeg als HEAD detached is.
	Branch string
	// Commit is de volledige hash van HEAD; leeg zolang de branch nog geen commits heeft.
	Commit   string
	Detached bool
	// Unborn betekent dat de branch nog geen enkele commit heeft, zoals direct na `git init`.
	Unborn bool
}

// Toplevel geeft de hoofdmap van de werkmap waar dir in ligt.
func (r *Runner) Toplevel(ctx context.Context, dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("git: %s: %w", dir, fs.ErrNotExist)
	}

	out, err := r.Read(ctx, dir, "rev-parse", "--show-toplevel")

	var gitErr *Error
	if errors.As(err, &gitErr) && gitErr.ExitCode == 128 {
		return "", ErrNotRepository
	}
	if err != nil {
		return "", err
	}

	root := strings.TrimSpace(string(out))
	if root == "" {
		return "", ErrNotRepository
	}

	// git geeft op Windows "C:/pad/naar/repo".
	return filepath.FromSlash(root), nil
}

// Head bepaalt de branch en commit van HEAD in de werkmap root.
func (r *Runner) Head(ctx context.Context, root string) (Head, error) {
	var head Head

	// Exitcode 1 zonder melding betekent: HEAD is geen symbolische ref, dus detached.
	out, err := r.Read(ctx, root, "symbolic-ref", "--quiet", "--short", "HEAD")
	switch {
	case err == nil:
		head.Branch = strings.TrimSpace(string(out))
	case isExit(err, 1):
		head.Detached = true
	default:
		return Head{}, err
	}

	// Exitcode 1 betekent hier: HEAD wijst naar een branch zonder commits.
	out, err = r.Read(ctx, root, "rev-parse", "--quiet", "--verify", "HEAD^{commit}")
	switch {
	case err == nil:
		head.Commit = strings.TrimSpace(string(out))
	case isExit(err, 1):
		head.Unborn = true
	default:
		return Head{}, err
	}

	return head, nil
}

// isExit zegt of err een git-aanroep is die met exitcode code eindigde.
func isExit(err error, code int) bool {
	var gitErr *Error

	return errors.As(err, &gitErr) && gitErr.ExitCode == code
}
