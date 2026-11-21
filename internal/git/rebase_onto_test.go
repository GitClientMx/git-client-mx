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
