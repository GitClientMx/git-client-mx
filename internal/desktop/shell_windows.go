package desktop

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// RunShell draait command met cmd.exe in dir, zonder consolevenster, met env als omgeving en
// stdout en stderr naar out: het testcommando van de merge-wachtrij (services.CommandRunner).
//
// Alles draait in een Job object. Afbreken via ctx stopt dan ook wat cmd.exe startte, zoals go
// test of node; met alleen cmd.exe gestopt zouden die doorlopen en de werkmap vasthouden. Wat na
// afloop nog draait, zoals een vergeten testserver, stopt als RunShell terugkeert.
//
// Een fout is er alleen als het commando niet kon starten of afgebroken werd; anders zegt de
// exitcode het.
func RunShell(ctx context.Context, dir, command string, env []string, out io.Writer) (int, error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return -1, err
	}
	defer windows.CloseHandle(job) //nolint:errcheck // Sluiten stopt wat er nog in zit.

	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = `C:\Windows\System32\cmd.exe`
	}

	cmd := exec.CommandContext(ctx, shell)
	// Zoals de gebruiker het typte: /s haalt alleen de buitenste aanhalingstekens weg.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + shell + `" /d /s /c "` + command + `"`, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Cancel = func() error {
		return os.NewSyscallError("TerminateJobObject", windows.TerminateJobObject(job, 1))
	}
	cmd.WaitDelay = 10 * time.Second

	if err := cmd.Start(); err != nil {
		return -1, err
	}
	// Direct na de start in het Job object: cmd.exe start zijn eerste programma pas als hij de
	// opdracht gelezen heeft.
	if process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
		_ = windows.AssignProcessToJobObject(job, process) //nolint:errcheck // Zonder Job object stopt afbreken alleen cmd.exe.
		_ = windows.CloseHandle(process)                   //nolint:errcheck // Alleen nodig voor het Job object.
	}

	err = cmd.Wait()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case ctx.Err() != nil:
		return -1, ctx.Err()
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return exit.ExitCode(), nil
	default:
		return -1, err
	}
}
