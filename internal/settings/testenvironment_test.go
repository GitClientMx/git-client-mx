package settings

import (
	"path/filepath"
	"testing"
)

func TestTestEnvironmentPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")
	other := filepath.Join(t.TempDir(), "Other")

	if environment, err := store.TestEnvironment(repo); err != nil || environment != (TestEnvironment{}) {
		t.Fatalf("TestEnvironment zonder instelling = %+v, %v", environment, err)
	}

	want := TestEnvironment{WSL: true, Distro: "Ubuntu-24.04"}
	if err := store.SetTestEnvironment(repo, want); err != nil {
		t.Fatal(err)
	}
	if environment, _ := NewStore(path).TestEnvironment(repo + string(filepath.Separator)); environment != want {
		t.Errorf("TestEnvironment na heropenen = %+v", environment)
	}
	if environment, _ := store.TestEnvironment(other); environment != (TestEnvironment{}) {
		t.Errorf("TestEnvironment van een andere repository = %+v", environment)
	}
	// Het testcommando zelf blijft los staan.
	if command, _ := store.TestCommand(repo); command != "" {
		t.Errorf("TestCommand na SetTestEnvironment = %q", command)
	}

	// Het afslaan van het aanbod blijft staan, ook zonder WSL; WSL aanzetten laat het aanbod weer los.
	declined := TestEnvironment{Declined: true}
	if err := store.SetTestEnvironment(repo, declined); err != nil {
		t.Fatal(err)
	}
	if environment, _ := NewStore(path).TestEnvironment(repo); environment != declined {
		t.Errorf("TestEnvironment na afslaan = %+v", environment)
	}
	if environment, _ := store.TestEnvironment(other); environment != (TestEnvironment{}) {
		t.Errorf("het afslaan gold ook voor een andere repository: %+v", environment)
	}

	// Zonder WSL is er niets te bewaren, ook geen losse distributie.
	if err := store.SetTestEnvironment(repo, TestEnvironment{Distro: "Debian"}); err != nil {
		t.Fatal(err)
	}
	if environment, _ := NewStore(path).TestEnvironment(repo); environment != (TestEnvironment{}) {
		t.Errorf("TestEnvironment na uitzetten = %+v", environment)
	}
}
