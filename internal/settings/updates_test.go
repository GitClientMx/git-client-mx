package settings

import (
	"errors"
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

func TestSnapshotsHaveDefaultsAndValidateRange(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))

	if got, err := store.Snapshots(); err != nil || got.IntervalMinutes != 10 || got.KeepDays != 7 {
		t.Fatalf("Snapshots() = %+v, %v; de standaard is 10 minuten en 7 dagen", got, err)
	}

	if err := store.SetSnapshots(Snapshots{IntervalMinutes: 30, KeepDays: 90}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Snapshots(); got.IntervalMinutes != 30 || got.KeepDays != 90 {
		t.Errorf("niet bewaard: %+v", got)
	}

	for _, bad := range []Snapshots{{0, 7}, {121, 7}, {10, 0}, {10, 91}, {-1, -1}} {
		if err := store.SetSnapshots(bad); !errors.Is(err, ErrSnapshotRange) {
			t.Errorf("SetSnapshots(%+v) = %v, wil ErrSnapshotRange", bad, err)
		}
	}
	if got, _ := store.Snapshots(); got.IntervalMinutes != 30 || got.KeepDays != 90 {
		t.Errorf("een weigering veranderde de instelling: %+v", got)
	}

	if err := store.SetSnapshots(Snapshots{IntervalMinutes: 1, KeepDays: 1}); err != nil {
		t.Errorf("de ondergrens hoort te mogen: %v", err)
	}
	if err := store.SetSnapshots(Snapshots{IntervalMinutes: 120, KeepDays: 90}); err != nil {
		t.Errorf("de bovengrens hoort te mogen: %v", err)
	}
}
