package desktop

import (
	"context"
	"math"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// OpenTerminal start Claude Code in dir, in een eigen console. Windows 11 toont die in de
// standaardterminal: Windows Terminal, tenzij de gebruiker anders koos. Is Claude Code niet te
// vinden, dan wikkelt de fout exec.ErrNotFound in.
//
// Niet via wt.exe: dan is Claude Code een kind van Windows Terminal, en weet de app niet wanneer
// hij stopt. Nu is het een kind van de app, en keert Wait terug zodra de gebruiker de terminal
// sluit. De app wacht er niet op om af te sluiten: Claude Code leeft verder als de app dichtgaat.
//
// dir komt van git (een worktree) en Claude Code krijgt geen argumenten mee: er gaat niets van
// de gebruiker of een agent op de commandoregel.
func OpenTerminal(dir string) (Claude, error) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return Claude{}, err
	}

	// Niet de context van de aanroep: als die afloopt, zou exec Claude Code stoppen. Die hoort te
	// blijven tot de gebruiker hem zelf sluit.
	cmd := exec.CommandContext(context.Background(), claude)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	if err := cmd.Start(); err != nil {
		return Claude{}, err
	}

	started, _ := processStart(cmd.Process.Pid) //nolint:errcheck // Zonder starttijd (nul) zet de app geen lock.

	return Claude{
		PID:     cmd.Process.Pid,
		Started: started,
		Wait: func() {
			_ = cmd.Wait() //nolint:errcheck // Hoe Claude Code stopt, maakt niet uit: hij is gestopt.
		},
	}, nil
}

// Running zegt of het proces pid nog loopt en op started begon: dan is het nog dezelfde Claude
// Code als die OpenTerminal startte, en niet een ander proces dat het pid later kreeg.
func Running(pid int, started time.Time) bool {
	if pid <= 0 || pid > math.MaxUint32 {
		return false
	}

	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// Weg, of van een andere gebruiker: in beide gevallen niet de Claude Code van de app.
		return false
	}
	defer windows.CloseHandle(process) //nolint:errcheck // Alleen gelezen.

	if event, err := windows.WaitForSingleObject(process, 0); err != nil || event != uint32(windows.WAIT_TIMEOUT) {
		return false
	}

	created, err := creationTime(process)

	return err == nil && created.Equal(started)
}

// processStart is de starttijd van het proces pid.
func processStart(pid int) (time.Time, error) {
	if pid <= 0 || pid > math.MaxUint32 {
		return time.Time{}, windows.ERROR_INVALID_PARAMETER
	}

	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return time.Time{}, err
	}
	defer windows.CloseHandle(process) //nolint:errcheck // Alleen gelezen.

	return creationTime(process)
}

func creationTime(process windows.Handle) (time.Time, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, err
	}

	return time.Unix(0, created.Nanoseconds()).UTC(), nil
}
