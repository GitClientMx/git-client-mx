package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// runInOut geeft de uitvoer van git in dir, zonder de regeleinden aan het eind.
func runInOut(t *testing.T, dir string, args ...string) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// squashedChain maakt agent a met een commit en agent b daarbovenop met twee eigen commits, en laat a op main landen als
// squash-merge: zijn tip is dan geen voorganger van main, en b blijft geblokkeerd.
func squashedChain(t *testing.T, w *worktreeEnv) (a, b string) {
	t.Helper()

	a, b = chain(t, w)
	w.commitIn(b, "b2.txt", "nog van b\n")
	w.git("merge", "--squash", "agent/a")
	w.git("commit", "--quiet", "-m", "squash a")

	return a, b
}

func (w *worktreeEnv) plan(path string) ChainRebasePlan {
	w.t.Helper()

	plan, err := w.service.ChainRebasePlan(context.Background(), w.root, path)
	if err != nil {
		w.t.Fatal(err)
	}

	return plan
}

func TestChainRebasePlanListsOnlyTheOwnCommits(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, b := squashedChain(t, w)
	plan := w.plan(b)

	if plan.Branch != "agent/b" || plan.Parent != "agent/a" || plan.Base != "main" {
		t.Errorf("plan = %+v", plan)
	}
	if plan.Head != runInOut(t, b, "rev-parse", "HEAD") {
		t.Errorf("Head = %s", plan.Head)
	}
	if plan.Blockers == nil || len(plan.Blockers) != 0 {
		t.Errorf("Blockers = %#v, want empty", plan.Blockers)
	}
	var subjects []string
	for _, c := range plan.Commits {
		subjects = append(subjects, c.Subject)
		if c.Pushed {
			t.Errorf("%s is not pushed", c.Hash)
		}
	}
	if want := []string{"commit b.txt", "commit b2.txt"}; !slices.Equal(subjects, want) {
		t.Errorf("commits = %v, want %v", subjects, want)
	}
}

func TestChainRebaseReplaysTheAgentOnTheBaseAndClearsTheChain(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, b := squashedChain(t, w)
	ctx := context.Background()

	// Eerst geblokkeerd.
	assertCode(t, w.service.requireParentMerged(ctx, w.root, "agent/b"), CodeParentNotMerged)

	plan := w.plan(b)
	if err := w.service.ChainRebase(ctx, w.root, b, plan.Head, false); err != nil {
		t.Fatal(err)
	}

	main := w.rev("main")
	if got := runInOut(t, b, "rev-parse", "HEAD~2"); got != main {
		t.Errorf("b starts at %s, want main %s", got, main)
	}
	if log := runInOut(t, b, "log", "--format=%s", main+"..HEAD"); log != "commit b2.txt\ncommit b.txt" {
		t.Errorf("own commits = %q", log)
	}
	if _, err := os.Stat(filepath.Join(b, "b2.txt")); err != nil {
		t.Error(err)
	}

	parents, _ := w.service.parents.AgentParents(w.root)
	if parents["agent/b"] != "" {
		t.Errorf("chain = %v, want cleared", parents)
	}
	if err := w.service.requireParentMerged(ctx, w.root, "agent/b"); err != nil {
		t.Errorf("requireParentMerged = %v", err)
	}
	if b := findWorktree(t, w.list(), "b"); b.Parent != "" || b.ParentPending {
		t.Errorf("b = %+v", b)
	}
	// Zonder ouder is er niets meer te doen.
	if _, err := w.service.ChainRebasePlan(ctx, w.root, b2(w)); err == nil {
		t.Error("a plan without a parent must fail")
	} else {
		assertCode(t, err, CodeNotFound)
	}
}

// b2 is het pad van agent b.
func b2(w *worktreeEnv) string {
	for _, wt := range w.list().Worktrees {
		if wt.Branch == "agent/b" {
			return wt.Path
		}
	}

	return ""
}

func TestChainRebaseBlockers(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("dirty worktree", func(t *testing.T) {
		t.Parallel()

		w := newWorktreeEnv(t)
		_, b := squashedChain(t, w)
		if err := os.WriteFile(filepath.Join(b, "b.txt"), []byte("gewijzigd\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		plan := w.plan(b)
		if len(plan.Blockers) != 1 || !strings.Contains(plan.Blockers[0], "uncommitted") {
			t.Fatalf("Blockers = %v", plan.Blockers)
		}
		assertCode(t, w.service.ChainRebase(ctx, w.root, b, plan.Head, false), CodeUnsupported)
	})

	t.Run("parent already in the base", func(t *testing.T) {
		t.Parallel()

		w := newWorktreeEnv(t)
		_, b := chain(t, w)
		w.git("merge", "--quiet", "--no-ff", "-m", "merge a", "agent/a")
		plan := w.plan(b)
		if len(plan.Blockers) != 1 || plan.Blockers[0] != "Nothing to rebase: agent/a is already in main" {
			t.Fatalf("Blockers = %v", plan.Blockers)
		}
	})

	t.Run("merge commit in the range", func(t *testing.T) {
		t.Parallel()

		w := newWorktreeEnv(t)
		_, b := squashedChain(t, w)
		runIn(t, b, "switch", "--quiet", "-c", "side")
		w.commitIn(b, "side.txt", "zij\n")
		runIn(t, b, "switch", "--quiet", "agent/b")
		w.commitIn(b, "c.txt", "c\n")
		runIn(t, b, "merge", "--quiet", "--no-ff", "-m", "merge side", "side")

		plan := w.plan(b)
		if len(plan.Blockers) != 1 || !strings.Contains(plan.Blockers[0], "merge commit") {
			t.Fatalf("Blockers = %v", plan.Blockers)
		}
	})

	t.Run("rebase in progress", func(t *testing.T) {
		t.Parallel()

		w := newWorktreeEnv(t)
		_, b := squashedChain(t, w)
		w.commitIn(w.dir, "b.txt", "main denkt anders\n")
		plan := w.plan(b)
		if err := w.service.ChainRebase(ctx, w.root, b, plan.Head, false); err == nil {
			t.Fatal("want a conflict")
		}
		plan = w.plan(b)
		if !slices.ContainsFunc(plan.Blockers, func(s string) bool { return strings.Contains(s, "rebase is already in progress") }) {
			t.Errorf("Blockers = %v", plan.Blockers)
		}
	})

	t.Run("parent branch gone", func(t *testing.T) {
		t.Parallel()

		w := newWorktreeEnv(t)
		a, b := squashedChain(t, w)
		w.git("worktree", "remove", "--force", a)
		w.git("branch", "-D", "agent/a")
		plan := w.plan(b)
		if len(plan.Blockers) != 1 || !strings.Contains(plan.Blockers[0], "no longer exists") {
			t.Fatalf("Blockers = %v", plan.Blockers)
		}
	})
}

func TestChainRebaseRefusesAStaleHeadAndPushedCommits(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, b := squashedChain(t, w)
	ctx := context.Background()
	plan := w.plan(b)

	// De branch is verschoven sinds het plan.
	assertCode(t, w.service.ChainRebase(ctx, w.root, b, strings.Repeat("a", 40), false), CodeRebaseStale)

	// De eerste eigen commit staat al op een remote.
	w.git("remote", "add", "origin", "https://example.invalid/repo.git")
	w.git("update-ref", "refs/remotes/origin/agent/b", plan.Commits[0].Hash)
	if pushed := w.plan(b); !pushed.Commits[0].Pushed || pushed.Commits[1].Pushed {
		t.Fatalf("commits = %+v", pushed.Commits)
	}
	assertCode(t, w.service.ChainRebase(ctx, w.root, b, plan.Head, false), CodePushedCommits)
	if runInOut(t, b, "rev-parse", "HEAD") != plan.Head {
		t.Error("a refused rebase must change nothing")
	}
	if parents, _ := w.service.parents.AgentParents(w.root); parents["agent/b"] != "agent/a" {
		t.Errorf("chain = %v", parents)
	}

	if err := w.service.ChainRebase(ctx, w.root, b, plan.Head, true); err != nil {
		t.Fatal(err)
	}
	if runInOut(t, b, "rev-parse", "HEAD~2") != w.rev("main") {
		t.Error("b must sit on main")
	}
}

func TestChainRebaseStopsForConflictsAndKeepsTheChain(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, b := squashedChain(t, w)
	ctx := context.Background()
	// Main kreeg intussen een eigen b.txt: de eerste commit van b botst.
	w.commitIn(w.dir, "b.txt", "main denkt anders\n")
	plan := w.plan(b)
	if len(plan.Blockers) != 0 {
		t.Fatalf("Blockers = %v", plan.Blockers)
	}

	assertCode(t, w.service.ChainRebase(ctx, w.root, b, plan.Head, false), CodeConflict)

	if op, err := w.workspace.operation(ctx, b); err != nil || op.Kind != "rebase" {
		t.Errorf("operation = %+v, %v; the rebase must still run in the worktree", op, err)
	}
	if parents, _ := w.service.parents.AgentParents(w.root); parents["agent/b"] != "agent/a" {
		t.Errorf("chain = %v, want kept", parents)
	}
}

func TestChainRebaseNeedsAWorktreeWithAParent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	a, _ := squashedChain(t, w)
	ctx := context.Background()

	_, err := w.service.ChainRebasePlan(ctx, w.root, a)
	assertCode(t, err, CodeNotFound)
	_, err = w.service.ChainRebasePlan(ctx, w.root, t.TempDir())
	assertCode(t, err, CodeInvalidArgument)
	_, err = w.service.ChainRebasePlan(ctx, filepath.Join(t.TempDir(), "closed"), a)
	assertCode(t, err, CodeNotOpen)
}

// Na een conflict lost de gebruiker de rebase zelf op. De koppeling blijft staan (ChainRebase wist hem pas bij succes), maar de
// agent bevat de commits van zijn ouder dan niet meer: hij mag weer gemerged worden.
func TestAnAgentThatWasRebasedByHandIsNoLongerBlockedByItsParent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	_, b := squashedChain(t, w)
	ctx := context.Background()
	w.commitIn(w.dir, "b.txt", "main denkt anders\n")
	plan := w.plan(b)

	assertCode(t, w.service.ChainRebase(ctx, w.root, b, plan.Head, false), CodeConflict)
	assertCode(t, w.service.requireParentMerged(ctx, w.root, "agent/b"), CodeParentNotMerged)

	// De gebruiker lost de conflicten op en zet de rebase voort, tot hij af is.
	for range 3 {
		if op, err := w.workspace.operation(ctx, b); err != nil || op.Kind == git.OperationNone {
			break
		}
		if err := os.WriteFile(filepath.Join(b, "b.txt"), []byte("opgelost\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runInOut(t, b, "add", "b.txt")
		_, _ = git.NewRunner().Read(ctx, b, "-c", "core.editor=true", "rebase", "--continue")
	}
	if op, err := w.workspace.operation(ctx, b); err != nil || op.Kind != git.OperationNone {
		t.Fatalf("operation = %+v, %v; the rebase must be finished", op, err)
	}

	if err := w.service.requireParentMerged(ctx, w.root, "agent/b"); err != nil {
		t.Errorf("requireParentMerged = %v, want the agent to be free of its parent", err)
	}
	if b := findWorktree(t, w.list(), "b"); b.ParentPending {
		t.Errorf("b = %+v, want ParentPending false", b)
	}
}
