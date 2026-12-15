package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// PoC voor issue 101 punt 5, nu regressietest: een snapshot waarin "data" een symlink naar een map buiten de
// repository is, terwijl de werkmap nu een echte map "data" met een bestand heeft. Restore
// verwijdert dan "data/buiten.txt" via filepath.Join(root, pad); dat volgt de symlink die de
// restore zelf net neerlegde. De symlink wordt hier tijdens de test in een tijdelijke map gemaakt,
// niet in de repository (Vite loopt er anders overheen).
func TestRestoreNeverRemovesFilesOutsideTheRepositoryThroughASymlink(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()

	outside := t.TempDir()
	victim := filepath.Join(outside, "buiten.txt")
	if err := os.WriteFile(victim, []byte("niet van de repository\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	e.commit("a.txt", "a\n")
	if err := os.Symlink(outside, filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	// Niet gecommit: een snapshot bewaart alleen wat nog niet in HEAD staat.

	if !e.take() {
		t.Fatal("no snapshot was made")
	}
	list := e.snapshots()
	if len(list) != 1 {
		t.Fatalf("snapshots = %+v", list)
	}

	// Nu is "data" een echte map met een bestand, dat ook buiten.txt heet.
	if err := os.Remove(filepath.Join(e.dir, "data")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	e.commit("data/buiten.txt", "in de repository\n")

	// Uitkomst van de PoC: Restore weigert (een map tegenover een symlink telt als conflict) en laat
	// het bestand buiten de repository staan.
	_, restoreErr := NewSnapshotService(e.workspace, nil).Restore(ctx, e.root, list[0].Hash)
	assertCode(t, restoreErr, CodeSnapshotConflict)

	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("the file outside the repository is gone after Restore: %v", err)
	}
}
