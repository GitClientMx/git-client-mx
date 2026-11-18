//go:build !windows

package desktop

import (
	"errors"
	"fmt"
)

// OpenClaudeDesktop kan alleen op Windows (claude_desktop_windows.go).
func OpenClaudeDesktop(string) error {
	return fmt.Errorf("opening Claude Desktop: %w", errors.ErrUnsupported)
}
