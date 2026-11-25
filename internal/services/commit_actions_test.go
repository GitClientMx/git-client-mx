package services

import (
	"context"
	"testing"
)

// Undo van een cherry-pick draait `reset --merge`; gestagede wijzigingen van daarna zouden verdwijnen.
func TestUndoCherryPickBlockedByStagedChanges(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("b.txt", "van feature\n")
	picked := e.rev("HEAD")
	e.git("switch", "--quiet", "main")

	if err := e.operations.CherryPick(ctx, e.root, picked); err != nil {
		t.Fatal(err)
	}
	e.write("a.txt", "gewijzigd\n")
	e.write("nieuw.txt", "nieuw\n")
	e.git("add", "a.txt", "nieuw.txt")

	items, err := e.undo.List(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 || items[0].Kind != UndoCherryPick || items[0].Blocked != BlockedWorktreeChanged {
		t.Fatalf("undo list = %+v, want cherry-pick blocked by worktree_changed", items)
	}
	assertCode(t, e.undo.Undo(ctx, e.root, items[0].ID), CodeUndoBlocked)
	e.assertContent("nieuw.txt", "nieuw\n")
	e.assertContent("a.txt", "gewijzigd\n")
}

func TestCherryPickAndRevert(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("b.txt", "van feature\n")
	picked := e.rev("HEAD")
	e.git("switch", "--quiet", "main")
	before := e.rev("HEAD")

	if err := e.operations.CherryPick(ctx, e.root, picked); err != nil {
		t.Fatal(err)
	}
	e.assertContent("b.txt", "van feature\n")
	e.undoFirst(UndoCherryPick)
	if got := e.rev("HEAD"); got != before {
		t.Errorf("HEAD after undoing the cherry-pick = %s, want %s", got, before)
	}

	// Revert van de laatste commit op main: a.txt verdwijnt weer.
	e.commit("c.txt", "c\n")
	last := e.rev("HEAD")
	if err := e.operations.Revert(ctx, e.root, last); err != nil {
		t.Fatal(err)
	}
	if e.rev("HEAD") == last {
		t.Fatal("revert made no commit")
	}
	e.undoFirst(UndoRevert)
	if got := e.rev("HEAD"); got != last {
		t.Errorf("HEAD after undoing the revert = %s, want %s", got, last)
	}

	// Een merge-commit kan niet: welke kant?
	e.git("merge", "--quiet", "--no-ff", "--no-edit", "feature")
	assertCode(t, e.operations.CherryPick(ctx, e.root, e.rev("HEAD")), CodeInvalidArgument)
	assertCode(t, e.operations.Revert(ctx, e.root, "0123456789012345678901234567890123456789"), CodeNotFound)
}

func TestResetHardCanBeUndoneWithTheLocalChanges(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("a.txt", "twee\n")
	second := e.rev("HEAD")

	// Lokaal werk: iets gestaged, iets niet.
	e.write("a.txt", "gestaged\n")
	e.git("add", "a.txt")
	e.write("a.txt", "werkmap\n")

	if err := e.branches.Reset(ctx, e.root, first, ResetHard); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\n")

	e.undoFirst(UndoReset)
	if got := e.rev("HEAD"); got != second {
		t.Errorf("HEAD = %s, want %s", got, second)
	}
	e.assertContent("a.txt", "werkmap\n")
	if got := e.show(":a.txt"); got != "gestaged\n" {
		t.Errorf("index = %q, want the staged version back", got)
	}
}

func TestResetSoftAndMixed(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("a.txt", "twee\n")
	second := e.rev("HEAD")

	if err := e.branches.Reset(ctx, e.root, first, ResetSoft); err != nil {
		t.Fatal(err)
	}
	if got := e.show(":a.txt"); got != "twee\n" {
		t.Errorf("index after soft reset = %q", got)
	}
	e.undoFirst(UndoReset)
	if got := e.rev("HEAD"); got != second {
		t.Errorf("HEAD after undoing soft = %s", got)
	}

	if err := e.branches.Reset(ctx, e.root, first, ResetMixed); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "twee\n")
	e.undoFirst(UndoReset)
	if staged, _ := e.repos.workspace.git.HasStagedChanges(ctx, e.root); staged {
		t.Error("nothing should be staged after undoing a mixed reset")
	}

	// Na een harde reset nieuw werk: terugdraaien zou dat weggooien.
	if err := e.branches.Reset(ctx, e.root, first, ResetHard); err != nil {
		t.Fatal(err)
	}
	e.write("a.txt", "nieuw werk\n")
	items, _ := e.undo.List(ctx, e.root)
	if items[0].Blocked != BlockedWorktreeChanged {
		t.Errorf("Blocked = %q, want worktree_changed", items[0].Blocked)
	}
}

func TestCreateTagAndCheckoutCommit(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("a.txt", "twee\n")

	assertCode(t, e.branches.CreateTag(ctx, e.root, TagRequest{Name: "geen spaties", Hash: first}), CodeInvalidTagName)
	if err := e.branches.CreateTag(ctx, e.root, TagRequest{Name: "v1.0", Hash: first}); err != nil {
		t.Fatal(err)
	}
	if got := e.rev("v1.0"); got != first {
		t.Errorf("v1.0 = %s, want %s", got, first)
	}
	e.undoFirst(UndoCreateTag)
	if got := e.rev("refs/tags/v1.0"); got != "" {
		t.Errorf("tag still there: %s", got)
	}

	// Een lokale wijziging die de checkout zou overschrijven.
	e.write("a.txt", "lokaal\n")
	assertCode(t, e.branches.CheckoutCommit(ctx, e.root, first), CodeLocalChanges)

	e.git("checkout", "--quiet", "--", "a.txt")
	if err := e.branches.CheckoutCommit(ctx, e.root, first); err != nil {
		t.Fatal(err)
	}
	head, _ := e.repos.workspace.git.Head(ctx, e.root)
	if !head.Detached || head.Commit != first {
		t.Errorf("HEAD = %+v, want detached at %s", head, first)
	}
}

func (e *env) show(object string) string {
	e.t.Helper()

	out, err := e.repos.workspace.git.Read(context.Background(), e.dir, "show", object)
	if err != nil {
		e.t.Fatal(err)
	}

	return string(out)
}
