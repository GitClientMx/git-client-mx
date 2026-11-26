package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKeptOutOnthoudtBestandenPerRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewKeptOutService(e.workspace)
	ctx := context.Background()

	paths, err := service.List(ctx, e.root)
	if err != nil || len(paths) != 0 {
		t.Fatalf("een nieuwe repository houdt niets buiten: %v, %v", paths, err)
	}

	for _, path := range []string{"local.env", "a/scratch.sh", "local.env"} {
		if err := service.Set(ctx, e.root, path, true); err != nil {
			t.Fatal(err)
		}
	}

	// Een nieuwe service leest het van schijf, gesorteerd en zonder dubbelen.
	paths, err = NewKeptOutService(e.workspace).List(ctx, e.root)
	if err != nil || !slices.Equal(paths, []string{"a/scratch.sh", "local.env"}) {
		t.Fatalf("na Set = %v, %v", paths, err)
	}

	if err := service.Set(ctx, e.root, "local.env", false); err != nil {
		t.Fatal(err)
	}
	if err := service.Set(ctx, e.root, "bestaat-niet", false); err != nil {
		t.Fatalf("iets dat er niet staat eraf halen is geen fout: %v", err)
	}
	if paths, _ = service.List(ctx, e.root); !slices.Equal(paths, []string{"a/scratch.sh"}) {
		t.Errorf("na het weghalen = %v", paths)
	}

	// De lijst staat in de .git-map: nooit in een commit.
	if _, err := os.Stat(filepath.Join(e.dir, ".git", "git-client-mx", "kept-out.json")); err != nil {
		t.Errorf("de lijst staat niet in de .git-map: %v", err)
	}
}

func TestKeptOutWeigertLegePadenEnBeschadigdeBestanden(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewKeptOutService(e.workspace)
	ctx := context.Background()

	if err := service.Set(ctx, e.root, "", true); err == nil {
		t.Error("een leeg pad moet geweigerd worden")
	}
	if err := service.Set(ctx, e.root, strings.Repeat("x", maxLocalPath+1), true); err == nil {
		t.Error("een te lang pad moet geweigerd worden")
	}

	place := filepath.Join(e.dir, ".git", "git-client-mx")
	if err := os.MkdirAll(place, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(place, "kept-out.json"), []byte("{kapot"), 0o600); err != nil {
		t.Fatal(err)
	}
	if paths, err := service.List(ctx, e.root); err != nil || len(paths) != 0 {
		t.Errorf("een beschadigd bestand begint opnieuw: %v, %v", paths, err)
	}
}
