package services

import (
	"context"
	"strings"
	"testing"
)

func TestStructureService(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	body := strings.Repeat("a line that is long enough to count\n", 4)
	e.commit("old.txt", body)
	first := e.revParse("HEAD")
	e.git("mv", "old.txt", "new.txt")
	e.git("commit", "--quiet", "--no-gpg-sign", "-m", "move")
	second := e.revParse("HEAD")

	s := NewStructureService(e.repos.workspace)
	ctx := context.Background()

	byCommit, err := s.Commit(ctx, e.dir, second)
	if err != nil {
		t.Fatal(err)
	}
	byRange, err := s.Range(ctx, e.dir, first, second)
	if err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]Structure{"commit": byCommit, "range": byRange} {
		if len(got.Moved) != 1 || got.Moved[0].OldPath != "old.txt" || got.Moved[0].NewPath != "new.txt" {
			t.Errorf("%s: Moved = %+v", name, got.Moved)
		}
		// De lijsten zijn nooit nil: de frontend leest ze zonder controle.
		if got.Reformatted == nil || got.Blocks == nil || got.Lines == nil {
			t.Errorf("%s: nil list in %+v", name, got)
		}
	}

	staged, err := s.Worktree(ctx, e.dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(staged.Moved) != 0 {
		t.Errorf("Worktree: %+v", staged)
	}

	if _, err := s.Commit(ctx, e.dir, "--output=x"); err == nil {
		t.Error("Commit accepteert een optie als hash")
	}
	if _, err := s.Range(ctx, e.dir, "--output=x", second); err == nil {
		t.Error("Range accepteert een optie als revisie")
	}
	if _, err := s.Worktree(ctx, t.TempDir(), false); err == nil {
		t.Error("Worktree werkt op een niet geopende repository")
	}
}
