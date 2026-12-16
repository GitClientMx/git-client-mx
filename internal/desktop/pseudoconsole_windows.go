package desktop

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PseudoConsole is een programma in een pseudoconsole (ConPTY): Windows geeft het een console
// zonder venster, en de app leest wat erin verschijnt en schrijft wat de gebruiker typt. De
// uitvoer is tekst met VT-escapecodes, voor een terminal in de frontend (xterm.js).
//
// Het programma zit in een Job object: stopt de app, of sluit hij de pseudoconsole, dan stopt ook
// alles wat het programma zelf startte, zoals de shells en MCP-servers van Claude Code.
type PseudoConsole struct {
	pid     int
	started time.Time

	console windows.Handle // HPCON
	job     windows.Handle // 0 als het Job object niet lukte
	process windows.Handle

	input  *os.File // wat het programma leest
	output *os.File // wat het programma schrijft

	closeOnce  sync.Once
	outputOnce sync.Once
}

// StartClaudeInPseudoConsole start Claude Code in dir, in een pseudoconsole van cols bij rows,
// met task als eerste prompt (leeg: zonder). Is Claude Code niet te vinden, dan wikkelt de fout
// exec.ErrNotFound in. Net als bij OpenTerminal gaat de opdracht als los argument mee, nooit via
// een shell.
//
// model is de alias voor `claude --model` (leeg: de standaard van Claude Code). settings is een
// instellingenbestand voor `claude --settings` (leeg: zonder), voor de hooks waarmee de app weet
// wat Claude Code doet.
func StartClaudeInPseudoConsole(dir, task, model, settings string, cols, rows int) (*PseudoConsole, error) {
	options := modelOptions(model)
	if settings != "" {
		options = append(options, "--settings", settings)
	}

	claude, args, err := claudeCommand(task, options...)
	if err != nil {
		return nil, err
	}

	return startPseudoConsole(dir, cols, rows, claude, args...)
}

// StartCommandInPseudoConsole draait command met cmd.exe in dir, in een pseudoconsole. De
// commandoregel gaat zoals getypt, zoals bij RunShell: cmd.exe kent het ontsnappen van
// ComposeCommandLine niet. env zijn variabelen ("NAAM=waarde") boven op de omgeving van de app.
func StartCommandInPseudoConsole(dir, command string, env []string, cols, rows int) (*PseudoConsole, error) {
	if isUNC(dir) {
		if command != "" {
			return nil, errors.New("cmd.exe cannot run a command in a network folder; map the folder to a drive letter first")
		}
		shell := interactiveShell(dir)
		path, err := exec.LookPath(shell)
		if err != nil {
			return nil, err
		}

		return startPseudoConsoleLine(dir, cols, rows, env, path, windows.ComposeCommandLine([]string{path}))
	}

	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = `C:\Windows\System32\cmd.exe`
	}

	// Zonder commando: cmd.exe interactief, die open blijft voor wat de gebruiker typt.
	if command == "" {
		return startPseudoConsoleLine(dir, cols, rows, env, shell, `"`+shell+`" /d`)
	}

	return startPseudoConsoleLine(dir, cols, rows, env, shell, `"`+shell+`" /d /s /c "`+command+`"`)
}

// startPseudoConsole start path met args in dir, in een nieuwe pseudoconsole.
func startPseudoConsole(dir string, cols, rows int, path string, args ...string) (*PseudoConsole, error) {
	return startPseudoConsoleLine(dir, cols, rows, nil, path, windows.ComposeCommandLine(append([]string{path}, args...)))
}

// startPseudoConsoleLine start path met de commandoregel line in dir, in een nieuwe pseudoconsole.
func startPseudoConsoleLine(dir string, cols, rows int, env []string, path, line string) (_ *PseudoConsole, err error) {
	size, err := consoleSize(cols, rows)
	if err != nil {
		return nil, err
	}

	// Twee pipes: de app schrijft in inWrite en de console leest inRead; de console schrijft in
	// outWrite en de app leest outRead.
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, os.NewSyscallError("CreatePipe", err)
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		closeHandles(inRead, inWrite)

		return nil, os.NewSyscallError("CreatePipe", err)
	}

	var console windows.Handle
	err = windows.CreatePseudoConsole(size, inRead, outWrite, 0, &console)
	// De console heeft zijn eigen kopie van inRead en outWrite; die van de app zijn niet meer nodig.
	closeHandles(inRead, outWrite)
	if err != nil {
		closeHandles(inWrite, outRead)

		return nil, os.NewSyscallError("CreatePseudoConsole", err)
	}

	p := &PseudoConsole{
		console: console,
		input:   os.NewFile(uintptr(inWrite), "pseudoconsole-input"),
		output:  os.NewFile(uintptr(outRead), "pseudoconsole-output"),
	}
	defer func() {
		if err != nil {
			// Eerst de uitvoer: dan wacht ClosePseudoConsole niet op een lezer die er niet is.
			p.closeOutput()
			p.Close()
		}
	}()

	if err := p.startProcess(dir, env, path, line); err != nil {
		return nil, err
	}

	return p, nil
}

// startProcess start het programma in de pseudoconsole en in een Job object.
func (p *PseudoConsole) startProcess(dir string, env []string, path, line string) error {
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	commandLine, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	workDir, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}

	block, err := environmentBlock(env)
	if err != nil {
		return err
	}

	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return os.NewSyscallError("InitializeProcThreadAttributeList", err)
	}
	defer attributes.Delete()

	// De waarde van dit attribuut is de HPCON zelf, geen pointer ernaar. De HPCON komt van Windows
	// en niet uit het geheugen van Go; zo gaat hij door Update zonder uintptr-naar-pointer-conversie.
	console := *(*unsafe.Pointer)(unsafe.Pointer(&p.console))
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, console, unsafe.Sizeof(p.console)); err != nil {
		return os.NewSyscallError("UpdateProcThreadAttribute", err)
	}

	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	// Uitdrukkelijk geen handles. Anders erft het programma de stdin, stdout en stderr van de app
	// als die omgeleid zijn, zoals onder go test, en schrijft het daarheen in plaats van naar de
	// pseudoconsole. Zonder geldige handles krijgt het die van de pseudoconsole.
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput = windows.InvalidHandle
	startup.StdOutput = windows.InvalidHandle
	startup.StdErr = windows.InvalidHandle

	// Eerst stilgezet (CREATE_SUSPENDED): pas in het Job object mag het programma iets starten.
	var info windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED)
	if block != nil {
		flags |= windows.CREATE_UNICODE_ENVIRONMENT
	}
	err = windows.CreateProcess(app, commandLine, nil, nil, false, flags, block, workDir, &startup.StartupInfo, &info)
	if err != nil {
		return &os.PathError{Op: "start", Path: path, Err: err}
	}
	defer windows.CloseHandle(info.Thread) //nolint:errcheck // Alleen nodig om het programma te laten lopen.

	p.process = info.Process
	p.pid = int(info.ProcessId)
	p.started, _ = creationTime(info.Process) //nolint:errcheck // Zonder starttijd (nul) zet de app geen lock.
	p.job = killOnCloseJob(info.Process)

	if _, err := windows.ResumeThread(info.Thread); err != nil {
		_ = windows.TerminateProcess(info.Process, 1) //nolint:errcheck // Het start toch niet.

		return os.NewSyscallError("ResumeThread", err)
	}

	return nil
}

// environmentBlock is de omgeving van de app met extra erbij, in de vorm die CreateProcess vraagt.
// Zonder extra is hij nil: dan erft het programma de omgeving gewoon.
func environmentBlock(extra []string) (*uint16, error) {
	if len(extra) == 0 {
		return nil, nil
	}
	var block []uint16
	// Environ van os/exec haalt dubbele namen weg, ongeacht hoofdletters, en houdt de laatste.
	for _, variable := range (&exec.Cmd{Env: append(os.Environ(), extra...)}).Environ() {
		encoded, err := windows.UTF16FromString(variable)
		if err != nil {
			return nil, err
		}
		block = append(block, encoded...)
	}
	block = append(block, 0)

	return &block[0], nil
}

// killOnCloseJob zet process in een Job object dat alles stopt zodra de laatste handle erop
// sluit: bij Close, of als de app stopt. Lukt dat niet, dan is het 0, en stopt Kill alleen het
// programma zelf.
func killOnCloseJob(process windows.Handle) windows.Handle {
	job, err := newKillOnCloseJob()
	if err != nil {
		return 0
	}
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		_ = windows.CloseHandle(job) //nolint:errcheck // Dan zonder Job object.

		return 0
	}

	return job
}

// newKillOnCloseJob maakt een leeg Job object dat alles erin stopt zodra de laatste handle erop
// sluit.
func newKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, os.NewSyscallError("CreateJobObject", err)
	}

	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		_ = windows.CloseHandle(job) //nolint:errcheck // Het Job object is onbruikbaar.

		return 0, os.NewSyscallError("SetInformationJobObject", err)
	}

	return job, nil
}

// PID is het proces-id van het programma.
func (p *PseudoConsole) PID() int {
	return p.pid
}

// Started is wanneer het programma begon, zoals Running het vergelijkt; nul als dat niet lukte.
func (p *PseudoConsole) Started() time.Time {
	return p.started
}

// Read leest wat het programma schreef. Na Close komt nog wat er al in de console stond, en dan
// io.EOF; de uitvoer is dan ook gesloten.
func (p *PseudoConsole) Read(b []byte) (int, error) {
	n, err := p.output.Read(b)
	if err != nil {
		p.closeOutput()
	}

	return n, err
}

// Write geeft b aan het programma, alsof de gebruiker het typte.
func (p *PseudoConsole) Write(b []byte) (int, error) {
	return p.input.Write(b)
}

// Resize geeft de console een nieuwe maat, als de terminal in de frontend groter of kleiner wordt.
func (p *PseudoConsole) Resize(cols, rows int) error {
	size, err := consoleSize(cols, rows)
	if err != nil {
		return err
	}

	return os.NewSyscallError("ResizePseudoConsole", windows.ResizePseudoConsole(p.console, size))
}

// Wait keert terug als het programma stopt, met zijn exitcode; -1 als die niet te lezen was.
func (p *PseudoConsole) Wait() int {
	if _, err := windows.WaitForSingleObject(p.process, windows.INFINITE); err != nil {
		return -1
	}
	var code uint32
	if err := windows.GetExitCodeProcess(p.process, &code); err != nil {
		return -1
	}

	return int(code)
}

// Kill stopt het programma, en met een Job object ook alles wat het startte.
func (p *PseudoConsole) Kill() error {
	if p.job != 0 {
		return os.NewSyscallError("TerminateJobObject", windows.TerminateJobObject(p.job, 1))
	}

	return os.NewSyscallError("TerminateProcess", windows.TerminateProcess(p.process, 1))
}

// Close sluit de pseudoconsole: wat er nog loopt, stopt. Read geeft daarna nog de laatste uitvoer
// en dan io.EOF. Close mag vaker; alleen de eerste keer telt.
func (p *PseudoConsole) Close() {
	p.closeOnce.Do(func() {
		// Eerst het Job object: dat stopt wat het programma achterliet.
		if p.job != 0 {
			_ = windows.CloseHandle(p.job) //nolint:errcheck // Sluiten is het enige wat hier kan.
		}
		// ClosePseudoConsole wacht tot de laatste uitvoer gelezen is; Read hoort dus door te lopen.
		windows.ClosePseudoConsole(p.console)
		_ = p.input.Close() //nolint:errcheck // Niemand schrijft meer.
		if p.process != 0 {
			_ = windows.CloseHandle(p.process) //nolint:errcheck // Wait is al terug, of komt niet meer.
		}
	})
}

func (p *PseudoConsole) closeOutput() {
	p.outputOnce.Do(func() {
		_ = p.output.Close() //nolint:errcheck // Alleen gelezen.
	})
}

// consoleSize zet kolommen en rijen om naar een Coord; een console is minstens 1 bij 1.
func consoleSize(cols, rows int) (windows.Coord, error) {
	if cols < 1 || rows < 1 || cols > maxConsoleSide || rows > maxConsoleSide {
		return windows.Coord{}, errors.New("console size out of range")
	}

	return windows.Coord{X: int16(cols), Y: int16(rows)}, nil
}

// maxConsoleSide is de grootste breedte of hoogte die de app een console geeft. Een Coord kan tot
// 32767, maar meer dan dit past op geen scherm.
const maxConsoleSide = 2000

func closeHandles(handles ...windows.Handle) {
	for _, handle := range handles {
		_ = windows.CloseHandle(handle) //nolint:errcheck // Opruimen na een fout.
	}
}
