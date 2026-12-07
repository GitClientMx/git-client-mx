package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// assertUndoKeeps controleert dat Ongedaan maken weigert omdat er een bestand in de weg staat, en dat
// de inhoud van dat bestand en HEAD blijven zoals ze zijn.
func (e *env) assertUndoKeeps(file, content string) {
	e.t.Helper()

	ctx := context.Background()
	head := e.rev("HEAD")
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 {
		e.t.Fatalf("undo list = %+v, %v", items, err)
	}
	if items[0].Blocked != BlockedFileInWay {
		e.t.Errorf("blocked = %q, want %q", items[0].Blocked, BlockedFileInWay)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err == nil {
		e.t.Error("undo succeeded")
	}
	if got, err := os.ReadFile(filepath.Join(e.dir, file)); err != nil || string(got) != content {
		e.t.Errorf("%s = %q, %v, want %q", file, got, err, content)
	}
	if got := e.rev("HEAD"); got != head {
		e.t.Errorf("HEAD = %s, want %s", got, head)
	}
}

// ignore laat git file negeren zonder iets in de werkmap te wijzigen.
func (e *env) ignore(file string) {
	e.t.Helper()

	e.write(filepath.Join(".git", "info", "exclude"), file+"\n")
}

func TestUndoMergeKeepsAnIgnoredFileInTheWay(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("oud.txt", "gevolgd\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.git("rm", "--quiet", "oud.txt")
	e.git("commit", "--quiet", "-m", "weg")
	e.git("switch", "--quiet", "main")
	if err := e.operations.Merge(context.Background(), e.root, "feature", false); err != nil {
		t.Fatal(err)
	}
	e.ignore("oud.txt")
	e.write("oud.txt", "van de gebruiker\n")

	e.assertUndoKeeps("oud.txt", "van de gebruiker\n")
}

func TestUndoHardResetKeepsAnUntrackedFileInTheWay(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("nieuw.txt", "gevolgd\n")
	if err := e.branches.Reset(context.Background(), e.root, first, ResetHard); err != nil {
		t.Fatal(err)
	}
	e.write("nieuw.txt", "van de gebruiker\n")

	e.assertUndoKeeps("nieuw.txt", "van de gebruiker\n")
}

func TestUndoHardResetKeepsAFileWhereADiscardedChangeWas(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("gestaged.txt", "weggegooid\n")
	e.git("add", "gestaged.txt")
	if err := e.branches.Reset(context.Background(), e.root, e.rev("HEAD"), ResetHard); err != nil {
		t.Fatal(err)
	}
	e.ignore("gestaged.txt")
	e.write("gestaged.txt", "van de gebruiker\n")

	e.assertUndoKeeps("gestaged.txt", "van de gebruiker\n")
}
