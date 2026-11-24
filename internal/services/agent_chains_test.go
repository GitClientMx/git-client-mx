package services

import (
	"context"
	"path/filepath"
	"testing"

	"git-client-mx/internal/settings"
)

// chain maakt agent a met een commit en agent b daarbovenop, met een commit van b zelf.
func chain(t *testing.T, w *worktreeEnv) (a, b string) {
	t.Helper()

	a = w.create("a")
	w.commitIn(a, "a.txt", "van a\n")

	b, err := w.service.Create(context.Background(), w.root, "b", "agent/a")
	if err != nil {
		t.Fatal(err)
	}
	w.commitIn(b, "b.txt", "van b\n")

	return a, b
}

func TestAnAgentOnTopOfAnotherShowsItsChain(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, _ = chain(t, w)
	list := w.list()

	a, b := findWorktree(t, list, "a"), findWorktree(t, list, "b")
	if a.Parent != "" || a.ParentPending {
		t.Errorf("a has no parent: %+v", a)
	}
	if b.Parent != "agent/a" || b.ParentName != "a" || !b.ParentPending {
		t.Errorf("b = parent %q (%q), pending %v; want agent/a (a), pending", b.Parent, b.ParentName, b.ParentPending)
	}
	// Een agent die gewoon van de basis begint, heeft geen keten.
	w.create("c")
	if c := findWorktree(t, w.list(), "c"); c.Parent != "" {
		t.Errorf("c = %+v", c)
	}
}

func TestTheChainIsKeptInTheSettings(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	KeepGroupsIn(w.service, store)
	_, _ = chain(t, w)

	reopened := NewWorktreeService(w.workspace, w.trash, w.launcher, nil, w.statuses)
	KeepGroupsIn(reopened, store)
	list, err := reopened.List(context.Background(), w.root)
	if err != nil {
		t.Fatal(err)
	}
	if b := findWorktree(t, list, "b"); b.Parent != "agent/a" {
		t.Errorf("b after reopening = %+v", b)
	}
}

func TestAnAgentOnTopCannotBeMergedBeforeItsParent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	operations := NewOperationService(w.workspace)
	GuardMerges(operations, w.service)
	_, _ = chain(t, w)
	ctx := context.Background()

	assertCode(t, operations.Merge(ctx, w.root, "agent/b", false), CodeParentNotMerged)
	assertCode(t, operations.MergeWithMessage(ctx, w.root, "agent/b", "Merge b"), CodeParentNotMerged)

	// a mag wel, en daarna b.
	if err := operations.Merge(ctx, w.root, "agent/a", false); err != nil {
		t.Fatal(err)
	}
	if b := findWorktree(t, w.list(), "b"); b.ParentPending {
		t.Errorf("b after a is merged = %+v", b)
	}
	if err := operations.Merge(ctx, w.root, "agent/b", false); err != nil {
		t.Fatal(err)
	}
}

func TestAMergedAndDeletedParentHoldsNothingBack(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	operations := NewOperationService(w.workspace)
	GuardMerges(operations, w.service)
	a, _ := chain(t, w)
	ctx := context.Background()

	if err := operations.Merge(ctx, w.root, "agent/a", false); err != nil {
		t.Fatal(err)
	}
	if err := w.service.Remove(ctx, w.root, a, WorktreeRemoval{DeleteBranch: true, Force: true, ForceBranch: true}); err != nil {
		t.Fatal(err)
	}

	if b := findWorktree(t, w.list(), "b"); b.Parent != "agent/a" || b.ParentPending {
		t.Errorf("b = %+v, want the chain to be remembered but nothing pending", b)
	}
	if err := operations.Merge(ctx, w.root, "agent/b", false); err != nil {
		t.Fatal(err)
	}
}

func TestTheQueueRefusesAnAgentWhoseParentIsNotMerged(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	_, b := chain(t, q.worktreeEnv)

	assertCode(t, q.queue.Enqueue(context.Background(), q.root, b), CodeParentNotMerged)
}
