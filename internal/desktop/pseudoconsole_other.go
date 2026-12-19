//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"time"

	"git-client-mx/internal/agentcli"
)

// PseudoConsole kan alleen op Windows (pseudoconsole_windows.go). Hier bestaat hij alleen zodat de
// rest van de app ook op andere systemen compileert; StartAgentInPseudoConsole maakt er nooit een.
type PseudoConsole struct{}

// StartAgentInPseudoConsole kan alleen op Windows.
func StartAgentInPseudoConsole(string, agentcli.Start, int, int) (*PseudoConsole, error) {
	return nil, fmt.Errorf("starting Claude Code in the app: %w", errors.ErrUnsupported)
}

// PID is hier altijd 0: er draait niets.
func (*PseudoConsole) PID() int { return 0 }

// Started is hier altijd nul: er draait niets.
func (*PseudoConsole) Started() time.Time { return time.Time{} }

// Read kan alleen op Windows.
func (*PseudoConsole) Read([]byte) (int, error) { return 0, errors.ErrUnsupported }

// Write kan alleen op Windows.
func (*PseudoConsole) Write([]byte) (int, error) { return 0, errors.ErrUnsupported }

// Resize kan alleen op Windows.
func (*PseudoConsole) Resize(int, int) error { return errors.ErrUnsupported }

// Wait keert hier meteen terug, zonder exitcode (-1).
func (*PseudoConsole) Wait() int { return -1 }

// Kill kan alleen op Windows.
func (*PseudoConsole) Kill() error { return errors.ErrUnsupported }

// Close doet hier niets.
func (*PseudoConsole) Close() {}

// StartCommandInPseudoConsole kan alleen op Windows.
func StartCommandInPseudoConsole(string, string, []string, int, int) (*PseudoConsole, error) {
	return nil, errors.ErrUnsupported
}
