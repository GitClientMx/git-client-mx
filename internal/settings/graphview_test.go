package settings

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestGraphViewPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	view := GraphView{Hidden: []string{"refs/heads/a", "refs/remotes/origin/b"}, Pinned: []string{"refs/heads/main"}}

	if got, err := store.GraphView(repo); err != nil || len(got.Hidden) != 0 || len(got.Pinned) != 0 {
		t.Fatalf("GraphView zonder keuze = %+v, %v", got, err)
	}
	if err := store.SetGraphView(repo, view); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen, en hoort niet bij een andere repository.
	reopened := NewStore(path)
	if got, err := reopened.GraphView(repo); err != nil || !reflect.DeepEqual(got, view) {
		t.Errorf("GraphView na opnieuw openen = %+v, %v", got, err)
	}
	if got, err := reopened.GraphView(filepath.Join(t.TempDir(), "Other")); err != nil || len(got.Hidden) != 0 {
		t.Errorf("GraphView van een andere repository = %+v, %v", got, err)
	}

	// Een lege keuze haalt hem weg.
	if err := store.SetGraphView(repo, GraphView{}); err != nil {
		t.Fatal(err)
	}
	if got, err := NewStore(path).GraphView(repo); err != nil || len(got.Hidden) != 0 || len(got.Pinned) != 0 {
		t.Errorf("GraphView na wissen = %+v, %v", got, err)
	}
}
