package settings

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUpdatesAreAutomaticByDefaultAndKeepRecent(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))

	if got, err := store.Updates(); err != nil || got.Manual {
		t.Fatalf("Updates() = %+v, %v; standaard hoort vanzelf zoeken aan te staan", got, err)
	}

	if err := store.AddRecent("/repo", "repo", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUpdatesManual(true); err != nil {
		t.Fatal(err)
	}

	if got, _ := store.Updates(); !got.Manual {
		t.Error("de keuze is niet bewaard")
	}
	if recent, _ := store.Recent(); len(recent) != 1 {
		t.Errorf("de recente lijst is weg: %v", recent)
	}
}
