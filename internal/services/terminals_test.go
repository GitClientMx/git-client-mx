package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/agentcli"
)

// fakeConsoles start nep-pseudoconsoles. Elke "Claude Code" heeft pid 2001, 2002, ... en loopt
// tot de test hem stopt. fakeLauncher.Running ziet hem ook, zoals desktop.Running elk proces ziet.
type fakeConsoles struct {
	launcher *fakeLauncher

	mu      sync.Mutex
	started []*fakeConsole
	err     error
}

func (f *fakeConsoles) start(dir string, start agentcli.Start, cols, rows int) (PTY, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, f.err
	}
	console := &fakeConsole{
		pid:      2001 + len(f.started),
		dir:      dir,
		cli:      start.CLI,
		task:     start.Task,
		model:    start.Model,
		settings: start.Settings,
		size:     [2]int{cols, rows},
		output:   make(chan []byte, 16),
		exit:     make(chan int, 1),
		closed:   make(chan struct{}),
	}
	f.started = append(f.started, console)
	f.launcher.mu.Lock()
	f.launcher.running[console.pid] = make(chan struct{})
	f.launcher.mu.Unlock()
	console.stopped = func() {
		f.launcher.mu.Lock()
		delete(f.launcher.running, console.pid)
		f.launcher.mu.Unlock()
	}

	return console, nil
}

func (f *fakeConsoles) last(t *testing.T) *fakeConsole {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.started) == 0 {
		t.Fatal("er is geen Claude Code gestart")
	}

	return f.started[len(f.started)-1]
}

// fakeConsole is een nep-pseudoconsole: de test schrijft in output wat "Claude Code" schrijft,
// en leest in input wat de service hem gaf.
type fakeConsole struct {
	pid int
	dir string
	// cli is de agent die startte (agentcli).
	cli string
	// task is de opdracht waarmee Claude Code startte; leeg zonder.
	task string
	// model is het model waarmee Claude Code startte; leeg is de standaard.
	model string
	// settings is het instellingenbestand met hooks waarmee Claude Code startte; leeg zonder.
	settings string
	output   chan []byte
	exit     chan int
	closed   chan struct{}
	stopped  func()

	mu    sync.Mutex
	input []byte
	size  [2]int
	// respond geeft wat "Claude Code" schrijft op invoer, zoals de echo van een plak; nil voor
	// niets.
	respond   func(input []byte) []byte
	closeOnce sync.Once
	exitOnce  sync.Once
}

func (c *fakeConsole) Read(b []byte) (int, error) {
	select {
	case chunk := <-c.output:
		return copy(b, chunk), nil
	case <-c.closed:
		// Na Close eerst wat er nog stond, dan io.EOF: zoals een echte pseudoconsole.
		select {
		case chunk := <-c.output:
			return copy(b, chunk), nil
		default:
			return 0, io.EOF
		}
	}
}

func (c *fakeConsole) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.input = append(c.input, b...)
	if c.respond != nil {
		if out := c.respond(bytes.Clone(b)); len(out) > 0 {
			c.output <- out
		}
	}

	return len(b), nil
}

// answer laat "Claude Code" voortaan op invoer antwoorden met respond.
func (c *fakeConsole) answer(respond func(input []byte) []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.respond = respond
}

func (c *fakeConsole) PID() int           { return c.pid }
func (c *fakeConsole) Started() time.Time { return fakeStart }

func (c *fakeConsole) Resize(cols, rows int) error {
	if cols < 1 || rows < 1 {
		return errors.New("console size out of range")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.size = [2]int{cols, rows}

	return nil
}

func (c *fakeConsole) Wait() int { return <-c.exit }

func (c *fakeConsole) Kill() error {
	c.stop(1)

	return nil
}

func (c *fakeConsole) Close() {
	c.closeOnce.Do(func() { close(c.closed) })
}

// stop laat "Claude Code" stoppen met code, alsof de gebruiker /exit typte.
func (c *fakeConsole) stop(code int) {
	c.exitOnce.Do(func() {
		c.stopped()
		c.exit <- code
	})
}

func (c *fakeConsole) state() (string, [2]int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return string(c.input), c.size
}

// waitForEvent wacht tot de notifier een event heeft waarvoor match waar is, en geeft de events
// tot nu toe.
func waitForEvent(t *testing.T, n *fakeNotifier, what string, match func(event any) bool) []any {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for {
		n.mu.Lock()
		events := slices.Clone(n.events)
		n.mu.Unlock()
		if slices.ContainsFunc(events, match) {
			return events
		}
		if time.Now().After(deadline) {
			t.Fatalf("geen event %s; wel: %v", what, events)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitUnlocked wacht tot de worktree op path geen lock meer heeft.
func (w *worktreeEnv) waitUnlocked(path string) {
	w.t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for locked, _ := w.lockOf(path); locked; locked, _ = w.lockOf(path) {
		if time.Now().After(deadline) {
			w.t.Fatal("de lock is er nog nadat Claude Code stopte")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStartAgentInApp(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	terminals := w.service.terminals

	terminal, err := w.service.StartAgentInApp(ctx, w.root, one)
	if err != nil {
		t.Fatal(err)
	}
	console := w.consoles.last(t)
	if terminal.ID == "" || terminal.Title != "one" || !samePath(terminal.Path, one) || !terminal.Running {
		t.Errorf("terminal = %+v", terminal)
	}
	if !samePath(console.dir, one) {
		t.Errorf("gestart in %s", console.dir)
	}
	if _, size := console.state(); size != [2]int{defaultTerminalCols, defaultTerminalRows} {
		t.Errorf("maat bij de start %v", size)
	}

	// Dezelfde lock als een Claude Code in een eigen terminal: geen tweede ernaast, op geen van
	// beide manieren.
	got := findWorktree(t, w.list(), "one")
	if !got.Locked || got.LockReason != "Claude Code, started by Git Client MX (pid 2001, 2026-11-18T10:33:05.1234567Z)" {
		t.Errorf("na StartAgentInApp: Locked %v, LockReason %q", got.Locked, got.LockReason)
	}
	_, err = w.service.StartAgentInApp(ctx, w.root, one)
	assertCode(t, err, CodeWorktreeLocked)
	assertCode(t, w.service.StartAgent(ctx, w.root, one), CodeWorktreeLocked)

	// Uitvoer gaat naar de frontend en in de backlog.
	console.output <- []byte("hallo ")
	waitForEvent(t, w.notifier, "met uitvoer", func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && output.ID == terminal.ID && string(output.Data) == "hallo "
	})
	if backlog, err := terminals.Backlog(terminal.ID); err != nil || string(backlog) != "hallo " {
		t.Errorf("Backlog = %q, %v", backlog, err)
	}

	// Invoer en maat gaan naar de pseudoconsole.
	if err := terminals.Write(terminal.ID, "/help\r"); err != nil {
		t.Fatal(err)
	}
	if err := terminals.Resize(terminal.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	assertCode(t, terminals.Resize(terminal.ID, 0, 24), CodeInvalidArgument)
	if input, size := console.state(); input != "/help\r" || size != [2]int{80, 24} {
		t.Errorf("invoer %q, maat %v", input, size)
	}

	// Claude Code stopt: eerst de laatste uitvoer, dan het event, en de lock gaat eraf.
	console.output <- []byte("tot ziens")
	console.stop(3)
	events := waitForEvent(t, w.notifier, "dat Claude Code stopte", func(event any) bool {
		exit, ok := event.(TerminalExit)

		return ok && exit == TerminalExit{ID: terminal.ID, ExitCode: 3}
	})
	last := slices.IndexFunc(events, func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && string(output.Data) == "tot ziens"
	})
	exited := slices.IndexFunc(events, func(event any) bool { _, ok := event.(TerminalExit); return ok })
	if last < 0 || last > exited {
		t.Errorf("de laatste uitvoer hoort voor het einde te komen: %v", events)
	}
	w.waitUnlocked(one)

	// Gestopt blijft hij in de lijst, met zijn exitcode, tot de gebruiker hem sluit.
	if list := terminals.List(); len(list) != 1 || list[0].Running || list[0].ExitCode != 3 {
		t.Errorf("List na het stoppen = %+v", list)
	}
	if err := terminals.Write(terminal.ID, "x"); err != nil {
		t.Errorf("Write na het stoppen hoort niets te doen: %v", err)
	}
	if err := terminals.Close(terminal.ID); err != nil {
		t.Fatal(err)
	}
	if list := terminals.List(); len(list) != 0 {
		t.Errorf("List na Close = %+v", list)
	}
	assertCode(t, terminals.Close(terminal.ID), CodeNotFound)
}

func TestCloseStopsClaudeInTheApp(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	terminal, err := w.service.StartAgentInApp(ctx, w.root, one)
	if err != nil {
		t.Fatal(err)
	}

	// De gebruiker sluit de tab terwijl Claude Code nog loopt: die stopt, en de lock gaat eraf.
	if err := w.service.terminals.Close(terminal.ID); err != nil {
		t.Fatal(err)
	}
	waitForEvent(t, w.notifier, "dat Claude Code stopte", func(event any) bool {
		exit, ok := event.(TerminalExit)

		return ok && exit.ID == terminal.ID && exit.ExitCode == 1
	})
	w.waitUnlocked(one)
	if list := w.service.terminals.List(); len(list) != 0 {
		t.Errorf("List na Close = %+v", list)
	}
}

func TestStartAgentInAppWithoutClaude(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	w.consoles.err = fmt.Errorf("claude: %w", exec.ErrNotFound)
	_, err := w.service.StartAgentInApp(ctx, w.root, one)
	assertCode(t, err, CodeClaudeNotFound)
	if locked, _ := w.lockOf(one); locked {
		t.Error("een Claude Code die niet startte, hoort geen lock te geven")
	}
	if list := w.service.terminals.List(); len(list) != 0 {
		t.Errorf("List = %+v", list)
	}

	// Zonder pseudoconsoles, zoals in de servermodus.
	server := NewWorktreeService(w.workspace, w.trash, nil, NewTerminalService(nil, w.notifier), w.statuses)
	_, err = server.StartAgentInApp(ctx, w.root, one)
	assertCode(t, err, CodeUnsupported)
	_, err = NewWorktreeService(w.workspace, w.trash, nil, nil, w.statuses).StartAgentInApp(ctx, w.root, one)
	assertCode(t, err, CodeUnsupported)
}

func TestTerminalsUnknownID(t *testing.T) {
	t.Parallel()

	terminals := NewTerminalService(nil, &fakeNotifier{})

	assertCode(t, terminals.Write("terminal-9", "x"), CodeNotFound)
	assertCode(t, terminals.Resize("terminal-9", 80, 24), CodeNotFound)
	assertCode(t, terminals.Close("terminal-9"), CodeNotFound)
	_, err := terminals.Backlog("terminal-9")
	assertCode(t, err, CodeNotFound)
	if list := terminals.List(); list == nil || len(list) != 0 {
		t.Errorf("List = %#v, hoort een lege lijst te zijn (JSON [])", list)
	}
}

func TestTerminalBacklogKeepsTheEnd(t *testing.T) {
	t.Parallel()

	var term terminal
	chunk := make([]byte, maxBacklog/2)
	for i := range 5 {
		chunk[0] = byte('a' + i)
		term.remember(chunk)
	}
	if len(term.backlog) > 2*maxBacklog {
		t.Errorf("backlog %d bytes, hoort hoogstens %d te zijn", len(term.backlog), 2*maxBacklog)
	}
	// Het laatste stuk staat er helemaal in.
	tail := term.backlog[len(term.backlog)-len(chunk):]
	if tail[0] != 'e' {
		t.Errorf("laatste stuk begint met %q", tail[0])
	}
}
