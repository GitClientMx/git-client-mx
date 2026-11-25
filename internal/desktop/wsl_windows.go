package desktop

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// RunWSL start wsl.exe met args, zonder consolevenster, met stdout en stderr naar out: het
// testcommando van de merge-wachtrij in WSL (services.WSLRunner). Met WSL_UTF8=1 schrijft wsl.exe
// zijn eigen meldingen in UTF-8 in plaats van UTF-16.
//
// Afbreken gaat via stdin. Alleen wsl.exe stoppen laat de Linux-processen doorlopen, ook in een
// Job object: die horen bij de WSL-dienst, niet bij wsl.exe. Daarom krijgt wsl.exe een pijp als
// stdin die open blijft zolang het commando loopt; afbreken sluit hem, en het script in WSL
// (services.wslScript) stopt dan alles wat het commando startte. Stopt wsl.exe daarna niet binnen
// WaitDelay, dan stopt het Job object hem. Stopt de app zelf, dan gaat de pijp ook dicht.
//
// Een fout is er alleen als wsl.exe niet kon starten of afgebroken werd; anders is de exitcode
// die van wsl.exe: die van het programma in WSL, of een eigen code van wsl.exe (zoals 0xffffffff)
// als het daar niet kwam.
func RunWSL(ctx context.Context, args []string, out io.Writer) (int, error) {
	return runWSL(ctx, wslExecutable(), args, out)
}

// runWSL is RunWSL met program in plaats van wsl.exe, voor de tests.
func runWSL(ctx context.Context, program string, args []string, out io.Writer) (int, error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return -1, err
	}
	defer windows.CloseHandle(job) //nolint:errcheck // Sluiten stopt wat er nog in zit.

	stdin, keep, err := os.Pipe()
	if err != nil {
		return -1, err
	}
	defer keep.Close() //nolint:errcheck // Afbreken sloot hem misschien al.

	cmd := exec.CommandContext(ctx, program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	cmd.Stdin = stdin
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Cancel = keep.Close
	cmd.WaitDelay = 10 * time.Second

	err = cmd.Start()
	// wsl.exe heeft zijn eigen kopie van de leeskant.
	_ = stdin.Close() //nolint:errcheck // Alleen nodig voor de start.
	if err != nil {
		return -1, err
	}
	if process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
		_ = windows.AssignProcessToJobObject(job, process) //nolint:errcheck // Zonder Job object stopt WaitDelay wsl.exe ook.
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

// wslExecutable is wsl.exe in de systeemmap van Windows: niet via PATH, zodat geen ander programma
// met die naam voor gaat.
func wslExecutable() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}

	return filepath.Join(root, "System32", "wsl.exe")
}
