//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"time"
)

// PseudoConsole kan alleen op Windows (pseudoconsole_windows.go).
type PseudoConsole struct{}

// StartClaudeInPseudoConsole kan alleen op Windows.
func StartClaudeInPseudoConsole(string, int, int) (*PseudoConsole, error) {
	return nil, fmt.Errorf("starting Claude Code in the app: %w", errors.ErrUnsupported)
}

func (*PseudoConsole) PID() int                  { return 0 }
func (*PseudoConsole) Started() time.Time        { return time.Time{} }
func (*PseudoConsole) Read([]byte) (int, error)  { return 0, errors.ErrUnsupported }
func (*PseudoConsole) Write([]byte) (int, error) { return 0, errors.ErrUnsupported }
func (*PseudoConsole) Resize(int, int) error     { return errors.ErrUnsupported }
func (*PseudoConsole) Wait() int                 { return -1 }
func (*PseudoConsole) Kill() error               { return errors.ErrUnsupported }
func (*PseudoConsole) Close()                    {}
