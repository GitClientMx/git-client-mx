package services

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// stagedFix zet in two.txt een gestagede verbetering en in four.txt een ongestagede wijziging.
func stagedFix(e *env) {
	e.write("two.txt", "twee\n")
	e.git("add", "two.txt")
	e.write("four.txt", "vier, nog niet klaar\n")
}

func (e *env) staged() []string {
	e.t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.dir, "diff", "--cached", "--name-only")
	if err != nil {
		e.t.Fatal(err)
	}

	return strings.Fields(string(out))
}

func TestFixupPlanSuggestsTheCommitThatLastChangedTheLines(t *testing.T) {
	t.Parallel()

	e, h := rebaseRepo(t)
	stagedFix(e)

	plan, err := e.operations.FixupPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Suggested != h[1] || plan.Head != h[3] {
		t.Errorf("suggested %s head %s, want %s and %s", plan.Suggested, plan.Head, h[1], h[3])
	}
	hashes := make([]string, 0, len(plan.Candidates))
	for _, c := range plan.Candidates {
		hashes = append(hashes, c.Hash)
	}
	if !slices.Equal(hashes, []string{h[3], h[2], h[1], h[0]}) {
		t.Errorf("candidates = %v, want the commits newest first", hashes)
	}
	if plan.Candidates[2].Lines != 1 || plan.Candidates[0].Lines != 0 {
		t.Errorf("lines per candidate = %+v", plan.Candidates)
	}
}

func TestFixupPlanNeedsStagedChanges(t *testing.T) {
	t.Parallel()

	e, _ := rebaseRepo(t)

	_, err := e.operations.FixupPlan(context.Background(), e.root)
	assertCode(t, err, CodeNothingToCommit)
}

func TestFixupFoldsTheChangeIntoTheChosenCommit(t *testing.T) {
	t.Parallel()

	e, h := rebaseRepo(t)
	ctx := context.Background()
	stagedFix(e)

	if err := e.operations.Fixup(ctx, e.root, h[1], h[3], false); err != nil {
		t.Fatal(err)
	}

	// Dezelfde berichten, geen fixup!-commit, en de verbetering zit in de commit "two".
	if got := e.messages(); !slices.Equal(got, []string{"one", "two", "three", "four"}) {
		t.Errorf("messages = %v", got)
	}
	out, err := git.NewRunner().Read(ctx, e.dir, "show", "HEAD~2:two.txt")
	if err != nil || string(out) != "twee\n" {
		t.Errorf("two.txt in commit two = %q, %v", out, err)
	}
	if e.rev("HEAD") == h[3] {
		t.Error("HEAD is not rewritten")
	}

	// Wat niet gestaged was, blijft in de werkmap staan, en er is niets meer gestaged.
	e.assertContent("four.txt", "vier, nog niet klaar\n")
	if staged := e.staged(); len(staged) != 0 {
		t.Errorf("staged after the fixup = %v", staged)
	}
	e.assertNoOperation()
}

func TestFixupCanBeUndoneWithTheChangeStagedAgain(t *testing.T) {
	t.Parallel()

	e, h := rebaseRepo(t)
	ctx := context.Background()
	stagedFix(e)

	if err := e.operations.Fixup(ctx, e.root, h[1], h[3], false); err != nil {
		t.Fatal(err)
	}

	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoFixup || items[0].Blocked != "" {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}

	if e.rev("HEAD") != h[3] {
		t.Error("HEAD is not back where it was")
	}
	if staged := e.staged(); !slices.Equal(staged, []string{"two.txt"}) {
		t.Errorf("staged after undo = %v, want two.txt", staged)
	}
	e.assertContent("two.txt", "twee\n")
	e.assertContent("four.txt", "vier, nog niet klaar\n")
}

func TestFixupRefusals(t *testing.T) {
	t.Parallel()

	e, h := rebaseRepo(t)
	ctx := context.Background()

	// Niets gestaged.
	assertCode(t, e.operations.Fixup(ctx, e.root, h[1], h[3], false), CodeNothingToCommit)

	stagedFix(e)
	// De branch is verschoven sinds het plan.
	assertCode(t, e.operations.Fixup(ctx, e.root, h[1], h[2], false), CodeRebaseStale)
	// Een commit die niet bestaat.
	assertCode(t, e.operations.Fixup(ctx, e.root, strings.Repeat("a", 40), h[3], false), CodeInvalidArgument)

	// "two" staat al op de remote: herschrijven vraagt toestemming.
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.git("update-ref", "refs/remotes/origin/main", h[1])
	assertCode(t, e.operations.Fixup(ctx, e.root, h[1], h[3], false), CodePushedCommits)
	if e.rev("HEAD") != h[3] || !slices.Equal(e.staged(), []string{"two.txt"}) {
		t.Error("a refused fixup must change nothing")
	}

	if err := e.operations.Fixup(ctx, e.root, h[1], h[3], true); err != nil {
		t.Fatal(err)
	}
}

func TestFixupStopsForConflictsAndLeavesTheFixupCommitWhenAborted(t *testing.T) {
	t.Parallel()

	e, h := rebaseRepo(t)
	ctx := context.Background()
	// Een latere commit verandert dezelfde regel van two.txt als de verbetering.
	e.commit("two.txt", "zwei\n")
	head := e.rev("HEAD")
	e.write("two.txt", "twee\n")
	e.git("add", "two.txt")

	assertCode(t, e.operations.Fixup(ctx, e.root, h[1], head, false), CodeConflict)

	status, err := e.changes.Status(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Operation.Kind != OperationRebase {
		t.Fatalf("operation = %q, want a rebase that waits for the conflict", status.Operation.Kind)
	}

	if err := e.operations.Abort(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	// Afbreken zet de branch terug zoals vlak na de fixup!-commit: de verbetering is niet kwijt.
	if got := e.messages(); got[len(got)-1] != "fixup! two" {
		t.Errorf("last message = %q, want the fixup! commit", got[len(got)-1])
	}
}
