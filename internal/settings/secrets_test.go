package settings

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestSecretDismissalsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if keys, err := store.SecretDismissals(repo); err != nil || len(keys) != 0 {
		t.Fatalf("zonder keuzes = %v, %v", keys, err)
	}
	if err := store.SetSecretDismissals(repo, []string{"a1", "b2"}); err != nil {
		t.Fatal(err)
	}

	reopened := NewStore(path)
	if keys, _ := reopened.SecretDismissals(repo); !reflect.DeepEqual(keys, []string{"a1", "b2"}) { //nolint:errcheck // Een test.
		t.Errorf("na heropenen = %v", keys)
	}
	if keys, _ := reopened.SecretDismissals(filepath.Join(t.TempDir(), "Ander")); len(keys) != 0 { //nolint:errcheck // Een test.
		t.Errorf("de keuzes horen bij een andere repository: %v", keys)
	}

	if err := reopened.SetSecretDismissals(repo, nil); err != nil {
		t.Fatal(err)
	}
	if keys, _ := NewStore(path).SecretDismissals(repo); len(keys) != 0 { //nolint:errcheck // Een test.
		t.Errorf("leegmaken haalt de keuzes niet weg: %v", keys)
	}
}
