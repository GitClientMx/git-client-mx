package settings

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestGoldenSetPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

	tasks := []GoldenTask{{ID: "t", PromptID: "p", Task: "Add f.txt", Base: "abc", Added: at, RefFiles: []string{"f.txt"}, RefDiff: "+new"}}
	runs := []GoldenRun{{
		ID: "r", At: at, Cause: "reworded a rule", Bar: 80, Passed: 1,
		Results: []GoldenResult{{TaskID: "t", Task: "Add f.txt", Verdict: "pass", Reasons: []string{}, Tests: "none", Smells: []string{}, Overlap: 100, Files: []string{"f.txt"}, Compare: &GoldenCompare{Verdict: "same", Note: "ok"}}},
	}}

	if got, err := store.GoldenTasks(repo); err != nil || len(got) != 0 {
		t.Fatalf("GoldenTasks zonder taken = %v, %v", got, err)
	}
	if err := store.SetGoldenTasks(repo, tasks); err != nil {
		t.Fatal(err)
	}
	if err := store.SetGoldenRuns(repo, runs); err != nil {
		t.Fatal(err)
	}
	if err := store.SetGoldenBar(repo, 90); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen, en hoort niet bij een andere repository.
	reopened := NewStore(path)
	if got, err := reopened.GoldenTasks(repo); err != nil || !reflect.DeepEqual(got, tasks) {
		t.Errorf("GoldenTasks na opnieuw openen = %+v, %v", got, err)
	}
	if got, err := reopened.GoldenRuns(repo); err != nil || !reflect.DeepEqual(got, runs) {
		t.Errorf("GoldenRuns na opnieuw openen = %+v, %v", got, err)
	}
	if bar, err := reopened.GoldenBar(repo); err != nil || bar != 90 {
		t.Errorf("GoldenBar = %d, %v", bar, err)
	}
	other := filepath.Join(t.TempDir(), "Ander")
	if got, _ := reopened.GoldenTasks(other); len(got) != 0 {
		t.Errorf("GoldenTasks van een andere repository = %v", got)
	}
	if bar, _ := reopened.GoldenBar(other); bar != 0 {
		t.Errorf("GoldenBar van een andere repository = %d", bar)
	}

	for name, clear := range map[string]func() error{
		"taken":     func() error { return reopened.SetGoldenTasks(repo, nil) },
		"uitslagen": func() error { return reopened.SetGoldenRuns(repo, nil) },
		"drempel":   func() error { return reopened.SetGoldenBar(repo, 0) },
	} {
		if err := clear(); err != nil {
			t.Fatalf("%s leegmaken: %v", name, err)
		}
	}
	again := NewStore(path)
	if tasks, _ := again.GoldenTasks(repo); len(tasks) != 0 {
		t.Errorf("taken na leegmaken = %v", tasks)
	}
	if runs, _ := again.GoldenRuns(repo); len(runs) != 0 {
		t.Errorf("uitslagen na leegmaken = %v", runs)
	}
	if bar, _ := again.GoldenBar(repo); bar != 0 {
		t.Errorf("drempel na leegmaken = %d", bar)
	}
}
