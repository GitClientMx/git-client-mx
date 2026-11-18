package settings

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestAgentBoundariesPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	boundaries := []AgentBoundary{
		{Pattern: "database/migrations/**", Reason: "Migrations run on production"},
		{Pattern: "composer.lock", Reason: ""},
	}

	if list, err := store.AgentBoundaries(repo); err != nil || len(list) != 0 {
		t.Fatalf("AgentBoundaries zonder instelling = %v, %v", list, err)
	}
	if err := store.SetAgentBoundaries(repo, boundaries); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen, in dezelfde volgorde, en hoort niet bij een andere repository.
	reopened := NewStore(path)
	if list, err := reopened.AgentBoundaries(repo + string(filepath.Separator)); err != nil || !slices.Equal(list, boundaries) {
		t.Errorf("AgentBoundaries na opnieuw openen = %v, %v", list, err)
	}
	if list, _ := reopened.AgentBoundaries(filepath.Join(t.TempDir(), "Ander")); len(list) != 0 {
		t.Errorf("AgentBoundaries van een andere repository = %v", list)
	}
	if runtime.GOOS == "windows" {
		if list, _ := reopened.AgentBoundaries(strings.ToUpper(repo)); len(list) != len(boundaries) {
			t.Errorf("AgentBoundaries in hoofdletters = %v", list)
		}
	}

	// Wat de aanroeper daarna met zijn lijst doet, verandert niets aan wat bewaard is.
	list, _ := reopened.AgentBoundaries(repo)
	list[0].Pattern = "**"
	if again, _ := reopened.AgentBoundaries(repo); again[0].Pattern != "database/migrations/**" {
		t.Errorf("de bewaarde lijst veranderde mee: %v", again)
	}

	// Het testcommando van dezelfde repository blijft staan.
	if err := reopened.SetTestCommand(repo, "task test"); err != nil {
		t.Fatal(err)
	}
	if list, _ := reopened.AgentBoundaries(repo); len(list) != len(boundaries) {
		t.Errorf("AgentBoundaries na SetTestCommand = %v", list)
	}

	// Leeg haalt ze weg.
	if err := reopened.SetAgentBoundaries(repo, nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := NewStore(path).AgentBoundaries(repo); len(list) != 0 {
		t.Errorf("AgentBoundaries na leegmaken = %v", list)
	}
	if command, _ := NewStore(path).TestCommand(repo); command != "task test" {
		t.Errorf("TestCommand na leegmaken van de grenzen = %q", command)
	}
}
