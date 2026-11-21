package settings

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestLessonEventsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	events := []LessonEvent{
		{ID: "a", Kind: "rejected", At: time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC), Branch: "agent/x", Note: "No fmt.Println", Files: []string{"a.go"}, Smells: []string{"suppressed"}},
		{ID: "b", Kind: "repair", At: time.Date(2026, 11, 21, 11, 0, 0, 0, time.UTC), Branch: "agent/y", Files: []string{}, Smells: []string{}},
	}

	if list, err := store.LessonEvents(repo); err != nil || len(list) != 0 {
		t.Fatalf("LessonEvents zonder gebeurtenissen = %v, %v", list, err)
	}
	if err := store.SetLessonEvents(repo, events); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen, en hoort niet bij een andere repository.
	reopened := NewStore(path)
	if list, err := reopened.LessonEvents(repo); err != nil || !reflect.DeepEqual(list, events) {
		t.Errorf("LessonEvents na opnieuw openen = %+v, %v", list, err)
	}
	if list, _ := reopened.LessonEvents(filepath.Join(t.TempDir(), "Ander")); len(list) != 0 {
		t.Errorf("LessonEvents van een andere repository = %v", list)
	}

	if err := reopened.SetLessonEvents(repo, nil); err != nil {
		t.Fatal(err)
	}
	if list, _ := NewStore(path).LessonEvents(repo); len(list) != 0 {
		t.Errorf("LessonEvents na leegmaken = %v", list)
	}
}
