package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// redoList geeft de lijst van Opnieuw doen.
func (e *env) redoList() []UndoItem {
	e.t.Helper()

	items, err := e.undo.RedoList(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	return items
}

// redoFirst doet de bovenste actie opnieuw en controleert dat het die soort is.
func (e *env) redoFirst(kind UndoKind) {
	e.t.Helper()

	items := e.redoList()
	if len(items) == 0 || items[0].Kind != kind || items[0].Blocked != "" {
		e.t.Fatalf("redo list = %+v, want %s first", items, kind)
	}
	if err := e.undo.Redo(context.Background(), e.root, items[0].ID); err != nil {
		e.t.Fatal(err)
	}
}

// assertRedoBlocked controleert de reden, dat Redo weigert en dat HEAD blijft staan.
func (e *env) assertRedoBlocked(reason string) {
	e.t.Helper()

	head := e.rev("HEAD")
	items := e.redoList()
	if len(items) == 0 || items[0].Blocked != reason {
		e.t.Fatalf("redo list = %+v, want blocked %s", items, reason)
	}
	assertCode(e.t, e.undo.Redo(context.Background(), e.root, items[0].ID), CodeRedoBlocked)
	if got := e.rev("HEAD"); got != head {
		e.t.Errorf("HEAD = %s, want %s", got, head)
	}
}

// appCommit commit via de app, zodat de actie in de lijst komt.
func (e *env) appCommit(file, content string) string {
	e.t.Helper()

	ctx := context.Background()
	e.write(file, content)
	if err := e.changes.Stage(ctx, e.root, []string{file}); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.commits.Commit(ctx, e.root, "Via de app: "+content, false); err != nil {
		e.t.Fatal(err)
	}

	return e.rev("HEAD")
}

// undoneMerge merget een branch die nieuw.txt toevoegt, en maakt dat weer ongedaan. after is de
// merge-commit.
func undoneMerge(t *testing.T) (e *env, after string) {
	t.Helper()

	e = openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("nieuw.txt", "van feature\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "b\n")
	if err := e.operations.Merge(context.Background(), e.root, "feature", false); err != nil {
		t.Fatal(err)
	}
	after = e.rev("HEAD")
	e.undoFirst(UndoMerge)

	return e, after
}

func TestRedoCommitsInOrder(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	// Ook de allereerste commit: daarna heeft de branch geen commit meer.
	first := e.appCommit("a.txt", "een\n")
	second := e.appCommit("a.txt", "twee\n")
	e.undoFirst(UndoCommit)
	e.undoFirst(UndoCommit)

	items := e.redoList()
	if len(items) != 2 || items[0].Blocked != "" || items[1].Blocked != BlockedHeadMoved {
		t.Fatalf("redo list = %+v", items)
	}

	e.redoFirst(UndoCommit)
	if got := e.rev("HEAD"); got != first {
		t.Fatalf("HEAD = %s, want %s", got, first)
	}
	e.redoFirst(UndoCommit)
	if got := e.rev("HEAD"); got != second {
		t.Fatalf("HEAD = %s, want %s", got, second)
	}
	if len(e.redoList()) != 0 {
		t.Error("redo list should be empty")
	}
	e.undoFirst(UndoCommit)
}

func TestRedoCommitBlocked(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	second := e.appCommit("a.txt", "twee\n")
	e.undoFirst(UndoCommit)

	// Andere branch op dezelfde commit.
	e.git("switch", "--quiet", "-c", "ander")
	e.assertRedoBlocked(BlockedHeadMoved)
	e.git("switch", "--quiet", "main")

	// Unstagen: een soft reset zou nu het omgekeerde van de commit klaarzetten.
	e.git("reset", "--quiet")
	e.assertRedoBlocked(BlockedIndexChanged)
	e.git("add", "a.txt")

	// Ongestaged werk blijft gewoon staan.
	e.write("a.txt", "nog bezig\n")
	e.redoFirst(UndoCommit)
	if got := e.rev("HEAD"); got != second {
		t.Errorf("HEAD = %s, want %s", got, second)
	}
	e.assertContent("a.txt", "nog bezig\n")
}

func TestNewActionClearsRedo(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.appCommit("a.txt", "twee\n")
	e.undoFirst(UndoCommit)
	e.appCommit("b.txt", "iets anders\n")

	if items := e.redoList(); len(items) != 0 {
		t.Errorf("redo list = %+v", items)
	}
}

func TestRedoMerge(t *testing.T) {
	t.Parallel()

	e, after := undoneMerge(t)
	e.redoFirst(UndoMerge)
	if got := e.rev("HEAD"); got != after {
		t.Errorf("HEAD = %s, want %s", got, after)
	}
	e.assertContent("nieuw.txt", "van feature\n")
}

func TestRedoMergeKeepsUserFiles(t *testing.T) {
	t.Parallel()

	e, _ := undoneMerge(t)

	e.write("a.txt", "mijn werk\n")
	e.assertRedoBlocked(BlockedWorktreeChanged)
	e.git("checkout", "--quiet", "--", "a.txt")

	e.write("nieuw.txt", "van mij\n")
	e.assertRedoBlocked(BlockedFileInWay)

	// Een genegeerd bestand overschrijft git zonder waarschuwing; de app niet.
	if err := os.WriteFile(filepath.Join(e.dir, ".git", "info", "exclude"), []byte("nieuw.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.assertRedoBlocked(BlockedFileInWay)
	e.assertContent("nieuw.txt", "van mij\n")
}

func TestRedoReset(t *testing.T) {
	t.Parallel()

	for _, mode := range []ResetMode{ResetSoft, ResetMixed, ResetHard} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			e := openRepo(t)
			e.commit("a.txt", "een\n")
			first := e.rev("HEAD")
			e.commit("a.txt", "twee\n")
			if err := e.branches.Reset(context.Background(), e.root, first, mode); err != nil {
				t.Fatal(err)
			}
			e.undoFirst(UndoReset)
			e.redoFirst(UndoReset)
			if got := e.rev("HEAD"); got != first {
				t.Errorf("HEAD = %s, want %s", got, first)
			}
			want := "twee\n"
			if mode == ResetHard {
				want = "een\n"
			}
			e.assertContent("a.txt", want)
		})
	}
}

func TestNoRedoAfterHardResetWithChangesOrOtherKinds(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("a.txt", "twee\n")
	e.write("a.txt", "weg te gooien\n")
	if err := e.branches.Reset(ctx, e.root, first, ResetHard); err != nil {
		t.Fatal(err)
	}
	e.undoFirst(UndoReset)
	e.git("checkout", "--quiet", "--", "a.txt")
	e.git("branch", "feature")
	if err := e.branches.Delete(ctx, e.root, "feature", false); err != nil {
		t.Fatal(err)
	}
	e.undoFirst(UndoDeleteBranch)

	if items := e.redoList(); len(items) != 0 {
		t.Errorf("redo list = %+v", items)
	}
}
