//go:build !windows

package desktop

import (
	"context"
	"errors"
	"io"
)

// RunWSL bestaat alleen op Windows; elders is er geen WSL om tests in te draaien.
func RunWSL(context.Context, []string, io.Writer) (int, error) {
	return -1, errors.ErrUnsupported
}
