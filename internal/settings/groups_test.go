package settings

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRepositoryGroupsAreKeptAndListedInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	first, second := filepath.Join(t.TempDir(), "One"), filepath.Join(t.TempDir(), "Two")

	if got, err := store.RepositoryGroups(); err != nil || len(got) != 0 {
		t.Fatalf("RepositoryGroups zonder groepen = %+v, %v", got, err)
	}
	for _, name := range []string{"  Work ", "Home"} {
		if err := store.CreateRepositoryGroup(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, folder := range []string{first, second, first} {
		if err := store.AddToRepositoryGroup("work", folder); err != nil {
			t.Fatal(err)
		}
	}

	want := []RepositoryGroup{{Name: "Work", Paths: []string{first, second}}, {Name: "Home", Paths: []string{}}}
	if got, err := NewStore(path).RepositoryGroups(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("RepositoryGroups na opnieuw openen = %+v, %v, want %+v", got, err, want)
	}
}

func TestRepositoryGroupNamesAreChecked(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))

	if err := store.CreateRepositoryGroup("   "); !errors.Is(err, ErrGroupName) {
		t.Errorf("lege naam = %v, want ErrGroupName", err)
	}
	if err := store.CreateRepositoryGroup(string(make([]rune, MaxGroupName+1))); !errors.Is(err, ErrGroupName) {
		t.Errorf("te lange naam = %v, want ErrGroupName", err)
	}
	if err := store.CreateRepositoryGroup("Work"); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRepositoryGroup("WORK"); !errors.Is(err, ErrGroupExists) {
		t.Errorf("dubbele naam = %v, want ErrGroupExists", err)
	}
	if err := store.AddToRepositoryGroup("Nope", "x"); !errors.Is(err, ErrNoGroup) {
		t.Errorf("onbekende groep = %v, want ErrNoGroup", err)
	}
}

func TestRepositoryGroupRenameRemoveAndDelete(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))
	folder := filepath.Join(t.TempDir(), "Repo")

	for _, name := range []string{"Work", "Home"} {
		if err := store.CreateRepositoryGroup(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AddToRepositoryGroup("Work", folder); err != nil {
		t.Fatal(err)
	}

	if err := store.RenameRepositoryGroup("Work", "Home"); !errors.Is(err, ErrGroupExists) {
		t.Errorf("hernoemen naar een bestaande naam = %v, want ErrGroupExists", err)
	}
	// Alleen de hoofdletters veranderen mag.
	if err := store.RenameRepositoryGroup("Work", "WORK"); err != nil {
		t.Fatal(err)
	}
	if err := store.RenameRepositoryGroup("Nope", "Other"); !errors.Is(err, ErrNoGroup) {
		t.Errorf("hernoemen van een onbekende groep = %v, want ErrNoGroup", err)
	}

	if err := store.RemoveFromRepositoryGroup("work", folder); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveFromRepositoryGroup("work", folder); err != nil {
		t.Errorf("een map die er niet in staat haalt zonder fout weg = %v", err)
	}

	if err := store.DeleteRepositoryGroup("home"); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteRepositoryGroup("home"); !errors.Is(err, ErrNoGroup) {
		t.Errorf("twee keer weghalen = %v, want ErrNoGroup", err)
	}

	got, err := store.RepositoryGroups()
	if err != nil || !reflect.DeepEqual(got, []RepositoryGroup{{Name: "WORK", Paths: []string{}}}) {
		t.Errorf("RepositoryGroups = %+v, %v", got, err)
	}
}
