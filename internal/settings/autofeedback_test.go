package settings

import (
	"path/filepath"
	"testing"
)

func TestAutoFeedbackAttemptsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if attempts, err := store.AutoFeedbackAttempts(repo); err != nil || attempts != 0 {
		t.Fatalf("AutoFeedbackAttempts zonder instelling = %d, %v", attempts, err)
	}
	if err := store.SetAutoFeedbackAttempts(repo, 2); err != nil {
		t.Fatal(err)
	}
	if attempts, _ := NewStore(path).AutoFeedbackAttempts(repo); attempts != 2 {
		t.Errorf("AutoFeedbackAttempts na heropenen = %d", attempts)
	}
	if err := store.SetTestCommand(repo, "task test"); err != nil {
		t.Fatal(err)
	}
	if attempts, _ := store.AutoFeedbackAttempts(repo); attempts != 2 {
		t.Errorf("AutoFeedbackAttempts na SetTestCommand = %d", attempts)
	}
	if err := store.SetAutoFeedbackAttempts(repo, 0); err != nil {
		t.Fatal(err)
	}
	if attempts, _ := NewStore(path).AutoFeedbackAttempts(repo); attempts != 0 {
		t.Errorf("AutoFeedbackAttempts na uitzetten = %d", attempts)
	}
}
