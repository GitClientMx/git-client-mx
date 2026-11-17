//go:build !windows

package desktop

import (
	"errors"
	"fmt"
)

// OpenTerminal kan alleen op Windows (terminal_windows.go).
func OpenTerminal(string) error {
	return fmt.Errorf("opening a terminal: %w", errors.ErrUnsupported)
}
