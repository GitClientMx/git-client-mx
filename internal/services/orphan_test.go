package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOrphanBranchStartsWithoutHistoryAndLetsYouGoBack(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.write("a.txt", "twee\n")
	service := NewBranchService(e.workspace)

	assertCode(t, service.CreateOrphan(ctx, e.root, "leeg", false), CodeLocalChanges)
	e.git("restore", "a.txt")

	if err := service.CreateOrphan(ctx, e.root, "leeg", false); err != nil {
		t.Fatal(err)
	}
	head, err := e.workspace.git.Head(ctx, e.root)
	if err != nil || head.Branch != "leeg" || !head.Unborn {
		t.Fatalf("head = %+v, %v", head, err)
	}
	if _, err := os.Stat(filepath.Join(e.root, "a.txt")); !os.IsNotExist(err) {
		t.Errorf("a.txt hoort weg te zijn: %v", err)
	}

	// Terug moet gewoon kunnen, ook zonder commit op de nieuwe branch.
	if err := service.Switch(ctx, e.root, "main"); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\n")

	if err := service.CreateOrphan(ctx, e.root, "met-bestanden", true); err != nil {
		t.Fatal(err)
	}
	e.assertStatus("added/ a.txt")
}

func TestStashBranchPutsTheStashBackWhereItWasMade(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	made := headHash(t, e)
	e.write("a.txt", "gestasht\n")
	service := NewStashService(e.workspace)
	stash, err := service.Push(ctx, e.root, "werk", false)
	if err != nil {
		t.Fatal(err)
	}
	// Daarna verandert main dezelfde regel: de stash past daar niet meer.
	e.commit("a.txt", "anders\n")

	e.write("a.txt", "bezig\n")
	assertCode(t, service.Branch(ctx, e.root, stash.Index, stash.Hash, "uit-stash"), CodeLocalChanges)
	e.git("restore", "a.txt")

	if err := service.Branch(ctx, e.root, stash.Index, stash.Hash, "uit-stash"); err != nil {
		t.Fatal(err)
	}
	head, err := e.workspace.git.Head(ctx, e.root)
	if err != nil || head.Branch != "uit-stash" || head.Commit != made {
		t.Errorf("head = %+v, %v", head, err)
	}
	e.assertContent("a.txt", "gestasht\n")
	if list, err := service.List(ctx, e.root); err != nil || len(list) != 0 {
		t.Errorf("stashes = %v, %v", list, err)
	}
}
