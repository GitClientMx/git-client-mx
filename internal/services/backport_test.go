package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// backportRepo maakt main met a.txt, een tak release/1.4 daarvan, en laat main daarna een fix krijgen. Het
// geeft de service en de hash van de fix.
func backportRepo(t *testing.T) (*env, *BackportService, string) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("branch", "release/1.4")
	e.commit("fix.txt", "de fix\n")

	service := NewBackportService(e.workspace)
	service.trials = t.TempDir()

	return e, service, e.rev("HEAD")
}

// assertNoBackportLeftovers controleert dat er geen branch backport/... en geen extra worktree is.
func assertNoBackportLeftovers(t *testing.T, e *env, service *BackportService) {
	t.Helper()

	branches, err := e.workspace.git.Branches(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches {
		if strings.HasPrefix(b.Name, "backport/") {
			t.Errorf("branch %s left behind", b.Name)
		}
	}

	worktrees, err := e.workspace.git.Worktrees(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(worktrees) != 1 {
		t.Errorf("worktrees = %d, want only the main one", len(worktrees))
	}

	if entries, err := os.ReadDir(service.trials); err == nil && len(entries) > 0 {
		t.Errorf("trial folder not empty: %v", entries)
	}
}

func TestBackportCleanMakesABranchAndTouchesNothingElse(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	releaseBefore := e.rev("release/1.4")
	mainBefore := e.rev("main")

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"})
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != BackportClean || result.Branch != "backport/release/1.4/fix" || !slices.Equal(result.Picked, []string{fix}) {
		t.Fatalf("result = %+v, want a clean backport/release/1.4/fix", result)
	}
	if got := e.rev("release/1.4"); got != releaseBefore {
		t.Errorf("release/1.4 moved from %s to %s: a backport must never change the target", releaseBefore, got)
	}
	if got := e.rev("main"); got != mainBefore {
		t.Errorf("main moved to %s", got)
	}
	if got := e.rev("backport/release/1.4/fix^"); got != releaseBefore {
		t.Errorf("the backport branch starts at %s, want the target %s", got, releaseBefore)
	}

	message := e.show("backport/release/1.4/fix:fix.txt")
	if message != "de fix\n" {
		t.Errorf("fix.txt on the branch = %q", message)
	}
	out, err := e.workspace.git.Read(context.Background(), e.dir, "log", "-1", "--format=%B", "backport/release/1.4/fix")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "(cherry picked from commit "+fix+")") {
		t.Errorf("message = %q, want a reference to the origin (-x)", out)
	}

	// De werkmap van de gebruiker: nog op main, schoon, met zijn eigen bestanden.
	head, err := e.workspace.git.Head(context.Background(), e.dir)
	if err != nil || head.Branch != "main" {
		t.Errorf("head = %+v (%v), want main", head, err)
	}
	e.assertContent("fix.txt", "de fix\n")
	assertNoBackportLeftovers2(t, e, service)
}

// assertNoBackportLeftovers2 is als assertNoBackportLeftovers, maar staat een backport-branch toe.
func assertNoBackportLeftovers2(t *testing.T, e *env, service *BackportService) {
	t.Helper()

	worktrees, err := e.workspace.git.Worktrees(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(worktrees) != 1 {
		t.Errorf("worktrees = %d, want only the main one", len(worktrees))
	}
	if entries, err := os.ReadDir(service.trials); err == nil && len(entries) > 0 {
		t.Errorf("trial folder not empty: %v", entries)
	}
}

func TestBackportCleanCanBeUndone(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)

	if _, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"}); err != nil {
		t.Fatal(err)
	}
	if e.rev("backport/release/1.4/fix") == "" {
		t.Fatal("no backport branch")
	}

	e.undoFirst(UndoBackport)

	if e.rev("backport/release/1.4/fix") != "" {
		t.Error("the backport branch is still there after Undo")
	}
}

func TestBackportUndoIsBlockedOnceTheBranchMovedOn(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)

	if _, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"}); err != nil {
		t.Fatal(err)
	}
	e.git("branch", "-f", "backport/release/1.4/fix", "main~1")

	items, err := e.undo.List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 || items[0].Kind != UndoBackport || items[0].Blocked != BlockedHeadMoved {
		t.Errorf("undo list = %+v, want the backport blocked: the branch moved on", items)
	}
}

func TestBackportConflictReportsFilesAndLeavesNothing(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("branch", "release/1.4")
	e.commit("a.txt", "main\n")
	fix := e.rev("HEAD")
	e.git("switch", "--quiet", "release/1.4")
	e.commit("a.txt", "release\n")
	e.git("switch", "--quiet", "main")
	releaseBefore := e.rev("release/1.4")

	service := NewBackportService(e.workspace)
	service.trials = t.TempDir()

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}})
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != BackportConflict || result.FailedCommit != fix || !slices.Equal(result.Files, []string{"a.txt"}) {
		t.Fatalf("result = %+v, want a conflict in a.txt on %s", result, fix)
	}
	if e.rev("release/1.4") != releaseBefore {
		t.Error("the target moved")
	}
	assertNoBackportLeftovers(t, e, service)
	e.assertContent("a.txt", "main\n")
}

func TestBackportAlreadyThereDoesNothing(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)

	// Onder een andere hash: een cherry-pick in de doeltak zelf.
	e.git("switch", "--quiet", "release/1.4")
	e.git("cherry-pick", fix)
	e.git("switch", "--quiet", "main")

	check, err := service.Check(context.Background(), e.root, "release/1.4", []string{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Commits) != 1 || !check.Commits[0].AlreadyThere || !slices.Contains(check.Commits[0].Refs, "main") {
		t.Errorf("check = %+v, want already there and contained in main", check)
	}

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != BackportAlready || result.Branch != "" || !slices.Equal(result.Skipped, []string{fix}) {
		t.Errorf("result = %+v, want already, nothing made", result)
	}
	assertNoBackportLeftovers(t, e, service)
}

func TestBackportAncestorIsAlreadyThere(t *testing.T) {
	t.Parallel()

	e, service, _ := backportRepo(t)
	base := e.rev("release/1.4")

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "main", Commits: []string{base}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != BackportAlready {
		t.Errorf("status = %s, want already: the commit is an ancestor of the target", result.Status)
	}
}

func TestBackportSkipsWhatIsThereAndPicksTheRest(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	e.commit("second.txt", "twee\n")
	second := e.rev("HEAD")

	e.git("switch", "--quiet", "release/1.4")
	e.git("cherry-pick", fix)
	e.git("switch", "--quiet", "main")

	result, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix, second}, Name: "both"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != BackportClean || !slices.Equal(result.Picked, []string{second}) || !slices.Equal(result.Skipped, []string{fix}) {
		t.Errorf("result = %+v, want only the second commit picked", result)
	}
}

func TestBackportRefusesBadInput(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	ctx := context.Background()

	for name, req := range map[string]BackportRequest{
		"no commits":      {Target: "release/1.4"},
		"unknown target":  {Target: "nope", Commits: []string{fix}},
		"option as hash":  {Target: "release/1.4", Commits: []string{"--help"}},
		"bad branch name": {Target: "release/1.4", Commits: []string{fix}, Name: "a b"},
		"leading dash":    {Target: "release/1.4", Commits: []string{fix}, Name: "-x"},
	} {
		if _, err := service.Run(ctx, e.root, req); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	assertNoBackportLeftovers(t, e, service)
}

func TestBackportRefusesAnExistingBranchName(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	req := BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"}

	if _, err := service.Run(context.Background(), e.root, req); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Run(context.Background(), e.root, req); err == nil {
		t.Error("a second backport with the same name should be refused")
	}
}

func TestBackportTargetsListsReleaseBranchesFirstAndSkipsBackports(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	e.git("branch", "feature")

	if _, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"}); err != nil {
		t.Fatal(err)
	}

	targets, err := service.Targets(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, target := range targets {
		names = append(names, target.Name)
	}
	if !slices.Equal(names, []string{"release/1.4", "feature", "main"}) {
		t.Errorf("targets = %v, want release/1.4 first and no backport branch", names)
	}
}

func TestBackportWithDirtyWorkingTreeLeavesItAlone(t *testing.T) {
	t.Parallel()

	e, service, fix := backportRepo(t)
	e.write("fix.txt", "mijn eigen wijziging\n")
	e.write("losse.txt", "niet gevolgd\n")

	if _, err := service.Run(context.Background(), e.root, BackportRequest{Target: "release/1.4", Commits: []string{fix}, Name: "fix"}); err != nil {
		t.Fatal(err)
	}

	e.assertContent("fix.txt", "mijn eigen wijziging\n")
	e.assertContent("losse.txt", "niet gevolgd\n")
	if _, err := os.Stat(filepath.Join(e.dir, "a.txt")); err != nil {
		t.Error(err)
	}
}
