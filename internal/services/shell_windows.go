package services

import (
	"context"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// createNoWindow (CREATE_NO_WINDOW): de app heeft geen console, en cmd.exe hoort er geen eigen
// venster bij te openen.
const createNoWindow = 0x08000000

// runShell draait command met cmd.exe in dir. Afbreken stopt alleen cmd.exe zelf; de desktop-app
// geeft daarom desktop.RunShell mee, die alles stopt wat het commando startte.
func runShell(ctx context.Context, dir, command string, out io.Writer) (int, error) {
	shell := shellPath()
	cmd := exec.CommandContext(ctx, shell)
	// Zoals de gebruiker het typte: /s haalt alleen de buitenste aanhalingstekens weg.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + shell + `" /d /s /c "` + command + `"`, CreationFlags: createNoWindow}
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = ShellEnv()
	cmd.WaitDelay = 10 * time.Second

	return exitCode(cmd.Run())
}

// shellPath is cmd.exe, zoals ComSpec het noemt.
func shellPath() string {
	if comspec := os.Getenv("ComSpec"); comspec != "" {
		return comspec
	}

	return `C:\Windows\System32\cmd.exe`
}
