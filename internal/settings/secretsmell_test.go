package settings

import (
	"path/filepath"
	"testing"
)

func TestSecretSmellPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if on, err := store.SecretSmell(repo); err != nil || !on {
		t.Fatalf("SecretSmell zonder instelling = %v, %v; hoort aan", on, err)
	}
	if err := store.SetSecretSmell(repo, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).SecretSmell(repo); on {
		t.Error("SecretSmell na heropenen hoort uit")
	}
	if on, _ := store.SecretSmell(filepath.Join(t.TempDir(), "Other")); !on {
		t.Error("een andere repository hoort aan te blijven")
	}
	if err := store.SetSecretSmell(repo, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).SecretSmell(repo); !on {
		t.Error("SecretSmell na aanzetten hoort aan")
	}
}
