package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// squashRepo geeft een repository op main met een branch feature van twee commits.
func squashRepo(t *testing.T) *env {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("b.txt", "een\n")
	e.git("switch", "--quiet", "--create", "feature")
	e.commit("c.txt", "nieuw\n")
	e.commit("a.txt", "twee\n")
	e.git("switch", "--quiet", "main")

	return e
}

func TestSquashMergeMakesOneOrdinaryCommit(t *testing.T) {
	t.Parallel()

	e := squashRepo(t)
	ctx := context.Background()
	service := NewOperationService(e.workspace)
	before := headHash(t, e)
	// Ongestaged werk aan een ander bestand blijft buiten de commit.
	e.write("b.txt", "bezig\n")

	message, err := service.SquashMessage(ctx, e.root, "feature", "main")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Squash merge feature\n\n* commit c.txt\n* commit a.txt"; message != want {
		t.Errorf("SquashMessage = %q, want %q", message, want)
	}

	if err := service.SquashMerge(ctx, e.root, "feature", "Alles in een\r\n\n# geen commentaar"); err != nil {
		t.Fatal(err)
	}

	head, err := e.workspace.git.Head(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	parents, err := e.workspace.git.Parents(ctx, e.root, head.Commit)
	if err != nil || len(parents) != 1 || parents[0] != before {
		t.Errorf("parents = %v, %v; want only %s", parents, err, before)
	}
	e.assertContent("a.txt", "twee\n")
	e.assertContent("c.txt", "nieuw\n")
	e.assertContent("b.txt", "bezig\n")
	e.assertStatus("/modified b.txt")
}

func TestSquashMergeChangesNothingWhenItCannot(t *testing.T) {
	t.Parallel()

	e := squashRepo(t)
	ctx := context.Background()
	service := NewOperationService(e.workspace)

	// Iets gestaged: dat zou in de commit belanden.
	e.write("b.txt", "gestaged\n")
	e.git("add", "b.txt")
	assertCode(t, service.SquashMerge(ctx, e.root, "feature", "x"), CodeLocalChanges)
	e.assertStatus("modified/ b.txt")
	e.git("commit", "--quiet", "-m", "b")

	// Conflict op a.txt, met ongestaged werk dat moet blijven.
	e.commit("a.txt", "anders\n")
	before := headHash(t, e)
	e.write("b.txt", "bezig\n")
	assertCode(t, service.SquashMerge(ctx, e.root, "feature", "x"), CodeSquashConflict)
	e.assertStatus("/modified b.txt")
	e.assertContent("a.txt", "anders\n")
	e.assertContent("b.txt", "bezig\n")
	if headHash(t, e) != before {
		t.Error("HEAD verschoof bij een conflict")
	}
	if _, err := os.Stat(filepath.Join(e.root, ".git", "SQUASH_MSG")); !os.IsNotExist(err) {
		t.Errorf("SQUASH_MSG bleef achter: %v", err)
	}

	// Niets te mergen.
	e.git("branch", "old", "HEAD~1")
	assertCode(t, service.SquashMerge(ctx, e.root, "old", "x"), CodeNothingToMerge)
	assertCode(t, service.SquashMerge(ctx, e.root, "feature", "  "), CodeInvalidArgument)
}

func TestSquashMergeUndoesItselfWhenAHookRefuses(t *testing.T) {
	t.Parallel()

	e := squashRepo(t)
	ctx := context.Background()
	hook := filepath.Join(e.root, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	before := headHash(t, e)

	err := NewOperationService(e.workspace).SquashMerge(ctx, e.root, "feature", "x")
	if err == nil {
		t.Fatal("de hook hoort de commit te weigeren")
	}
	e.assertStatus()
	e.assertContent("a.txt", "een\n")
	if headHash(t, e) != before {
		t.Error("HEAD verschoof")
	}
}
