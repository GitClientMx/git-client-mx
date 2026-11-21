//go:build !windows

package desktop

import (
	"errors"
	"fmt"
)

// OpenFile kan alleen op Windows (open_file_windows.go).
func OpenFile(string, string) error {
	return fmt.Errorf("opening a file in an editor: %w", errors.ErrUnsupported)
}
