package settings

import (
	"path/filepath"
	"testing"
)

func TestBuildCommandPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	other := filepath.Join(t.TempDir(), "Other")

	if command, err := store.BuildCommand(repo); err != nil || command != "" {
		t.Fatalf("BuildCommand zonder instelling = %q, %v", command, err)
	}
	if err := store.SetBuildCommand(repo, "go build ./..."); err != nil {
		t.Fatal(err)
	}
	if command, _ := NewStore(path).BuildCommand(repo); command != "go build ./..." {
		t.Errorf("BuildCommand na heropenen = %q", command)
	}
	if command, _ := store.BuildCommand(other); command != "" {
		t.Errorf("BuildCommand van een andere repository = %q", command)
	}
	if command, _ := store.TestCommand(repo); command != "" {
		t.Errorf("het testcommando is niet het controlecommando: %q", command)
	}
	if err := store.SetBuildCommand(repo, ""); err != nil {
		t.Fatal(err)
	}
	if command, _ := NewStore(path).BuildCommand(repo); command != "" {
		t.Errorf("BuildCommand na leegmaken = %q", command)
	}
}
