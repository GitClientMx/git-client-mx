package services

import (
	"context"
	"testing"
)

// sameContentEnv is een agent-branch met een eigen commit waarvan de inhoud ook langs een andere weg
// in de basis kwam.
func sameContentEnv(t *testing.T) (w *worktreeEnv, one string) {
	t.Helper()

	w = newWorktreeEnv(t)
	one = w.create("one")
	w.commitIn(one, "b.txt", "b\n")
	commitIn(t, w.root, "c.txt", "c\n")
	commitIn(t, w.root, "b.txt", "b\n")

	return w, one
}

func TestMergeThatAddsNothingIsRefused(t *testing.T) {
	t.Parallel()

	w, _ := sameContentEnv(t)
	ctx := context.Background()
	operations := NewOperationService(w.workspace)
	before, err := w.workspace.git.ResolveCommit(ctx, w.root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	assertCode(t, operations.MergeWithMessage(ctx, w.root, "agent/one", "Merge one"), CodeMergeAddsNothing)
	assertCode(t, operations.Merge(ctx, w.root, "agent/one", false), CodeMergeAddsNothing)
	assertCode(t, operations.MergeFavoring(ctx, w.root, "agent/one", false, "ours"), CodeMergeAddsNothing)
	if after, err := w.workspace.git.ResolveCommit(ctx, w.root, "HEAD"); err != nil || after != before {
		t.Errorf("HEAD = %q, was %q (%v)", after, before, err)
	}

	// Een tag mag wel: zo'n merge verbindt twee geschiedenissen.
	runIn(t, w.root, "tag", "klaar", "agent/one")
	if err := operations.Merge(ctx, w.root, "klaar", false); err != nil {
		t.Fatal(err)
	}
}

func TestMergeThatAddsNothingMayFastForward(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")
	runIn(t, one, "revert", "--no-edit", "HEAD")
	operations := NewOperationService(w.workspace)

	assertCode(t, operations.MergeWithMessage(ctx, w.root, "agent/one", "Merge one"), CodeMergeAddsNothing)
	if err := operations.Merge(ctx, w.root, "agent/one", false); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreeWhoseContentIsInTheBaseIsContained(t *testing.T) {
	t.Parallel()

	w, one := sameContentEnv(t)
	found := false

	for _, info := range w.list().Worktrees {
		if samePath(info.Path, one) {
			found = true
			if !info.Contained || info.Ahead != 1 || len(info.Conflicts) != 0 {
				t.Errorf("worktree = contained %v, ahead %d, conflicts %v", info.Contained, info.Ahead, info.Conflicts)
			}
		} else if info.Contained {
			t.Errorf("%s is niet samengevoegd", info.Path)
		}
	}
	if !found {
		t.Error("de worktree van de agent ontbreekt")
	}
}

func TestMergeQueueRefusesABranchThatAddsNothing(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	commitIn(t, q.root, "c.txt", "c\n")
	commitIn(t, q.root, "b.txt", "b\n")

	assertCode(t, q.queue.Enqueue(ctx, q.root, one), CodeMergeAddsNothing)
}

func TestMergeQueueFailsAnItemThatAPredecessorMadeEmpty(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one, two := q.create("one"), q.create("two")
	q.commitIn(one, "b.txt", "b\n")
	runIn(t, two, "commit", "--quiet", "--allow-empty", "-m", "eigen begin")
	q.commitIn(two, "b.txt", "b\n")

	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	item := itemOf(t, q.waitFor("leeg", itemState("two", QueueFailed)), "two")
	if item.Error == "" || item.Merge != "" {
		t.Errorf("item = %+v", item)
	}
}
