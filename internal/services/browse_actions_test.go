package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"git-client-mx/internal/git"
)

func TestBrowseInfoSaysWhereTheCommitStandsAndWhatHappenedToAPath(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	first := headHash(t, e)
	e.commit("b.txt", "bee\n")
	e.commit("a.txt", "een\ntwee\n")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	old, err := service.Info(ctx, e.root, first, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if old.Latest || old.Branch != "main" || old.Behind != 2 || old.Commit.Hash != first || old.Commit.Subject != "commit a.txt" {
		t.Errorf("info at the first commit = %+v", old)
	}
	if len(old.Commits) != 1 || old.Total != 1 || old.Since != 1 || old.Added != 1 || old.Deleted != 0 {
		t.Errorf("a.txt at the first commit = %+v, want 1 commit, 1 since, +1", old)
	}

	latest, err := service.Info(ctx, e.root, headHash(t, e), "")
	if err != nil {
		t.Fatal(err)
	}
	if !latest.Latest || latest.Behind != 0 || latest.Total != 3 || len(latest.Commits) != 3 || latest.Since != 0 {
		t.Errorf("info at HEAD = %+v", latest)
	}

	_, err = service.Info(ctx, e.root, "HEAD", "")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Info(ctx, e.root, first, "../buiten")
	assertCode(t, err, CodeInvalidArgument)
}

func TestBrowseRestorePutsAVersionBackAndCanBeUndone(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	first := headHash(t, e)
	e.commit("a.txt", "twee\n")
	e.write("a.txt", "eigen werk\n")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()

	if err := service.Restore(ctx, e.root, first, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(e.dir, "a.txt")); string(data) != "een\n" {
		t.Errorf("a.txt = %q, want the first version", data)
	}

	undo := NewUndoService(e.workspace)
	items, err := undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Title != "Restored \"a.txt\" from "+git.ShortHash(first) {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(e.dir, "a.txt")); string(data) != "eigen werk\n" {
		t.Errorf("after undo a.txt = %q, want the own work back", data)
	}

	assertCode(t, service.Restore(ctx, e.root, first, "bestaat-niet.txt"), CodeNotFound)
	assertCode(t, service.Restore(ctx, e.root, first, "../buiten"), CodeInvalidArgument)
}

func TestBrowseSaveCopyWritesTheVersionOfTheCommit(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	first := headHash(t, e)
	e.commit("a.txt", "twee\n")

	service := NewBrowseService(e.workspace, nil)
	ctx := context.Background()
	target := filepath.Join(t.TempDir(), "kopie.txt")

	if err := service.SaveCopy(ctx, e.root, first, "a.txt", target); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "een\n" {
		t.Errorf("copy = %q, want the first version", data)
	}

	assertCode(t, service.SaveCopy(ctx, e.root, first, "a.txt", "relatief.txt"), CodeInvalidArgument)
	assertCode(t, service.SaveCopy(ctx, e.root, first, "a.txt", filepath.Join(e.dir, ".git", "x.txt")), CodeInvalidArgument)
	assertCode(t, service.SaveCopy(ctx, e.root, first, "weg.txt", target), CodeNotFound)
	assertCode(t, service.SaveCopy(ctx, e.root, first, "a.txt", filepath.Join(e.dir, "x.bat")), CodeInvalidArgument)
	assertCode(t, service.SaveCopy(ctx, e.root, first, "a.txt", filepath.Join(e.dir, "x")), CodeInvalidArgument)
	assertCode(t, service.SaveCopy(ctx, e.root, first, "a.txt", filepath.Join(e.dir, "x.txt.")), CodeInvalidArgument)
}
