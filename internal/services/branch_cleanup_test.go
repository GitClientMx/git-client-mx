package services

import (
	"context"
	"slices"
	"testing"
)

// cleanupRepo maakt main met een commit en vier branches: merged (al in main), gone (remote weg, met een eigen
// commit), goneSafe (remote weg, maar de commit zit in main) en work (niet gemerged, remote bestaat nog).
func cleanupRepo(t *testing.T) *env {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("branch", "merged")

	e.git("switch", "--quiet", "-c", "gone")
	e.commit("gone.txt", "alleen hier\n")
	e.git("switch", "--quiet", "main")

	e.git("branch", "goneSafe")
	e.git("switch", "--quiet", "-c", "work")
	e.commit("work.txt", "werk\n")
	e.git("switch", "--quiet", "main")

	// Zonder netwerk: een remote is alleen configuratie, en de remote branches zetten we zelf.
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.git("update-ref", "refs/remotes/origin/work", "work")
	for _, name := range []string{"gone", "goneSafe"} {
		e.git("config", "branch."+name+".remote", "origin")
		e.git("config", "branch."+name+".merge", "refs/heads/"+name)
	}
	e.git("config", "branch.work.remote", "origin")
	e.git("config", "branch.work.merge", "refs/heads/work")

	return e
}

func cleanupNames(plan CleanupPlan) []string {
	names := make([]string, 0, len(plan.Branches))
	for _, b := range plan.Branches {
		names = append(names, b.Name)
	}
	slices.Sort(names)

	return names
}

func TestCleanupPlanGroupsMergedAndGoneBranchesAndFlagsWhatWouldBeLost(t *testing.T) {
	t.Parallel()

	e := cleanupRepo(t)
	service := NewBranchService(e.workspace)

	plan, err := service.CleanupPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Base != "main" || !slices.Equal(cleanupNames(plan), []string{"gone", "goneSafe", "merged"}) {
		t.Fatalf("plan = %+v, want merged, gone and goneSafe (not work: the remote still has it)", plan)
	}
	byName := map[string]CleanupBranch{}
	for _, b := range plan.Branches {
		byName[b.Name] = b
	}

	if m := byName["merged"]; !slices.Equal(m.Reasons, []string{CleanupMerged}) || !m.Safe || m.Unique != 0 {
		t.Errorf("merged = %+v", m)
	}
	// Remote weg en alles al in main: veilig. Remote weg met een eigen commit: niet vooraf aangevinkt.
	if g := byName["goneSafe"]; !slices.Contains(g.Reasons, CleanupGone) || !slices.Contains(g.Reasons, CleanupMerged) || !g.Safe {
		t.Errorf("goneSafe = %+v", g)
	}
	if g := byName["gone"]; !slices.Equal(g.Reasons, []string{CleanupGone}) || g.Safe || g.Unique != 1 || g.Subject != "commit gone.txt" {
		t.Errorf("gone = %+v, want one commit only here and not safe", g)
	}
}

func TestCleanupPlanSkipsTheCurrentBranchAndBranchesInWorktrees(t *testing.T) {
	t.Parallel()

	e := cleanupRepo(t)
	worktree := t.TempDir() + "/wt"
	e.git("worktree", "add", "--quiet", worktree, "merged")
	service := NewBranchService(e.workspace)

	plan, err := service.CleanupPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if slices.Contains(cleanupNames(plan), "merged") || plan.InWorktrees != 1 {
		t.Errorf("plan = %v, in worktrees %d: merged is checked out in a worktree", cleanupNames(plan), plan.InWorktrees)
	}
	if slices.Contains(cleanupNames(plan), "main") {
		t.Error("the current branch must not be offered")
	}
}

func TestDeleteBranchesRemovesTheChosenOnesAndKeepsGoingAfterAFailure(t *testing.T) {
	t.Parallel()

	e := cleanupRepo(t)
	service := NewBranchService(e.workspace)
	ctx := context.Background()

	result, err := service.DeleteBranches(ctx, e.root, []string{"merged", "gone", "bestaat-niet", "main"})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(result.Deleted, []string{"merged", "gone"}) {
		t.Errorf("deleted = %v", result.Deleted)
	}
	if len(result.Failed) != 2 || result.Failed[0].Name != "bestaat-niet" || result.Failed[1].Name != "main" {
		t.Errorf("failed = %+v, want the unknown branch and the current one", result.Failed)
	}

	// Elke weggehaalde branch heeft zijn eigen Ongedaan maken.
	items, err := e.undo.List(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	deletions := 0
	for _, item := range items {
		if item.Kind == UndoDeleteBranch {
			deletions++
		}
	}
	if deletions != 2 {
		t.Errorf("%d undo records for deleted branches, want 2: %+v", deletions, items)
	}

	// De branch met een eigen commit is terug te halen.
	for _, item := range items {
		if item.Kind == UndoDeleteBranch && item.Title == `Deleted branch "gone"` {
			if err := e.undo.Undo(ctx, e.root, item.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if list, err := service.List(ctx, e.root); err != nil || !slices.ContainsFunc(list.Branches, func(b BranchInfo) bool { return !b.Remote && b.Name == "gone" }) {
		t.Errorf("gone is not back: %v", err)
	}
}
