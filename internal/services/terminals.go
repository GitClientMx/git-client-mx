package services

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/events"
)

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
	// Prompt is wat Claude Code doet volgens zijn hooks (zie AgentHooks): werkt, wacht op een
	// opdracht, of wacht op de gebruiker. Leeg als de hooks het niet melden.
	Prompt PromptState `json:"prompt"`
	// Command is het setup- of startcommando dat er draait in plaats van Claude Code; leeg bij
	// Claude Code. URL is het adres dat bij een startcommando hoort.
	Command string `json:"command"`
	URL     string `json:"url"`
	// Shell is een gewone shell zonder Claude Code of commando, geopend met de knop in de
	// werkbalk: nergens aan gebonden, en zonder lock op een worktree.
	Shell bool `json:"shell"`
}

// TerminalPrompt meldt de nieuwe stand van een terminal.
type TerminalPrompt struct {
	ID     string      `json:"id"`
	Prompt PromptState `json:"prompt"`
}

// TerminalOutput is de data van events.NameTerminalOutput; het type staat bij de events.
type TerminalOutput = events.TerminalOutput

// TerminalExit is de data van events.NameTerminalExited; het type staat bij de events.
type TerminalExit = events.TerminalExit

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

// PTYStarter start een terminal-agent (start.CLI, zie agentcli) in dir, in een pseudoconsole van cols bij rows, met
// start.Task als eerste prompt (leeg: zonder). De opdracht gaat als los argument naar de agent, nooit via een shell.
// start.Model is een model van die agent (leeg: zijn standaard). start.Settings is het bestand met de hooks (zie
// AgentHooks); leeg zonder.
type PTYStarter func(dir string, start agentcli.Start, cols, rows int) (PTY, error)

// CommandStarter start command via de shell in dir, in een pseudoconsole van cols bij rows. env zijn
// variabelen ("NAAM=waarde") boven op de omgeving van de app.
type CommandStarter func(dir, command string, env []string, cols, rows int) (PTY, error)

// EnableCommandTerminals laat terminals ook commando's draaien (zie WorktreeService.Try). Een
// functie en geen methode: zo is het geen binding voor de frontend.
func EnableCommandTerminals(terminals *TerminalService, start CommandStarter) {
	terminals.mu.Lock()
	defer terminals.mu.Unlock()

	terminals.command = start
}

// TerminalService houdt de terminals in de app bij: elk een Claude Code in een pseudoconsole.
// De uitvoer gaat als events.NameTerminalOutput naar de frontend, die hem met xterm.js toont; wat de
// gebruiker daar typt, komt via Write terug. Een terminal start via
// WorktreeService.StartAgentInApp, die de worktree locked zolang Claude Code loopt.
//
// Stopt de app, dan stopt ook Claude Code: zijn console hoort bij de app (zie
// desktop.PseudoConsole).
type TerminalService struct {
	start    PTYStarter
	command  CommandStarter
	notifier Notifier
	// echoTimeout: zie defaultEchoTimeout.
	echoTimeout time.Duration
	// interruptGrace: zie defaultInterruptGrace.
	interruptGrace time.Duration
	// hooks laat Claude Code melden wat hij doet; nil zonder (dan blijft het bij de echo).
	hooks *AgentHooks

	mu        sync.Mutex
	terminals []*terminal
	next      int
	// promptObservers: zie onPrompt.
	promptObservers listeners[func(terminal Terminal, state PromptState)]
	// submitObservers: zie onSubmit.
	submitObservers listeners[func(terminal Terminal, prompt string)]
	// toolObservers: zie onTool.
	toolObservers listeners[func(terminal Terminal, call toolCall)]
	// sessionObservers: zie onSession.
	sessionObservers listeners[func(terminal Terminal, model string)]
	// responder: zie CoordinateAgents; nil zonder.
	responder func(terminal Terminal, call hookCall) hookReply
}

type terminal struct {
	info    Terminal
	pty     PTY
	backlog []byte
	// root is de repository waaruit de Claude Code gestart is (bindRoot); leeg bij een shell of commando.
	root string
	// received is hoeveel bytes uitvoer er in totaal kwamen; de backlog is daar het eind van.
	received int64
	// cleared is received toen de gebruiker de fouten van het startcommando wiste (zie clearCommandOutput).
	cleared int64
	// browser zijn de fouten uit de pagina of het venster van het startcommando (117), sinds clearCommandOutput.
	browser []AppError
	// watched: er kijkt iemand mee met die pagina (watchBrowser); watchProblem is waarom dat stopte of niet lukte.
	watched      bool
	watchProblem string
	// announcing: een melding app-error:changed staat klaar (zie browserError).
	announcing bool
	// debugPort is de DevTools-poort van het venster van het startcommando ({port}, 117); pagePort die van de zichtbare
	// browser waarin de gebruiker een element aanwijst (118), 0 als die dicht is.
	debugPort, pagePort int
	// paste: het programma zette bracketed paste aan (ESC[?2004h) en niet weer uit. pasteTail is
	// het eind van het vorige stuk uitvoer, voor een escapecode die over twee stukken loopt.
	paste     bool
	pasteTail []byte
	// submitting houdt twee opdrachten tegelijk (submit) uit elkaar.
	submitting sync.Mutex
	// hooks telt de meldingen van hooks (en van submit) die de stand van de terminal zetten; een Esc
	// kijkt of er er nog een bij kwam (zie watchInterrupt).
	hooks int
	// exited gaat dicht als het programma stopte en zijn laatste uitvoer verstuurd is.
	exited chan struct{}
}

// EnableAgentHooks zet de hooks van Claude Code aan voor de terminals van terminals: elke die daarna
// start, meldt zijn stand. dir is de map voor de instellingenbestanden. Het is een functie en geen
// methode: een methode van de service zou ook een binding voor de frontend zijn, en de frontend
// hoort de stand niet te kunnen zetten. Zonder hooks is er alleen de echo van geplakte tekst om op
// te vertrouwen.
func EnableAgentHooks(terminals *TerminalService, dir string) (stop func()) {
	hooks := NewAgentHooks(dir, terminals.setPrompt)
	hooks.onSubmit = terminals.promptSubmitted
	hooks.onSession = terminals.sessionStarted
	hooks.onTool = terminals.toolUsed
	hooks.respond = terminals.hookReply

	terminals.mu.Lock()
	terminals.hooks = hooks
	terminals.mu.Unlock()

	return hooks.Close
}

// onSubmit laat fn aanroepen als Claude Code in een terminal een opdracht kreeg, met die terminal en de
// opdracht, voordat de agent eraan begint. fn mag niet lang duren: Claude Code wacht erop.
func (s *TerminalService) onSubmit(fn func(terminal Terminal, prompt string)) {
	s.submitObservers.add(fn)
}

// promptSubmitted geeft een opdracht aan wie meekijkt (zie onSubmit).
func (s *TerminalService) promptSubmitted(id, prompt string) {
	s.mu.Lock()
	t := s.find(id)
	var info Terminal
	if t != nil {
		info = t.info
	}
	observers := s.submitObservers.all()
	s.mu.Unlock()

	if t == nil || !info.Running {
		return
	}
	for _, fn := range observers {
		fn(info, prompt)
	}
}

// onTool laat fn aanroepen als een agent in een terminal een actie deed (PostToolUse), met die terminal en de actie. fn mag niet lang
// duren: de hook wacht erop.
func (s *TerminalService) onTool(fn func(terminal Terminal, call toolCall)) {
	s.toolObservers.add(fn)
}

// toolUsed meldt de observers een actie van de agent in terminal id.
func (s *TerminalService) toolUsed(id string, call toolCall) {
	s.mu.Lock()
	t := s.find(id)
	var info Terminal
	if t != nil {
		info = t.info
	}
	observers := s.toolObservers.all()
	s.mu.Unlock()

	if t == nil || !info.Running {
		return
	}
	for _, fn := range observers {
		fn(info, call)
	}
}

// onSession laat fn aanroepen als Claude Code in een terminal een sessie begon, met die terminal en het
// model (leeg als het niet gemeld werd).
func (s *TerminalService) onSession(fn func(terminal Terminal, model string)) {
	s.sessionObservers.add(fn)
}

// sessionStarted geeft het model van een nieuwe sessie aan wie meekijkt (zie onSession).
func (s *TerminalService) sessionStarted(id, model string) {
	s.mu.Lock()
	t := s.find(id)
	var info Terminal
	if t != nil {
		info = t.info
	}
	observers := s.sessionObservers.all()
	s.mu.Unlock()

	if t == nil || !info.Running {
		return
	}
	for _, fn := range observers {
		fn(info, model)
	}
}

// hookReply is wat de app terugzegt op een actie van de agent in terminal id.
func (s *TerminalService) hookReply(id string, call hookCall) hookReply {
	s.mu.Lock()
	t := s.find(id)
	var info Terminal
	if t != nil {
		info = t.info
	}
	responder := s.responder
	s.mu.Unlock()

	if responder == nil || !info.Running {
		return hookReply{}
	}

	return responder(info, call)
}

// onPrompt laat fn aanroepen als de stand van een terminal veranderde, met die terminal.
func (s *TerminalService) onPrompt(fn func(terminal Terminal, state PromptState)) {
	s.promptObservers.add(fn)
}

// setPrompt zet de stand van de terminal id, en meldt het als hij veranderde.
func (s *TerminalService) setPrompt(id string, state PromptState) {
	s.mu.Lock()
	t := s.find(id)
	if t != nil {
		t.hooks++
	}
	changed := t != nil && t.info.Running && t.info.Prompt != state
	var info Terminal
	if changed {
		t.info.Prompt = state
		info = t.info
	}
	observers := s.promptObservers.all()
	s.mu.Unlock()

	if changed {
		TerminalPromptEvent.Emit(s.notifier, TerminalPrompt{ID: id, Prompt: state})
		for _, fn := range observers {
			fn(info, state)
		}
	}
}

// NewTerminalService maakt een TerminalService. start is nil waar de app geen pseudoconsole kan
// maken, zoals in de servermodus.
func NewTerminalService(start PTYStarter, notifier Notifier) *TerminalService {
	return &TerminalService{start: start, notifier: notifierOrSilent(notifier), echoTimeout: defaultEchoTimeout, interruptGrace: defaultInterruptGrace}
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
	if data == escapeKey {
		s.watchInterrupt(t)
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

// startAgent start de agent van start (Claude Code, Mistral Vibe, …) in dir, in een nieuwe terminal met title als naam,
// met start.Task als eerste prompt (leeg: zonder) en start.Model als model (leeg: zijn standaard). Het LaunchedAgent is
// voor de lock op de worktree: zijn Wait keert terug als de agent stopt.
func (s *TerminalService) startAgent(dir, title string, start agentcli.Start) (Terminal, LaunchedAgent, error) {
	if s.start == nil {
		return Terminal{}, LaunchedAgent{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	s.mu.Lock()
	s.next++
	id := fmt.Sprintf("terminal-%d", s.next)
	hooks := s.hooks
	s.mu.Unlock()

	// Het instellingenbestand met de hooks hoort bij dit id; lukt het niet, of heeft de agent geen hooks (Mistral Vibe),
	// dan start hij zonder en blijft de echo het vangnet.
	cli, err := agentcli.Lookup(start.CLI)
	if err != nil {
		return Terminal{}, LaunchedAgent{}, invalidArgument("unknown agent: " + start.CLI)
	}
	start.CLI, start.Settings = cli.ID(), ""
	if cli.Hooks() {
		start.Settings = hooks.PrepareOrNone(id)
	}
	pty, err := s.start(dir, start, defaultTerminalCols, defaultTerminalRows)
	if err != nil {
		if hooks != nil && start.Settings != "" {
			hooks.Release(id)
		}

		return Terminal{}, LaunchedAgent{}, err
	}

	t, info := s.adopt(Terminal{ID: id, Title: title, Path: dir, Running: true}, pty)
	agent := LaunchedAgent{PID: pty.PID(), Started: pty.Started(), Wait: func() { <-t.exited }}

	return info, agent, nil
}

// adopt zet pty als terminal info in de lijst en volgt hem.
func (s *TerminalService) adopt(info Terminal, pty PTY) (*terminal, Terminal) {
	s.mu.Lock()
	t := &terminal{info: info, pty: pty, exited: make(chan struct{})}
	s.terminals = append(s.terminals, t)
	s.mu.Unlock()

	pumped := make(chan struct{})
	go s.pump(t, pumped)
	go s.wait(t, pumped)

	return t, info
}

// runsCommands zegt of hier commando's in een terminal kunnen draaien (EnableCommandTerminals).
func (s *TerminalService) runsCommands() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.command != nil
}

// startCommand draait command in dir, in een nieuwe terminal met title als naam.
func (s *TerminalService) startCommand(dir, title, command, url string, env []string) (Terminal, error) {
	s.mu.Lock()
	start := s.command
	s.next++
	id := fmt.Sprintf("terminal-%d", s.next)
	s.mu.Unlock()
	if start == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	pty, err := start(dir, command, env, defaultTerminalCols, defaultTerminalRows)
	if err != nil {
		return Terminal{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	_, info := s.adopt(Terminal{ID: id, Title: title, Path: dir, Running: true, Command: command, URL: url}, pty)

	return info, nil
}

// startShell opent in dir een gewone shell, in een nieuwe terminal met title als naam. Het is
// startCommand met een leeg commando: dan blijft de shell open voor wat de gebruiker typt.
func (s *TerminalService) startShell(dir, title string) (Terminal, error) {
	s.mu.Lock()
	start := s.command
	s.next++
	id := fmt.Sprintf("terminal-%d", s.next)
	s.mu.Unlock()
	if start == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	pty, err := start(dir, "", nil, defaultTerminalCols, defaultTerminalRows)
	if err != nil {
		return Terminal{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	_, info := s.adopt(Terminal{ID: id, Title: title, Path: dir, Running: true, Shell: true}, pty)

	return info, nil
}

// runningCommand is de lopende commandoterminal met title in dir.
func (s *TerminalService) runningCommand(dir, title string) (Terminal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.terminals {
		if t.info.Running && t.info.Command != "" && t.info.Title == title && samePath(t.info.Path, dir) {
			return t.info, true
		}
	}

	return Terminal{}, false
}

// waitForCommand wacht tot de commandoterminal met title in dir klaar is, hoogstens limit. Het zegt of er een liep; de fout
// is die van ctx. Hoe het commando afliep telt niet: dat staat in zijn terminal.
func (s *TerminalService) waitForCommand(ctx context.Context, dir, title string, limit time.Duration) (bool, error) {
	running, ok := s.runningCommand(dir, title)
	if !ok {
		return false, nil
	}
	s.mu.Lock()
	t := s.find(running.ID)
	s.mu.Unlock()
	if t == nil {
		return false, nil
	}

	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-t.exited:
	case <-timer.C:
	case <-ctx.Done():
		return true, ctx.Err()
	}

	return true, nil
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
			events.TerminalOutputEvent.Emit(s.notifier, TerminalOutput{ID: t.info.ID, Data: chunk})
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
	t.info.Prompt = PromptUnknown
	hooks := s.hooks
	s.mu.Unlock()

	if hooks != nil {
		hooks.Release(t.info.ID)
	}

	events.TerminalExitedEvent.Emit(s.notifier, TerminalExit{ID: t.info.ID, ExitCode: code})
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
// inkort: zo kopieert hij niet bij elk stuk. Het houdt ook bij of het programma bracketed paste
// aan heeft.
func (t *terminal) remember(chunk []byte) {
	t.backlog = append(t.backlog, chunk...)
	if len(t.backlog) > 2*maxBacklog {
		t.backlog = append([]byte(nil), t.backlog[len(t.backlog)-maxBacklog:]...)
	}
	t.received += int64(len(chunk))

	// De laatste van aan en uit telt. Het eind van het vorige stuk erbij, voor een code die over
	// de grens loopt; een code in dat eind telde toen al, en geeft dus hetzelfde.
	scan := make([]byte, 0, len(t.pasteTail)+len(chunk))
	scan = append(append(scan, t.pasteTail...), chunk...)
	on, off := bytes.LastIndex(scan, []byte(pasteModeOn)), bytes.LastIndex(scan, []byte(pasteModeOff))
	if on >= 0 || off >= 0 {
		t.paste = on > off
	}
	t.pasteTail = bytes.Clone(scan[max(0, len(scan)-len(pasteModeOn)+1):])
}

// since is de uitvoer sinds er mark bytes binnen waren, voor zover de backlog die nog heeft.
func (t *terminal) since(mark int64) []byte {
	n := min(t.received-mark, int64(len(t.backlog)))

	return t.backlog[int64(len(t.backlog))-n:]
}

// Bracketed paste: een programma dat het aanzet, krijgt geplakte tekst tussen pasteStart en
// pasteEnd, en weet zo dat een regeleinde erin geen Enter is.
const (
	pasteModeOn  = "\x1b[?2004h"
	pasteModeOff = "\x1b[?2004l"
	pasteStart   = "\x1b[200~"
	pasteEnd     = "\x1b[201~"
)

// defaultEchoTimeout is hoe lang submit wacht tot Claude Code de geplakte tekst laat zien
// (TerminalService.echoTimeout). Tests zetten hem korter.
const defaultEchoTimeout = 3 * time.Second

// submit dient text in bij de Claude Code die in de map dir in een terminal van de app draait,
// zoals de gebruiker hem zou plakken en met Enter versturen. Het geeft die terminal (zonder ID
// als er geen is) en of de tekst verstuurd is.
//
// Hoe, uitgezocht met Claude Code 2.1 in de pseudoconsole van de app (zie ONTWIKKELEN.md):
//   - Claude Code zet bracketed paste aan; zonder kan een regeleinde in text de rest als losse
//     opdrachten versturen, dus dan niet.
//   - De tekst gaat als één plak, met \r als regeleinde, zoals xterm.js plakt. Claude Code toont
//     hem dan in zijn invoer; werkt hij nog, dan komt de opdracht na zijn beurt aan de beurt.
//   - Vraagt Claude Code de gebruiker iets, zoals toestemming voor een tool, dan negeert hij de
//     plak, maar kiest een Enter wel de gemarkeerde optie: meestal Yes. Daarom gaat de Enter pas
//     als echo in de uitvoer verschijnt (zonder escapecodes en witruimte), binnen echoTimeout.
//     Zo niet, dan blijft het bij de plak, en moet de gebruiker kijken.
func (s *TerminalService) submit(dir, text, echo string) (Terminal, bool) {
	s.mu.Lock()
	var t *terminal
	for _, candidate := range s.terminals {
		if candidate.info.Running && candidate.info.Command == "" && !candidate.info.Shell && samePath(candidate.info.Path, dir) {
			t = candidate
		}
	}
	if t == nil {
		s.mu.Unlock()

		return Terminal{}, false
	}
	info, paste := t.info, t.paste
	s.mu.Unlock()

	// Wacht Claude Code op de gebruiker (volgens zijn hooks), dan leest hij de plak niet en kiest
	// een Enter de gemarkeerde optie: dan doet de app niets en blijft het bij het klembord.
	if info.Prompt == PromptAsking || !paste || !t.submitting.TryLock() {
		return info, false
	}
	defer t.submitting.Unlock()

	s.mu.Lock()
	mark := t.received
	s.mu.Unlock()

	if _, err := t.pty.Write([]byte(pasteStart + pasteText(text) + pasteEnd)); err != nil {
		return info, false
	}
	if !s.waitForEcho(t, mark, squashTerminalText(echo)) {
		return info, false
	}
	if _, err := t.pty.Write([]byte("\r")); err != nil {
		return info, false
	}
	// Claude Code gaat aan het werk; de volgende hook (Stop) zegt wanneer hij klaar is. Zonder hooks
	// weet de app het niet, en zegt hij ook nu niets.
	if info.Prompt != PromptUnknown {
		s.setPrompt(info.ID, PromptWorking)
	}

	return info, true
}

// pastedPlaceholder is hoe Claude Code een lange plak in zijn invoer toont: "[Pasted text #1 +40 lines]" in plaats van de tekst
// zelf (zonder witruimte, zoals squashTerminalText het vergelijkt). De eerste regel met het kenmerk staat dan nergens in de
// uitvoer, hoewel de plak er wel is; zonder deze uitzondering bleef een lange opdracht, zoals een testuitvoer, in de invoer staan
// tot de gebruiker Enter drukte.
const pastedPlaceholder = "[Pastedtext#"

// waitForEcho wacht tot want, of de plaats van een lange plak (pastedPlaceholder), in de uitvoer van t sinds mark staat, of tot
// echoTimeout voorbij is.
func (s *TerminalService) waitForEcho(t *terminal, mark int64, want string) bool {
	deadline := time.Now().Add(s.echoTimeout)
	for {
		s.mu.Lock()
		output := string(t.since(mark))
		running := t.info.Running
		s.mu.Unlock()

		if squashed := squashTerminalText(output); want != "" && (strings.Contains(squashed, want) || strings.Contains(squashed, pastedPlaceholder)) {
			return true
		}
		if !running || time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// pasteText maakt text klaar om te plakken: alleen tekst, regeleinden als \r (zoals een terminal
// plakt) en geen escapecodes of stuurtekens, zodat niets in text de plak kan beëindigen.
func pasteText(text string) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\r\n", "\n")

	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r':
			return '\r'
		case r == '\t':
			return r
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, text)
}

// squashTerminalText is text zonder escapecodes en zonder witruimte: zo vergelijkt submit wat
// Claude Code toont, ongeacht hoe de terminal het over regels en cellen verdeelt.
func squashTerminalText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return -1
		}

		return r
	}, terminalCodes.ReplaceAllString(strings.ToValidUTF8(text, ""), ""))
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

const (
	// escapeKey is wat de terminal stuurt voor één druk op Esc.
	escapeKey = "\x1b"
	// defaultInterruptGrace is hoe lang de app na een Esc op een hook wacht voor hij aanneemt dat
	// Claude Code onderbroken is.
	defaultInterruptGrace = 1500 * time.Millisecond
)

// watchInterrupt let op een Esc in een terminal waar Claude Code werkt. Een onderbreking met Esc
// geeft geen hook (Stop komt niet): de stand bleef op werkt staan tot de volgende hook. Komt er
// binnen interruptGrace geen hook, dan staat Claude Code aan zijn prompt en zet de app de stand op
// idle. Een Esc die niets onderbrak, vergist zich hooguit tot de volgende hook (PostToolUse), die de
// stand weer op werkt zet.
func (s *TerminalService) watchInterrupt(t *terminal) {
	s.mu.Lock()
	if t.info.Prompt != PromptWorking || !t.info.Running {
		s.mu.Unlock()

		return
	}
	seen, id := t.hooks, t.info.ID
	s.mu.Unlock()

	time.AfterFunc(s.interruptGrace, func() {
		s.mu.Lock()
		quiet := t.hooks == seen && t.info.Prompt == PromptWorking && t.info.Running
		s.mu.Unlock()

		if quiet {
			s.setPrompt(id, PromptIdle)
		}
	})
}

// closeIn sluit de terminals van de app met Claude Code in de map dir (zie Close).
func (s *TerminalService) closeIn(dir string) {
	s.mu.Lock()
	var ids []string
	for _, t := range s.terminals {
		if samePath(t.info.Path, dir) {
			ids = append(ids, t.info.ID)
		}
	}
	s.mu.Unlock()

	for _, id := range ids {
		_ = s.Close(id) //nolint:errcheck // Is hij al weg, dan is dat het doel.
	}
}

// runsIn zegt of er een terminal van de app draait met Claude Code in de map dir.
func (s *TerminalService) runsIn(dir string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.terminals {
		if t.info.Running && t.info.Command == "" && !t.info.Shell && samePath(t.info.Path, dir) {
			return true
		}
	}

	return false
}
