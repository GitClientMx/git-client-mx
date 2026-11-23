package services

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStashServiceRoundTrip(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")

	_, err := e.stashes.Push(ctx, e.root, "", false)
	assertCode(t, err, CodeNothingToStash)

	e.write("a.txt", "twee\n")
	e.write("nieuw.txt", "nieuw\n")

	stash, err := e.stashes.Push(ctx, e.root, "  Voor de merge  ", true)
	if err != nil {
		t.Fatal(err)
	}
	if stash.Index != 0 || stash.Message != "Voor de merge" || stash.Branch != "main" || !stash.Untracked {
		t.Fatalf("Push = %+v", stash)
	}

	files, err := e.stashes.Files(ctx, e.root, stash.Hash)
	if err != nil {
		t.Fatal(err)
	}
	want := []StashFile{
		{Path: "a.txt", Change: ChangeModified, Lines: &LineCount{Added: 1, Deleted: 1}},
		{Path: "nieuw.txt", Change: ChangeUntracked, Untracked: true, Lines: &LineCount{Added: 1}},
	}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("Files = %+v", files)
	}

	diff, err := e.stashes.Diff(ctx, e.root, stash.Hash, "nieuw.txt", "", true, false)
	if err != nil || len(diff.Hunks) != 1 {
		t.Fatalf("Diff(untracked) = %+v, %v", diff, err)
	}
	diff, err = e.stashes.Diff(ctx, e.root, stash.Hash, "a.txt", "", false, false)
	if err != nil || len(diff.Hunks) != 1 {
		t.Fatalf("Diff(tracked) = %+v, %v", diff, err)
	}

	// Iemand anders bergt intussen iets op: plek 0 is nu een andere stash.
	e.write("a.txt", "drie\n")
	e.git("stash", "push", "--quiet")
	assertCode(t, e.stashes.Apply(ctx, e.root, 0, stash.Hash, true), CodeStaleStash)

	list, err := e.stashes.List(ctx, e.root)
	if err != nil || len(list) != 2 || list[1].Hash != stash.Hash {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if err := e.stashes.Drop(ctx, e.root, 0, list[0].Hash); err != nil {
		t.Fatal(err)
	}

	if err := e.stashes.Apply(ctx, e.root, 0, stash.Hash, true); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "twee\n")
	e.assertContent("nieuw.txt", "nieuw\n")
	if list, _ := e.stashes.List(ctx, e.root); len(list) != 0 {
		t.Errorf("List after pop = %+v", list)
	}
}

func TestStashApplyConflictKeepsTheStash(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")

	e.write("a.txt", "van de stash\n")
	stash, err := e.stashes.Push(ctx, e.root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	e.commit("a.txt", "van een commit\n")

	assertCode(t, e.stashes.Apply(ctx, e.root, 0, stash.Hash, true), CodeConflict)
	if list, _ := e.stashes.List(ctx, e.root); len(list) != 1 {
		t.Errorf("stash gone after a conflict: %+v", list)
	}
}

func TestLocalChangesInTheWay(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("branch", "feature")
	e.commit("a.txt", "twee op main\n")
	e.write("a.txt", "lokaal\n")

	// Wisselen zou de lokale wijziging overschrijven.
	assertCode(t, e.branches.Switch(ctx, e.root, "feature"), CodeLocalChanges)

	// Een merge die het bestand raakt ook.
	e.git("switch", "--quiet", "--force", "feature")
	e.commit("a.txt", "op feature\n")
	e.write("a.txt", "lokaal\n")
	assertCode(t, e.operations.Merge(ctx, e.root, "main", false), CodeLocalChanges)

	// Opbergen, mergen, terugzetten: zo lost de app het op.
	stash, err := e.stashes.Push(ctx, e.root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	assertCode(t, e.operations.Merge(ctx, e.root, "main", false), CodeConflict)
	if _, err := os.Stat(filepath.Join(e.dir, ".git", "MERGE_HEAD")); err != nil {
		t.Errorf("merge not in progress: %v", err)
	}
	if list, _ := e.stashes.List(ctx, e.root); len(list) != 1 || list[0].Hash != stash.Hash {
		t.Errorf("stash = %+v", list)
	}
}
