package desktop

import (
	"math"
	"os"
	"time"
	"unsafe"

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
// dir komt van git (een worktree). task is de eerste prompt van Claude Code (leeg: zonder); die
// gaat als los argument mee, nooit via een shell (zie resolveClaude). model is de alias voor
// `--model` (leeg: de standaard van Claude Code).
func OpenTerminal(dir, task, model string) (Claude, error) {
	claude, args, err := claudeCommand(task, modelOptions(model)...)
	if err != nil {
		return Claude{}, err
	}

	process, err := startConsole(dir, false, claude, args...)
	if err != nil {
		return Claude{}, err
	}

	started, _ := processStart(process.Pid) //nolint:errcheck // Zonder starttijd (nul) zet de app geen lock.

	return Claude{
		PID:     process.Pid,
		Started: started,
		Wait: func() {
			_, _ = process.Wait() //nolint:errcheck // Hoe Claude Code stopt, maakt niet uit: hij is gestopt.
		},
	}, nil
}

// startConsole start path met args in dir, in een nieuwe console, met die console als stdin,
// stdout en stderr.
//
// Niet via exec.Cmd: dat geeft een kind altijd eigen stdin, stdout en stderr mee
// (STARTF_USESTDHANDLES), en zonder Stdin of Stdout is dat het nulapparaat (NUL). Het kind krijgt
// dan wel een consolevenster, maar leest en schrijft daar niet in. Claude Code ziet zo geen
// terminal en stopt meteen; het venster flitst alleen even op. Zonder die vlag krijgt het kind de
// console die Windows voor hem maakt, zoals bij een dubbelklik in de Verkenner.
//
// hidden verbergt de console: voor de test, die geen vensters op het scherm hoort te zetten.
func startConsole(dir string, hidden bool, path string, args ...string) (*os.Process, error) {
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	commandLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if err != nil {
		return nil, err
	}
	workDir, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}

	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	if hidden {
		startup.Flags = windows.STARTF_USESHOWWINDOW
		startup.ShowWindow = windows.SW_HIDE
	}

	// Geen handles erven (false) en geen eigen omgeving (nil): het kind krijgt die van de app.
	var info windows.ProcessInformation
	err = windows.CreateProcess(app, commandLine, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, workDir, &startup, &info)
	if err != nil {
		return nil, &os.PathError{Op: "start", Path: path, Err: err}
	}
	defer windows.CloseHandle(info.Thread)  //nolint:errcheck // Niet nodig: alleen het proces telt.
	defer windows.CloseHandle(info.Process) //nolint:errcheck // os.Process opent een eigen handle.

	// os.Process wacht op het proces en ruimt zijn handle zelf op. Zolang info.Process nog open is,
	// gaat het pid niet naar een ander proces, ook niet als Claude Code al gestopt is.
	return os.FindProcess(int(info.ProcessId))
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
