package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// startAgentTab maakt de agent-worktree name en start er Claude Code in, in een terminal van de app.
func (w *worktreeEnv) startAgentTab(name string) (string, Terminal) {
	w.t.Helper()

	path := w.create(name)
	terminal, err := w.service.StartAgentInApp(context.Background(), w.root, path)
	if err != nil {
		w.t.Fatal(err)
	}
	console := w.consoles.last(w.t)
	w.t.Cleanup(func() { console.stop(0) })

	return path, terminal
}

func (w *worktreeEnv) cleanupFor(id string) AgentCleanup {
	w.t.Helper()

	plan, err := w.service.AgentCleanupFor(context.Background(), id)
	if err != nil {
		w.t.Fatal(err)
	}

	return plan
}

func TestCleanUpRemovesTheWorktreeAndBranchOfAClosedAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	path, terminal := w.startAgentTab("one")
	if err := os.WriteFile(filepath.Join(path, "draft.txt"), []byte("draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := w.cleanupFor(terminal.ID)
	if plan.Name != "one" || plan.Branch != "agent/one" || plan.Changed != 1 || plan.Ahead != 0 || plan.Blocked != CleanupAllowed {
		t.Fatalf("plan = %+v", plan)
	}

	// Zoals de frontend: eerst de terminal dicht, dan opruimen, terwijl de lock er misschien nog is.
	if err := w.terminals.Close(terminal.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.service.CleanUpAgent(context.Background(), plan); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("de map staat er nog: %v", err)
	}
	if len(w.trashed) != 1 {
		t.Errorf("prullenbak = %v", w.trashed)
	}
	branches, err := w.workspace.git.Branches(context.Background(), w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range branches {
		if branch.Name == "agent/one" {
			t.Errorf("de branch staat er nog: %+v", branch)
		}
	}
}

func TestCleanUpKeepsWorkThatCameAfterTheQuestion(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	path, terminal := w.startAgentTab("one")
	plan := w.cleanupFor(terminal.ID)
	if err := os.WriteFile(filepath.Join(path, "late.txt"), []byte("late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.terminals.Close(terminal.ID); err != nil {
		t.Fatal(err)
	}

	assertCode(t, w.service.CleanUpAgent(context.Background(), plan), CodeInvalidArgument)
	if _, err := os.Stat(filepath.Join(path, "late.txt")); err != nil {
		t.Errorf("het late werk is weg: %v", err)
	}
}

func TestCleanupIsBlockedForAQueuedBranch(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	path, terminal := w.startAgentTab("one")
	w.service.queued = func(queued string) bool { return samePath(queued, path) }

	plan := w.cleanupFor(terminal.ID)
	if plan.Blocked != CleanupQueued {
		t.Fatalf("plan = %+v", plan)
	}
	if err := w.terminals.Close(terminal.ID); err != nil {
		t.Fatal(err)
	}
	assertCode(t, w.service.CleanUpAgent(context.Background(), plan), CodeInvalidArgument)
}

func TestThereIsNothingToCleanUpForAShell(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)

	if plan := w.cleanupFor("terminal-9"); plan.Name != "" {
		t.Errorf("plan = %+v", plan)
	}
}
