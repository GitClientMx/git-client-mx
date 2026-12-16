//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"time"
)

// OpenTerminal kan alleen op Windows (terminal_windows.go).
func OpenTerminal(string, string, string) (Claude, error) {
	return Claude{}, fmt.Errorf("opening a terminal: %w", errors.ErrUnsupported)
}

// Running kan hier niet kijken. Een lock van de app is dan op Windows gezet; hij blijft staan
// tot de gebruiker hem weghaalt.
func Running(int, time.Time) bool {
	return true
}
