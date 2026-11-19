package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// conflicting maakt main en feature die allebei regel 2 van a.txt veranderen; HEAD staat op main.
func conflicting(t *testing.T) *env {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("a.txt", "een\nTWEE van feature\ndrie\n")
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "een\ntwee van main\ndrie\n")

	return e
}

func TestMergeReportsConflictAndOperation(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)

	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	op := status.Operation
	if op.Kind != OperationMerge || op.Branch != "main" || op.Ours != "main" || op.Theirs != "feature" || op.Subject != "commit a.txt" || op.Message != "Merge branch 'feature'" {
		t.Errorf("Operation = %+v", op)
	}

	// Tijdens een merge kan er geen tweede starten.
	assertCode(t, e.operations.Rebase(ctx, e.root, "feature"), CodeOperationInProgress)
	// Doorgaan kan pas als de conflicten weg zijn.
	assertCode(t, e.operations.Continue(ctx, e.root), CodeConflict)
	assertCode(t, e.operations.Skip(ctx, e.root), CodeUnsupported)

	if err := e.operations.Abort(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.changes.Status(ctx, e.root); status.Operation.Kind != OperationNone || len(status.Files) != 0 {
		t.Errorf("status after abort = %+v", status)
	}
	assertCode(t, e.operations.Abort(ctx, e.root), CodeNoOperation)
}

func TestMergeRejectsUnknownRef(t *testing.T) {
	t.Parallel()

	e := conflicting(t)

	assertCode(t, e.operations.Merge(context.Background(), e.root, "--help", false), CodeInvalidArgument)
	assertCode(t, e.operations.Rebase(context.Background(), e.root, "bestaat-niet"), CodeInvalidArgument)
}

func TestConflictFileAndSave(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	_ = e.operations.Merge(ctx, e.root, "feature", false)

	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := "een\n<<<<<<< main\ntwee van main\n||||||| base\ntwee\n=======\nTWEE van feature\n>>>>>>> feature\ndrie\n"
	if !file.Editable || file.Kind != ConflictBothModified || file.Conflicts != 1 || file.Merged != want || file.CRLF {
		t.Errorf("File = %+v", file)
	}
	if file.Ours.Text != "een\ntwee van main\ndrie\n" || file.Base.Text != "een\ntwee\ndrie\n" || file.Theirs.Text != "een\nTWEE van feature\ndrie\n" {
		t.Errorf("versions = %+v / %+v / %+v", file.Ours, file.Base, file.Theirs)
	}

	if err := e.conflicts.Save(ctx, e.root, "a.txt", "een\nbeide\ndrie\n"); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\nbeide\ndrie\n")
	if len(e.trash.moved) != 1 || filepath.Base(e.trash.moved[0]) != "a.txt" {
		t.Errorf("trash = %v, want a copy of a.txt", e.trash.moved)
	}

	assertCode(t, e.conflicts.Save(ctx, e.root, "a.txt", "nog eens\n"), CodeNotConflicted)

	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.changes.Status(ctx, e.root); status.Operation.Kind != OperationNone {
		t.Errorf("Operation after continue = %+v", status.Operation)
	}
}

func TestSaveKeepsCRLF(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.git("config", "core.autocrlf", "false")
	e.commit("a.txt", "een\r\ntwee\r\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("a.txt", "een\r\nTWEE\r\n")
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "een\r\nZWEI\r\n")
	ctx := context.Background()
	_ = e.operations.Merge(ctx, e.root, "feature", false)

	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !file.CRLF || strings.Contains(file.Merged, "\r") {
		t.Errorf("File = %+v, want CRLF reported and LF text", file)
	}

	if err := e.conflicts.Save(ctx, e.root, "a.txt", "een\nbeide\n"); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\r\nbeide\r\n")
}

func TestResolveWithWholeSide(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	_ = e.operations.Merge(ctx, e.root, "feature", false)

	if err := e.conflicts.Resolve(ctx, e.root, "a.txt", ResolveTheirs); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een\nTWEE van feature\ndrie\n")

	// Allemaal "ons" kiezen geeft geen wijziging, maar de merge is nog steeds af te ronden.
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}
}

func TestResolveDeletedSide(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.git("rm", "--quiet", "a.txt")
	e.git("commit", "--quiet", "-m", "weg")
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "een, aangepast\n")
	ctx := context.Background()
	_ = e.operations.Merge(ctx, e.root, "feature", false)

	file, err := e.conflicts.File(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if file.Kind != ConflictDeletedByThem || file.Editable || file.Theirs.Exists {
		t.Errorf("File = %+v", file)
	}

	// "Hun" kant is verwijderen.
	if err := e.conflicts.Resolve(ctx, e.root, "a.txt", ResolveTheirs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "a.txt")); !os.IsNotExist(err) {
		t.Errorf("a.txt still exists: %v", err)
	}
	if status, _ := e.changes.Status(ctx, e.root); len(status.Files) != 1 || status.Files[0].Staged != ChangeDeleted {
		t.Errorf("status = %+v, want the deletion staged", status.Files)
	}
}

func TestMarkResolvedChecksMarkers(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	_ = e.operations.Merge(ctx, e.root, "feature", false)

	assertCode(t, e.conflicts.MarkResolved(ctx, e.root, "a.txt", false), CodeMarkersRemaining)

	e.write("a.txt", "zelf opgelost\n")
	if err := e.conflicts.MarkResolved(ctx, e.root, "a.txt", false); err != nil {
		t.Fatal(err)
	}
	assertCode(t, e.conflicts.MarkResolved(ctx, e.root, "a.txt", false), CodeNotConflicted)
}

func TestRebaseThroughServices(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	e.git("switch", "--quiet", "feature")
	ctx := context.Background()

	assertCode(t, e.operations.Rebase(ctx, e.root, "main"), CodeConflict)

	status, _ := e.changes.Status(ctx, e.root)
	op := status.Operation
	if op.Kind != OperationRebase || op.Branch != "feature" || op.Ours != "main" || len(op.Theirs) != 7 || op.Step != 1 || op.Total != 1 {
		t.Errorf("Operation = %+v", op)
	}

	file, _ := e.conflicts.File(ctx, e.root, "a.txt")
	if file.OursLabel != "main" || file.TheirsLabel != op.Theirs {
		t.Errorf("labels = %q / %q", file.OursLabel, file.TheirsLabel)
	}

	// De eigen commit oplossen met de versie van main: dan blijft er niets van over, en laat de
	// rebase hem bij het doorgaan zelf weg.
	if err := e.conflicts.Resolve(ctx, e.root, "a.txt", ResolveOurs); err != nil {
		t.Fatal(err)
	}
	if err := e.operations.Continue(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.changes.Status(ctx, e.root); status.Operation.Kind != OperationNone || status.Head.Branch != "feature" {
		t.Errorf("status after continue = %+v", status)
	}
}

func TestContinueEmptyCherryPick(t *testing.T) {
	t.Parallel()

	e := conflicting(t)
	ctx := context.Background()
	// Een cherry-pick start de app niet zelf, maar hij moet hem wel kunnen afmaken.
	if _, err := git.NewRunner().Run(ctx, e.dir, "cherry-pick", "feature"); err == nil {
		t.Fatal("cherry-pick = nil, want a conflict")
	}

	status, _ := e.changes.Status(ctx, e.root)
	if op := status.Operation; op.Kind != OperationCherryPick || op.Ours != "main" || len(op.Theirs) != 7 {
		t.Errorf("Operation = %+v", op)
	}

	if err := e.conflicts.Resolve(ctx, e.root, "a.txt", ResolveOurs); err != nil {
		t.Fatal(err)
	}
	assertCode(t, e.operations.Continue(ctx, e.root), CodeEmptyStep)

	if err := e.operations.Skip(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.changes.Status(ctx, e.root); status.Operation.Kind != OperationNone {
		t.Errorf("Operation after skip = %+v", status.Operation)
	}
}
