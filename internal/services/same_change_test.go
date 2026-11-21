package services

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// sameChangeRepo maakt main met een commit, en laat main daarna verder lopen, zodat een cherry-pick of een
// rebase een andere hash geeft. Het zet geen remote: alleen wat de tests zelf toevoegen telt.
func sameChangeRepo(t *testing.T) *env {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	return e
}

func cleanupByName(t *testing.T, e *env) map[string]CleanupBranch {
	t.Helper()

	plan, err := NewBranchService(e.workspace).CleanupPlan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]CleanupBranch{}
	for _, b := range plan.Branches {
		byName[b.Name] = b
	}

	return byName
}

// markGone doet alsof de remote branch van name is verwijderd.
func (e *env) markGone(names ...string) {
	e.t.Helper()

	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	for _, name := range names {
		e.git("config", "branch."+name+".remote", "origin")
		e.git("config", "branch."+name+".merge", "refs/heads/"+name)
	}
}

func TestCleanupPlanRecognisesACherryPickedBranchAsSafe(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "picked")
	e.commit("p.txt", "gekozen\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("cherry-pick", "picked")

	byName := cleanupByName(t, e)

	picked, ok := byName["picked"]
	if !ok {
		t.Fatalf("plan = %v, want picked: its change is in main under another hash", byName)
	}
	if !slices.Equal(picked.Reasons, []string{CleanupSameChange}) || !picked.Safe || picked.SameFiles {
		t.Errorf("picked = %+v, want same-change and safe", picked)
	}
}

func TestCleanupPlanRecognisesARebasedBranchAsSafe(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "old")
	e.commit("o1.txt", "een\n")
	e.commit("o2.txt", "twee\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("switch", "--quiet", "-c", "rebased", "old")
	e.git("rebase", "--quiet", "main")
	e.git("switch", "--quiet", "main")
	e.git("merge", "--quiet", "--ff-only", "rebased")

	byName := cleanupByName(t, e)

	if r := byName["rebased"]; !slices.Equal(r.Reasons, []string{CleanupMerged}) {
		t.Errorf("rebased = %+v, want merged (it is an ancestor)", r)
	}
	if o := byName["old"]; !slices.Equal(o.Reasons, []string{CleanupSameChange}) || !o.Safe {
		t.Errorf("old = %+v, want same-change and safe: both commits are in main after the rebase", o)
	}
}

func TestCleanupPlanDoesNotCallAPartlyPickedBranchSafe(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "partial")
	e.commit("p1.txt", "een\n")
	first := e.rev("HEAD")
	e.commit("p2.txt", "twee\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("cherry-pick", first)
	e.markGone("partial")

	partial, ok := cleanupByName(t, e)["partial"]
	if !ok {
		t.Fatal("partial is gone on the remote: it belongs in the plan")
	}
	if slices.Contains(partial.Reasons, CleanupSameChange) || partial.Safe || partial.Unique != 2 {
		t.Errorf("partial = %+v, want only gone, unsafe, with p2.txt not in main", partial)
	}
}

func TestCleanupPlanLeavesABranchWithADifferentChangeToTheSameFile(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "other")
	e.commit("a.txt", "een\ntwee\n")
	e.git("switch", "--quiet", "main")
	e.commit("a.txt", "een\ndrie\n")
	e.markGone("other")

	other := cleanupByName(t, e)["other"]
	if slices.Contains(other.Reasons, CleanupSameChange) || other.Safe {
		t.Errorf("other = %+v: a different change to the same file is not the same change", other)
	}
}

func TestCleanupPlanDoesNotTrustCherryWhenTheBranchHasAMerge(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "side")
	e.commit("s.txt", "kant\n")
	e.git("switch", "--quiet", "-c", "withmerge", "main")
	e.commit("w.txt", "werk\n")
	e.git("merge", "--quiet", "--no-ff", "-m", "merge side", "side")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	// Elke gewone commit van de branch staat ook onder een andere hash in main; de merge zelf niet.
	e.git("cherry-pick", "side")
	e.git("cherry-pick", "withmerge^")
	e.markGone("withmerge")

	branch := cleanupByName(t, e)["withmerge"]
	if slices.Contains(branch.Reasons, CleanupSameChange) || branch.Safe {
		t.Errorf("withmerge = %+v: git cherry skips merge commits, so it proves nothing here", branch)
	}
}

func TestCleanupPlanHintsAtASquashMergeWithoutCallingItSafe(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "feature")
	e.commit("f1.txt", "een\n")
	e.commit("f2.txt", "twee\n")
	e.git("switch", "--quiet", "main")
	e.git("merge", "--quiet", "--squash", "feature")
	e.git("commit", "--quiet", "-m", "Feature (squash)")
	e.markGone("feature")

	feature, ok := cleanupByName(t, e)["feature"]
	if !ok {
		t.Fatal("feature is gone on the remote: it belongs in the plan")
	}
	if slices.Contains(feature.Reasons, CleanupSameChange) || feature.Safe || !feature.SameFiles || feature.Unique != 2 {
		t.Errorf("feature = %+v, want no exact match, the same files, and not safe", feature)
	}
}

func TestTwinsFindsTheCherryPickAndTheRebasedCommit(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "picked")
	e.commit("p.txt", "gekozen\n")
	original := e.rev("HEAD")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("cherry-pick", "picked")
	copied := e.rev("HEAD")

	service := NewTwinService(e.workspace)
	twins, err := service.Twins(context.Background(), e.root, original)
	if err != nil {
		t.Fatal(err)
	}
	if len(twins) != 1 || twins[0].Hash != copied || twins[0].Subject != "commit p.txt" || !slices.Equal(twins[0].Refs, []string{"main"}) {
		t.Fatalf("twins of the original = %+v, want the cherry-pick %s on main", twins, copied)
	}

	back, err := service.Twins(context.Background(), e.root, copied)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0].Hash != original || !slices.Equal(back[0].Refs, []string{"picked"}) {
		t.Errorf("twins of the cherry-pick = %+v, want the original on picked", back)
	}

	// Een gewone commit zonder kopie heeft geen tweeling.
	none, err := service.Twins(context.Background(), e.root, e.rev("HEAD~1"))
	if err != nil || len(none) != 0 {
		t.Errorf("twins of an ordinary commit = %+v, %v", none, err)
	}
}

func TestTwinsIgnoresADifferentChangeAndMergeCommits(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "side")
	e.commit("s.txt", "kant\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("merge", "--quiet", "--no-ff", "-m", "merge side", "side")

	service := NewTwinService(e.workspace)
	twins, err := service.Twins(context.Background(), e.root, e.rev("HEAD"))
	if err != nil || len(twins) != 0 {
		t.Errorf("twins of a merge = %+v, %v, want none", twins, err)
	}

	if _, err := service.Twins(context.Background(), e.root, "--output=x"); err == nil || !strings.Contains(err.Error(), "hash") {
		t.Errorf("an argument that is not a hash must be refused, got %v", err)
	}
}
