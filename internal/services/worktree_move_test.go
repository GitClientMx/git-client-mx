package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWorktreeMoveAndRepair(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	base := t.TempDir()
	first, second, third := filepath.Join(base, "een"), filepath.Join(base, "twee"), filepath.Join(base, "drie")
	w.git("worktree", "add", "--quiet", "-b", "tak", first)

	assertCode(t, w.service.Move(ctx, w.root, first, "relatief"), CodeInvalidArgument)
	assertCode(t, w.service.Move(ctx, w.root, first, base), CodeInvalidArgument)
	assertCode(t, w.service.Move(ctx, w.root, w.root, second), CodeInvalidArgument)
	if err := w.service.Move(ctx, w.root, first, second); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(second, "a.txt")); err != nil {
		t.Fatalf("de werkmap staat niet op de nieuwe plek: %v", err)
	}

	// Met de hand verplaatst: git weet de plek pas weer na repair.
	if err := os.Rename(second, third); err != nil {
		t.Fatal(err)
	}
	assertCode(t, w.service.Repair(ctx, w.root, filepath.Join(base, "weg")), CodeNotFound)
	if err := w.service.Repair(ctx, w.root, third); err != nil {
		t.Fatal(err)
	}
	list, err := w.service.List(ctx, w.root)
	if err != nil || len(list.Worktrees) != 2 || !samePath(list.Worktrees[1].Path, third) || list.Worktrees[1].Prunable {
		t.Errorf("worktrees = %+v, %v", list.Worktrees, err)
	}
}
