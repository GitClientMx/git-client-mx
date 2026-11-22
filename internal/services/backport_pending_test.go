package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

// conflictRepo maakt main met a.txt, release/1.4 die a.txt anders wijzigt, en een fix op main die in a.txt
// botst, gevolgd door een tweede fix in b.txt. Het geeft de service en de hashes van beide fixes.
func conflictRepo(t *testing.T) (*env, *BackportService, string, string) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("branch", "release/1.4")
	e.commit("a.txt", "main\n")
	first := e.rev("HEAD")
	e.commit("b.txt", "tweede\n")
	second := e.rev("HEAD")
	e.git("switch", "--quiet", "release/1.4")
	e.commit("a.txt", "release\n")
	e.git("switch", "--quiet", "main")

	service := NewBackportService(e.workspace)
	service.trials = t.TempDir()

	return e, service, first, second
}

// inWorktree draait git in de wegwerp-worktree.
func inWorktree(t *testing.T, dir string, args ...string) {
	t.Helper()

	if _, err := git.NewRunner().Run(context.Background(), dir, args...); err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
}

func TestBackportConflictKeepsTheWorktreeForTheMergeEditor(t *testing.T) {
	t.Parallel()

	e, service, first, _ := conflictRepo(t)
	releaseBefore := e.rev("release/1.4")

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != BackportConflict || result.FailedCommit != first || !slices.Equal(result.Files, []string{"a.txt"}) {
		t.Fatalf("result = %+v, want a conflict in a.txt on %s", result, first)
	}
	if result.Branch != "backport/release/1.4/fix" || result.Worktree == "" {
		t.Fatalf("result = %+v, want the branch and the worktree to be reported", result)
	}
	if _, err := os.Stat(result.Worktree); err != nil {
		t.Errorf("the worktree is gone: %v", err)
	}
	if e.rev("release/1.4") != releaseBefore {
		t.Error("the target moved")
	}
	e.assertContent("a.txt", "main\n")

	op, err := e.workspace.git.Operation(context.Background(), result.Worktree)
	if err != nil || op.Kind != git.OperationCherryPick {
		t.Errorf("operation in the worktree = %+v, %v, want a cherry-pick halfway", op, err)
	}

	pending, err := service.Pending(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].State != BackportPendingConflict || pending[0].Target != "release/1.4" ||
		pending[0].Branch != result.Branch || !slices.Equal(pending[0].Files, []string{"a.txt"}) {
		t.Errorf("pending = %+v, want one backport in conflict", pending)
	}
}

func TestBackportContinueAfterResolvingFinishesTheWholeSequence(t *testing.T) {
	t.Parallel()

	e, service, first, second := conflictRepo(t)

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first, second}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != BackportConflict || result.FailedCommit != first {
		t.Fatalf("result = %+v, want a conflict on the first commit", result)
	}

	// De gebruiker opent de worktree als tab en lost het conflict op met de merge-editor; Continue is die van
	// de gewone bewerkingsbalk.
	dir := result.Worktree
	e.workspace.add(dir)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("opgelost\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inWorktree(t, dir, "add", "a.txt")

	if err := NewOperationService(e.workspace).Continue(context.Background(), dir); err != nil {
		t.Fatal(err)
	}

	pending, err := service.Pending(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].State != BackportPendingReady {
		t.Fatalf("pending = %+v, want the backport ready to finish", pending)
	}

	e.workspace.remove(dir)
	if err := service.Finish(context.Background(), e.root, dir); err != nil {
		t.Fatal(err)
	}

	assertNoBackportLeftovers2(t, e, service)
	if got := e.show(result.Branch + ":a.txt"); got != "opgelost\n" {
		t.Errorf("a.txt on the branch = %q, want the resolution", got)
	}
	if got := e.show(result.Branch + ":b.txt"); got != "tweede\n" {
		t.Errorf("b.txt on the branch = %q: git did not carry on with the rest of the sequence", got)
	}
	if message := e.show(result.Branch); message == "" {
		t.Error("no commit on the branch")
	}
	if e.rev(result.Branch+"~2") != e.rev("release/1.4") {
		t.Error("the branch is not two commits on top of the target")
	}

	e.undoFirst(UndoBackport)

	if e.rev(result.Branch) != "" {
		t.Error("the branch is still there after Undo")
	}
}

func TestBackportAbortRemovesWorktreeAndBranch(t *testing.T) {
	t.Parallel()

	e, service, first, _ := conflictRepo(t)
	releaseBefore := e.rev("release/1.4")

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	// Ook als de tab nog open is: de frontend sluit hem, de backend ruimt op.
	e.workspace.add(result.Worktree)
	e.workspace.remove(result.Worktree)

	if err := service.Abort(context.Background(), e.root, result.Worktree); err != nil {
		t.Fatal(err)
	}

	assertNoBackportLeftovers(t, e, service)
	if e.rev("release/1.4") != releaseBefore {
		t.Error("the target moved")
	}
	e.assertContent("a.txt", "main\n")

	pending, err := service.Pending(context.Background(), e.root)
	if err != nil || len(pending) != 0 {
		t.Errorf("pending = %+v, %v, want none", pending, err)
	}
}

func TestBackportAbortAfterTheCherryPickWasAbortedInTheTab(t *testing.T) {
	t.Parallel()

	e, service, first, _ := conflictRepo(t)

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}
	inWorktree(t, result.Worktree, "cherry-pick", "--abort")

	pending, err := service.Pending(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].State != BackportPendingReady {
		t.Fatalf("pending = %+v, want a worktree with nothing running", pending)
	}
	if err := service.Finish(context.Background(), e.root, result.Worktree); err != nil {
		// Een lege branch afronden mag; de test gaat om opruimen.
		t.Logf("finish: %v", err)
	}
	if err := service.Abort(context.Background(), e.root, result.Worktree); err != nil {
		// Na Finish is hij al weg.
		t.Logf("abort: %v", err)
	}
}

func TestBackportFinishRefusesWhileTheCherryPickRuns(t *testing.T) {
	t.Parallel()

	e, service, first, _ := conflictRepo(t)

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	if err := service.Finish(context.Background(), e.root, result.Worktree); err == nil {
		t.Error("Finish worked with the cherry-pick still halfway")
	}
	if _, err := os.Stat(result.Worktree); err != nil {
		t.Errorf("the worktree is gone: %v", err)
	}
}

func TestBackportLeftoverSurvivesARestartAndIsNeverRemovedSilently(t *testing.T) {
	t.Parallel()

	e, service, first, _ := conflictRepo(t)

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{first}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	// Een dag later, in een nieuw proces: de opruiming van oude proeven laat de backport staan.
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(result.Worktree, old, old); err != nil {
		t.Fatal(err)
	}
	if removed := removeStaleTrials(e.workspace.git, service.trials); removed != 0 {
		t.Errorf("removeStaleTrials removed %d, want 0: a backport waits for the user", removed)
	}

	restarted := NewBackportService(e.workspace)
	restarted.trials = service.trials

	pending, err := restarted.Pending(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].State != BackportPendingConflict {
		t.Fatalf("pending after the restart = %+v, want the backport in conflict", pending)
	}

	if err := restarted.Abort(context.Background(), e.root, pending[0].Worktree); err != nil {
		t.Fatal(err)
	}
	assertNoBackportLeftovers(t, e, restarted)
}

func TestBackportStaleCleanupStillRemovesAnEmptyBackportFolder(t *testing.T) {
	t.Parallel()

	e, service, _, _ := conflictRepo(t)

	dir := filepath.Join(service.trials, backportDirPrefix+"abc")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}

	if removed := removeStaleTrials(e.workspace.git, service.trials); removed != 1 {
		t.Errorf("removeStaleTrials removed %d, want the folder without a worktree", removed)
	}
}

func TestBackportAbortRefusesAPathThatIsNoBackport(t *testing.T) {
	t.Parallel()

	e, service, _, _ := conflictRepo(t)

	for _, path := range []string{e.dir, filepath.Join(service.trials, "x"), t.TempDir()} {
		if err := service.Abort(context.Background(), e.root, path); err == nil {
			t.Errorf("Abort(%s) worked: only a pending backport may be removed", path)
		}
		if err := service.Finish(context.Background(), e.root, path); err == nil {
			t.Errorf("Finish(%s) worked", path)
		}
	}
	if _, err := os.Stat(e.dir); err != nil {
		t.Fatal("the user's working tree is gone")
	}
}

func TestBackportSequenceSkipsAnEmptyStepAndPicksTheRest(t *testing.T) {
	t.Parallel()

	// De doeltak heeft de wijziging van one al, samen met een tweede wijziging verderop: een andere patch-id,
	// dus git cherry ziet het niet, maar de pick wordt leeg.
	e := openRepo(t)
	e.commit("a.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	e.git("branch", "release/1.4")
	e.commit("a.txt", "x\n2\n3\n4\n5\n6\n7\n8\n9\n")
	one := e.rev("HEAD")
	e.commit("y.txt", "y\n")
	two := e.rev("HEAD")
	e.git("switch", "--quiet", "release/1.4")
	e.commit("a.txt", "x\n2\n3\n4\n5\n6\n7\n8\nnegen\n")
	e.git("switch", "--quiet", "main")

	service := NewBackportService(e.workspace)
	service.trials = t.TempDir()

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{one, two}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != BackportClean || !slices.Equal(result.Picked, []string{two}) || !slices.Equal(result.Skipped, []string{one}) {
		t.Fatalf("result = %+v, want only %s picked and %s skipped", result, two, one)
	}
	assertNoBackportLeftovers2(t, e, service)
}
