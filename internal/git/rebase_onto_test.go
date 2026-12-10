package git

import (
	"context"
	"errors"
	"testing"
)

func TestRebaseOntoReplaysOnlyTheOwnCommits(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "base.txt", "basis\n")
	git(t, dir, "switch", "--quiet", "-c", "first")
	commit(t, dir, "first.txt", "eerste\n")
	oldBase := trim(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "--quiet", "-c", "second")
	commit(t, dir, "second.txt", "tweede\n")
	// De eerste landt als squash op main: zijn commit is geen voorganger van main.
	git(t, dir, "switch", "--quiet", "main")
	git(t, dir, "merge", "--squash", "first")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "squash first")
	newBase := trim(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "--quiet", "second")

	if err := NewRunner().RebaseOnto(context.Background(), dir, newBase, oldBase, "second"); err != nil {
		t.Fatal(err)
	}

	if parent := trim(git(t, dir, "rev-parse", "HEAD~1")); parent != newBase {
		t.Errorf("parent = %s, want %s", parent, newBase)
	}
	if log := trim(git(t, dir, "log", "--format=%s", newBase+"..HEAD")); log != "commit second.txt" {
		t.Errorf("own commits = %q", log)
	}
}

func TestRebaseOntoRefusesBadInput(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "a.txt", "a\n")
	hash := trim(git(t, dir, "rev-parse", "HEAD"))
	r := NewRunner()
	ctx := context.Background()

	if err := r.RebaseOnto(ctx, dir, "--abort", hash, "main"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("newBase = %v", err)
	}
	if err := r.RebaseOnto(ctx, dir, hash, "main", "main"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("oldBase = %v", err)
	}
	if err := r.RebaseOnto(ctx, dir, hash, hash, "--continue"); !errors.Is(err, ErrInvalidBranchName) {
		t.Errorf("branch = %v", err)
	}
	if status := git(t, dir, "status", "--short"); trim(status) != "" {
		t.Errorf("status = %q", status)
	}
}

// rebase.updateRefs van de gebruiker neemt geen andere branches mee: de app zegt dat alleen deze branch verschuift,
// en Undo zet alleen die terug. rebase.rebaseMerges blijft voor een gewone rebase gelden (de voorvertoning houdt er
// rekening mee).
func TestRebaseLeavesOtherBranchesButKeepsMergesWhenConfigured(t *testing.T) {
	t.Parallel()

	for name, rebase := range map[string]func(dir, newBase, oldBase string) error{
		"rebase": func(dir, _, _ string) error { return NewRunner().Rebase(context.Background(), dir, "main") },
		"onto": func(dir, newBase, oldBase string) error {
			return NewRunner().RebaseOnto(context.Background(), dir, newBase, oldBase, "werk")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := newRepo(t)
			oldBase := commit(t, dir, "base.txt", "basis\n")
			git(t, dir, "switch", "--quiet", "-c", "werk")
			bottom := commit(t, dir, "een.txt", "een\n")
			git(t, dir, "branch", "onderaan")
			commit(t, dir, "twee.txt", "twee\n")
			git(t, dir, "switch", "--quiet", "main")
			newBase := commit(t, dir, "main.txt", "main\n")
			git(t, dir, "switch", "--quiet", "werk")
			git(t, dir, "config", "rebase.updateRefs", "true")

			if err := rebase(dir, newBase, oldBase); err != nil {
				t.Fatal(err)
			}

			if got := trim(git(t, dir, "rev-parse", "onderaan")); got != bottom {
				t.Errorf("onderaan verschoof mee naar %s", got)
			}
		})
	}

	t.Run("merges", func(t *testing.T) {
		t.Parallel()

		dir := newRepo(t)
		commit(t, dir, "base.txt", "basis\n")
		git(t, dir, "switch", "--quiet", "-c", "zij")
		commit(t, dir, "zij.txt", "zij\n")
		git(t, dir, "switch", "--quiet", "-c", "werk", "main")
		commit(t, dir, "werk.txt", "werk\n")
		git(t, dir, "merge", "--quiet", "--no-ff", "--no-edit", "--no-gpg-sign", "zij")
		git(t, dir, "switch", "--quiet", "main")
		commit(t, dir, "main.txt", "main\n")
		git(t, dir, "switch", "--quiet", "werk")
		git(t, dir, "config", "rebase.rebaseMerges", "true")

		if err := NewRunner().Rebase(context.Background(), dir, "main"); err != nil {
			t.Fatal(err)
		}

		if merges := trim(git(t, dir, "rev-list", "--merges", "main..HEAD")); merges == "" {
			t.Error("de merge is niet opnieuw opgebouwd")
		}
	})
}
