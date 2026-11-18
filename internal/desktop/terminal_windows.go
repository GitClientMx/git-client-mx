package desktop

import (
	"context"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// OpenTerminal opent een terminal in dir met Claude Code erin: Windows Terminal als die er is,
// anders een eigen consolevenster. Is Claude Code niet te vinden, dan wikkelt de fout
// exec.ErrNotFound in.
//
// dir komt van git (een worktree) en Claude Code krijgt geen argumenten mee: er gaat niets van
// de gebruiker of een agent op de commandoregel. Windows Terminal leest ";" als scheidingsteken
// tussen tabbladen, dus een map met ";" erin gaat niet via Windows Terminal.
func OpenTerminal(dir string) error {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return err
	}

	// Niet de context van de aanroep: als die afloopt, zou exec de terminal sluiten. De terminal
	// hoort te blijven tot de gebruiker hem zelf dichtdoet.
	ctx := context.Background()

	if terminal, err := exec.LookPath("wt.exe"); err == nil && !strings.Contains(dir, ";") {
		return start(exec.CommandContext(ctx, terminal, "-d", dir, claude))
	}

	cmd := exec.CommandContext(ctx, claude)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}

	return start(cmd)
}

// start start cmd en laat hem los: de terminal leeft verder als de app dichtgaat.
func start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}

	return cmd.Process.Release()
}
