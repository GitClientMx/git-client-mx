//go:build !windows

package desktop

import (
	"errors"
	"fmt"
)

// RunKey bestaat alleen op Windows (autostart_windows.go); elders is autostart niet beschikbaar.
type RunKey struct {
	Path string
	Name string
}

// DefaultRunKey is er alleen zodat main op elk platform compileert.
var DefaultRunKey = RunKey{}

var errAutostart = fmt.Errorf("starting with the system: %w", errors.ErrUnsupported)

// Command kan alleen op Windows.
func (RunKey) Command() (string, bool, error) { return "", false, errAutostart }

// Set kan alleen op Windows.
func (RunKey) Set(string) error { return errAutostart }

// Remove kan alleen op Windows.
func (RunKey) Remove() error { return errAutostart }
