package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// undoFirst draait de nieuwste actie terug en controleert dat het die soort is.
func (e *env) undoFirst(kind UndoKind) {
	e.t.Helper()

	items, err := e.undo.List(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	if len(items) == 0 || items[0].Kind != kind || items[0].Blocked != "" {
		e.t.Fatalf("undo list = %+v, want %s first", items, kind)
	}
	if err := e.undo.Undo(context.Background(), e.root, items[0].ID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) rev(ref string) string {
	e.t.Helper()

	out, err := e.repos.workspace.git.Read(context.Background(), e.dir, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

func TestUndoCommitAndAmend(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")

	e.write("a.txt", "twee\n")
	if err := e.changes.Stage(ctx, e.root, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.commits.Commit(ctx, e.root, "Tweede\n\nmet uitleg", false); err != nil {
		t.Fatal(err)
	}

	items, _ := e.undo.List(ctx, e.root)
	if len(items) != 1 || items[0].Title != `Commit "Tweede"` {
		t.Fatalf("List = %+v", items)
	}

	e.undoFirst(UndoCommit)
	if got := e.rev("HEAD"); got != first {
		t.Errorf("HEAD = %s, want %s", got, first)
	}
	if staged, _ := e.repos.workspace.git.HasStagedChanges(ctx, e.root); !staged {
		t.Error("the changes of the commit should be staged again")
	}
	if items, _ := e.undo.List(ctx, e.root); len(items) != 0 {
		t.Errorf("undone action still listed: %+v", items)
	}

	// Amend: terug naar de commit van voor de aanpassing.
	if _, err := e.commits.Commit(ctx, e.root, "Eerste, aangepast", true); err != nil {
		t.Fatal(err)
	}
	e.undoFirst(UndoAmend)
	if got := e.rev("HEAD"); got != first {
		t.Errorf("HEAD after undoing amend = %s, want %s", got, first)
	}
}

func TestUndoIsBlockedWhenHeadMoved(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")

	e.write("a.txt", "twee\n")
	_ = e.changes.Stage(ctx, e.root, []string{"a.txt"})
	if _, err := e.commits.Commit(ctx, e.root, "Via de app", false); err != nil {
		t.Fatal(err)
	}
	// Daarna een commit buiten de app om.
	e.commit("b.txt", "b\n")

	items, _ := e.undo.List(ctx, e.root)
	if len(items) != 1 || items[0].Blocked != BlockedHeadMoved {
		t.Fatalf("List = %+v", items)
	}
	assertCode(t, e.undo.Undo(ctx, e.root, items[0].ID), CodeUndoBlocked)
}

func TestUndoDiscard(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.write("a.txt", "mijn werk\r\n")
	e.write("nieuw.txt", "nieuw\n")

	if err := e.changes.Discard(ctx, e.root, []string{"a.txt", "nieuw.txt"}); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\n")

	items, _ := e.undo.List(ctx, e.root)
	if len(items) != 1 || items[0].Title != "Discarded 2 files" {
		t.Fatalf("List = %+v", items)
	}

	e.undoFirst(UndoDiscard)
	e.assertContent("a.txt", "mijn werk\r\n")
	e.assertContent("nieuw.txt", "nieuw\n")

	// Opnieuw weggooien, en dan het bestand zelf weer veranderen: terugzetten zou dat overschrijven.
	if err := e.changes.Discard(ctx, e.root, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	e.write("a.txt", "nog later\n")
	items, _ = e.undo.List(ctx, e.root)
	if items[0].Blocked != BlockedFileChanged {
		t.Errorf("Blocked = %q, want file_changed", items[0].Blocked)
	}
}

func TestUndoDeleteBranchAndDropStash(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("branch", "feature")
	feature := e.rev("feature")

	if err := e.branches.Delete(ctx, e.root, "feature", false); err != nil {
		t.Fatal(err)
	}
	e.undoFirst(UndoDeleteBranch)
	if got := e.rev("feature"); got != feature {
		t.Errorf("feature = %q, want %s", got, feature)
	}

	e.write("a.txt", "werk\n")
	stash, err := e.stashes.Push(ctx, e.root, "Bewaard", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.stashes.Drop(ctx, e.root, 0, stash.Hash); err != nil {
		t.Fatal(err)
	}
	e.undoFirst(UndoDropStash)

	list, _ := e.stashes.List(ctx, e.root)
	if len(list) != 1 || list[0].Hash != stash.Hash || list[0].Message != "Bewaard" || list[0].Branch != "main" {
		t.Errorf("stashes after undo = %+v", list)
	}
}

func TestUndoMergeAfterConflicts(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("a.txt", "feature\n")
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "main\n")
	before := e.rev("HEAD")

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)
	// Een merge die nog loopt, staat nog niet in de lijst.
	if items, _ := e.undo.List(ctx, e.root); len(items) != 0 {
		t.Fatalf("List during merge = %+v", items)
	}

	e.write("a.txt", "samen\n")
	_ = e.changes.Stage(ctx, e.root, []string{"a.txt"})
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	items, _ := e.undo.List(ctx, e.root)
	if len(items) != 1 || items[0].Title != `Merged "feature" into main` {
		t.Fatalf("List = %+v", items)
	}
	e.undoFirst(UndoMerge)
	if got := e.rev("HEAD"); got != before {
		t.Errorf("HEAD = %s, want %s", got, before)
	}
	e.assertContent("a.txt", "main\n")
	if _, err := os.Stat(filepath.Join(e.dir, ".git", "MERGE_HEAD")); err == nil {
		t.Error("merge still in progress after undo")
	}
}

func TestCorruptUndoFileIsSetAsideAndWriteLeavesNoTemp(t *testing.T) {
	gitDir := t.TempDir()
	path := undoPath(gitDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`[{"id":`), 0o600); err != nil {
		t.Fatal(err)
	}

	if records := readUndo(gitDir); len(records) != 0 {
		t.Fatalf("readUndo = %v, want none", records)
	}
	aside, _ := filepath.Glob(path + ".corrupt-*")
	if len(aside) != 1 {
		t.Fatalf("corrupt copies = %v, want exactly one", aside)
	}

	if err := writeUndo(gitDir, []undoRecord{{ID: "a", Kind: UndoCommit}}); err != nil {
		t.Fatal(err)
	}
	if records := readUndo(gitDir); len(records) != 1 || records[0].ID != "a" {
		t.Errorf("readUndo after write = %v", records)
	}
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Error("temp file left behind")
	}
}
