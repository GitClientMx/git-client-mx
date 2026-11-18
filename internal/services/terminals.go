package services

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"time"
)

// EventTerminalOutput meldt nieuwe uitvoer van een terminal in de app; de data is een
// TerminalOutput.
const EventTerminalOutput = "terminal:output"

// EventTerminalExited meldt dat het programma in een terminal in de app stopte; de data is een
// TerminalExit. Het komt na de laatste uitvoer.
const EventTerminalExited = "terminal:exited"

// De maat van een nieuwe terminal, tot de frontend hem past in het paneel (Resize).
const (
	defaultTerminalCols = 120
	defaultTerminalRows = 30
)

// maxBacklog is hoeveel van de laatste uitvoer een terminal onthoudt, voor een frontend die later
// aanhaakt, zoals na herladen.
const maxBacklog = 256 << 10

// Terminal is een Claude Code die in de app draait, in het terminalpaneel onderin het venster.
type Terminal struct {
	ID string `json:"id"`
	// Title is de naam van de worktree.
	Title string `json:"title"`
	// Path is de map waarin Claude Code draait.
	Path    string `json:"path"`
	Running bool   `json:"running"`
	// ExitCode is de exitcode van Claude Code, als Running onwaar is; -1 als die onbekend is.
	ExitCode int `json:"exitCode"`
}

// TerminalOutput is wat het programma in een terminal schreef.
type TerminalOutput struct {
	ID string `json:"id"`
	// Data is tekst met VT-escapecodes, voor xterm.js. In JSON is het base64: een stuk kan midden
	// in een UTF-8-teken ophouden.
	Data []byte `json:"data"`
}

// TerminalExit meldt dat het programma in een terminal stopte.
type TerminalExit struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exitCode"`
}

// PTY is een programma in een pseudoconsole; in de desktop-app is dat desktop.PseudoConsole.
type PTY interface {
	// Read leest de uitvoer; na Close de rest, en dan io.EOF.
	io.Reader
	// Write geeft invoer aan het programma, alsof de gebruiker het typte.
	io.Writer
	PID() int
	Started() time.Time
	Resize(cols, rows int) error
	// Wait keert terug als het programma stopt, met zijn exitcode.
	Wait() int
	// Kill stopt het programma en alles wat het startte.
	Kill() error
	// Close sluit de pseudoconsole; Read geeft daarna de laatste uitvoer en io.EOF.
	Close()
}

// PTYStarter start Claude Code in dir, in een pseudoconsole van cols bij rows, met task als eerste
// prompt (leeg: zonder). De opdracht gaat als los argument naar Claude Code, nooit via een shell.
type PTYStarter func(dir, task string, cols, rows int) (PTY, error)

// TerminalService houdt de terminals in de app bij: elk een Claude Code in een pseudoconsole.
// De uitvoer gaat als EventTerminalOutput naar de frontend, die hem met xterm.js toont; wat de
// gebruiker daar typt, komt via Write terug. Een terminal start via
// WorktreeService.StartAgentInApp, die de worktree locked zolang Claude Code loopt.
//
// Stopt de app, dan stopt ook Claude Code: zijn console hoort bij de app (zie
// desktop.PseudoConsole).
type TerminalService struct {
	start    PTYStarter
	notifier Notifier

	mu        sync.Mutex
	terminals []*terminal
	next      int
}

type terminal struct {
	info    Terminal
	pty     PTY
	backlog []byte
	// exited gaat dicht als het programma stopte en zijn laatste uitvoer verstuurd is.
	exited chan struct{}
}

// NewTerminalService maakt een TerminalService. start is nil waar de app geen pseudoconsole kan
// maken, zoals in de servermodus.
func NewTerminalService(start PTYStarter, notifier Notifier) *TerminalService {
	return &TerminalService{start: start, notifier: notifier}
}

// List geeft de terminals, in de volgorde waarin ze begonnen; ook die waarin Claude Code stopte,
// tot de gebruiker ze sluit.
func (s *TerminalService) List() []Terminal {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := make([]Terminal, 0, len(s.terminals))
	for _, t := range s.terminals {
		list = append(list, t.info)
	}

	return list
}

// Backlog geeft de laatste uitvoer van de terminal id, voor een frontend die hem opnieuw opbouwt.
func (s *TerminalService) Backlog(id string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.find(id)
	if t == nil {
		return nil, &Error{Code: CodeNotFound, Detail: id}
	}

	return bytes.Clone(t.backlog[max(0, len(t.backlog)-maxBacklog):]), nil
}

// Write geeft data aan Claude Code in de terminal id, zoals de gebruiker het typte. Is Claude
// Code al gestopt, dan gaat het nergens heen.
func (s *TerminalService) Write(id, data string) error {
	t, err := s.running(id)
	if t == nil || err != nil {
		return err
	}
	if _, err := t.pty.Write([]byte(data)); err != nil && s.isRunning(t) {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// Resize geeft de terminal id een nieuwe maat, als het paneel groter of kleiner wordt.
func (s *TerminalService) Resize(id string, cols, rows int) error {
	t, err := s.running(id)
	if t == nil || err != nil {
		return err
	}
	if err := t.pty.Resize(cols, rows); err != nil && s.isRunning(t) {
		return &Error{Code: CodeInvalidArgument, Detail: err.Error()}
	}

	return nil
}

// Close haalt de terminal id weg. Loopt Claude Code er nog, dan stopt die, met alles wat hij
// startte; de lock op de worktree gaat er dan af.
func (s *TerminalService) Close(id string) error {
	s.mu.Lock()
	t := s.find(id)
	if t == nil {
		s.mu.Unlock()

		return &Error{Code: CodeNotFound, Detail: id}
	}
	s.terminals = removeTerminal(s.terminals, t)
	running := t.info.Running
	s.mu.Unlock()

	if running {
		// Stopt Claude Code toch al, dan maakt de fout niet uit: hij stopt.
		_ = t.pty.Kill() //nolint:errcheck // Zie hierboven.
	}

	return nil
}

// startClaude start Claude Code in dir, in een nieuwe terminal met title als naam, met task als
// eerste prompt (leeg: zonder). Het LaunchedAgent is voor de lock op de worktree: zijn Wait keert
// terug als Claude Code stopt.
func (s *TerminalService) startClaude(dir, title, task string) (Terminal, LaunchedAgent, error) {
	if s.start == nil {
		return Terminal{}, LaunchedAgent{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	pty, err := s.start(dir, task, defaultTerminalCols, defaultTerminalRows)
	if err != nil {
		return Terminal{}, LaunchedAgent{}, err
	}

	s.mu.Lock()
	s.next++
	t := &terminal{
		info:   Terminal{ID: fmt.Sprintf("terminal-%d", s.next), Title: title, Path: dir, Running: true},
		pty:    pty,
		exited: make(chan struct{}),
	}
	s.terminals = append(s.terminals, t)
	info := t.info
	s.mu.Unlock()

	pumped := make(chan struct{})
	go s.pump(t, pumped)
	go s.wait(t, pumped)

	agent := LaunchedAgent{PID: pty.PID(), Started: pty.Started(), Wait: func() { <-t.exited }}

	return info, agent, nil
}

// pump stuurt de uitvoer van t naar de frontend, tot die op is (io.EOF na Close).
func (s *TerminalService) pump(t *terminal, done chan<- struct{}) {
	defer close(done)

	buf := make([]byte, 32<<10)
	for {
		n, err := t.pty.Read(buf)
		if n > 0 {
			chunk := bytes.Clone(buf[:n])
			s.mu.Lock()
			t.remember(chunk)
			s.mu.Unlock()
			s.notifier.Emit(EventTerminalOutput, TerminalOutput{ID: t.info.ID, Data: chunk})
		}
		if err != nil {
			return
		}
	}
}

// wait wacht tot Claude Code in t stopt, sluit dan de pseudoconsole en meldt het, na de laatste
// uitvoer.
func (s *TerminalService) wait(t *terminal, pumped <-chan struct{}) {
	code := t.pty.Wait()
	t.pty.Close()
	<-pumped

	s.mu.Lock()
	t.info.Running = false
	t.info.ExitCode = code
	s.mu.Unlock()

	s.notifier.Emit(EventTerminalExited, TerminalExit{ID: t.info.ID, ExitCode: code})
	close(t.exited)
}

// running zoekt de terminal id; nil zonder fout als Claude Code daarin al stopte.
func (s *TerminalService) running(id string) (*terminal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.find(id)
	if t == nil {
		return nil, &Error{Code: CodeNotFound, Detail: id}
	}
	if !t.info.Running {
		return nil, nil
	}

	return t, nil
}

// isRunning zegt of Claude Code in t nog loopt. Een fout bij schrijven of een nieuwe maat telt
// niet als hij intussen stopte.
func (s *TerminalService) isRunning(t *terminal) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return t.info.Running
}

func (s *TerminalService) find(id string) *terminal {
	for _, t := range s.terminals {
		if t.info.ID == id {
			return t
		}
	}

	return nil
}

// remember bewaart chunk in de backlog. Die mag tot twee keer maxBacklog groeien voor hij
// inkort: zo kopieert hij niet bij elk stuk.
func (t *terminal) remember(chunk []byte) {
	t.backlog = append(t.backlog, chunk...)
	if len(t.backlog) > 2*maxBacklog {
		t.backlog = append([]byte(nil), t.backlog[len(t.backlog)-maxBacklog:]...)
	}
}

func removeTerminal(list []*terminal, t *terminal) []*terminal {
	result := list[:0:0]
	for _, other := range list {
		if other != t {
			result = append(result, other)
		}
	}

	return result
}
