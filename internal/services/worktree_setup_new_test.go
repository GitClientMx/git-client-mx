package services

import (
	"context"
	"testing"
	"time"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/settings"
)

// withSetup geeft de repository een setupcommando, en terminals die commando's draaien.
func (w *worktreeEnv) withSetup(command string) {
	EnableCommandTerminals(w.terminals, func(dir, command string, _ []string, cols, rows int) (PTY, error) {
		return w.consoles.start(dir, agentcli.Start{Task: command}, cols, rows)
	})
	GiveSetupsTo(w.service, shotSetups{settings.WorktreeSetup{Command: command}})
}

func TestNewAgentWaitsForTheSetupCommand(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	w.withSetup("npm ci")
	path := w.createAttempts("fix", 1, "Fix the parser")[0]

	setup := w.consoles.last(t)
	if setup.task != "npm ci" || !samePath(setup.dir, path) {
		t.Fatalf("setup = %q in %s, want npm ci in the new worktree", setup.task, setup.dir)
	}

	started := make(chan error, 1)
	go func() {
		_, err := w.service.StartTaskInApp(context.Background(), w.root, path, "Fix the parser")
		started <- err
	}()
	select {
	case err := <-started:
		t.Fatalf("the agent started before the setup command was done: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	// Ook een mislukte setup houdt de agent niet tegen.
	setup.stop(1)
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	agent := w.consoles.last(t)
	if agent == setup || agent.task != "Fix the parser" {
		t.Errorf("agent = %q, want the task after the setup", agent.task)
	}
	agent.stop(0)
}

func TestEveryAttemptGetsItsOwnSetup(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	w.withSetup("npm ci")
	paths := w.createAttempts("fix", 2, "Fix the parser")

	for _, path := range paths {
		running, ok := w.terminals.runningCommand(path, commandTitle(path, setupStep))
		if !ok || running.Command != "npm ci" {
			t.Errorf("no setup command runs in %s", path)
		}
		w.terminals.closeIn(path)
	}
}

func TestWaitingForSetupStopsWithTheCaller(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	w.withSetup("npm ci")
	path := w.createAttempts("fix", 1, "Fix the parser")[0]
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	if err := w.service.WaitForSetup(ctx, w.root, path); err == nil {
		t.Error("want an error when the caller stops waiting")
	}
	w.terminals.closeIn(path)
}

func TestNewAgentWithoutASetupCommandStartsAtOnce(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	w.withSetup("")
	path := w.createAttempts("fix", 1, "Fix the parser")[0]

	if list := w.terminals.List(); len(list) != 0 {
		t.Errorf("terminals = %+v, want none", list)
	}
	if err := w.service.WaitForSetup(context.Background(), w.root, path); err != nil {
		t.Error(err)
	}
}
