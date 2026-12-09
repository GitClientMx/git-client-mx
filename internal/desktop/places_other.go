//go:build !windows

package desktop

import (
	"errors"
	"fmt"
)

// OpenInExplorer kan alleen op Windows (places_windows.go).
func OpenInExplorer(string, bool) error {
	return fmt.Errorf("opening a file manager: %w", errors.ErrUnsupported)
}

// OpenShellWindow kan alleen op Windows (places_windows.go).
func OpenShellWindow(string) error {
	return fmt.Errorf("opening a terminal window: %w", errors.ErrUnsupported)
}
