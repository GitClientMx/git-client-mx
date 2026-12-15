package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// PoC voor issue 101 punt 5 (undo.go): een ongetrackt bestand data/evil wordt weggegooid, daarna wordt
// "data" een symlink naar een map buiten de repository (bijvoorbeeld door een pull), en dan maakt Undo
// het bestand terug. De hash van een bestand dat er niet is, is leeg en klopt dus met "na het weggooien";
// restoreFiles schrijft met filepath.Join(root, pad) en volgt de symlink. De symlink wordt tijdens
// de test in een tijdelijke map gemaakt, niet in de repository (Vite loopt er anders over).
func TestUndoNeverWritesOutsideTheRepositoryThroughASymlink(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()

	e.commit("a.txt", "a\n")
	if err := os.Mkdir(filepath.Join(e.dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.write("data/evil", "inhoud uit de repository\n")

	if err := e.changes.Discard(ctx, e.root, []string{"data/evil"}); err != nil {
		t.Fatal(err)
	}

	outside := t.TempDir()
	if err := os.RemoveAll(filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}

	items, err := e.undo.List(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("no undo item")
	}
	undoErr := e.undo.Undo(ctx, e.root, items[0].ID)

	if _, err := os.Lstat(filepath.Join(outside, "evil")); err == nil {
		t.Fatalf("Undo wrote outside the repository (Undo error: %v)", undoErr)
	}
}
