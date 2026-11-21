package settings

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestPromptRecordsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	records := []PromptRecord{
		{ID: "a", Branch: "agent/x", Path: "/r/x", Task: "Fix the parser", Model: "claude-opus", Created: time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC), Outcome: "merged", Rounds: 1, Finished: time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)},
		{ID: "b", Branch: "agent/y", Task: "Add a test", Outcome: "open"},
	}

	if list, err := store.PromptRecords(repo); err != nil || len(list) != 0 {
		t.Fatalf("PromptRecords zonder opdrachten = %v, %v", list, err)
	}
	if err := store.SetPromptRecords(repo, records); err != nil {
		t.Fatal(err)
	}

	reopened := NewStore(path)
	if list, err := reopened.PromptRecords(repo); err != nil || !reflect.DeepEqual(list, records) {
		t.Errorf("PromptRecords na opnieuw openen = %+v, %v", list, err)
	}
	if list, _ := reopened.PromptRecords(filepath.Join(t.TempDir(), "Ander")); len(list) != 0 {
		t.Errorf("PromptRecords van een andere repository = %v", list)
	}

	if err := reopened.SetPromptRecords(repo, nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := NewStore(path).PromptRecords(repo); len(list) != 0 {
		t.Errorf("PromptRecords na leegmaken = %v", list)
	}
}
