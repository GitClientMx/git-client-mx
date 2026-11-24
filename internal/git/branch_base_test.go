package git

import (
	"context"
	"testing"
)

func TestAgainstHeadCountsEveryBranchAndDeleteRemoteBranchRemovesIt(t *testing.T) {
	t.Parallel()

	remote := t.TempDir()
	git(t, remote, "init", "--quiet", "--bare", "--initial-branch=main")
	dir := newRepo(t)
	commit(t, dir, "a.txt", "een\n")
	git(t, dir, "remote", "add", "origin", remote)
	git(t, dir, "push", "--quiet", "--set-upstream", "origin", "main")
	git(t, dir, "branch", "klaar")
	git(t, dir, "checkout", "--quiet", "-b", "bezig")
	commit(t, dir, "b.txt", "bee\n")
	git(t, dir, "push", "--quiet", "origin", "bezig")
	git(t, dir, "checkout", "--quiet", "main")
	commit(t, dir, "c.txt", "cee\n")

	runner := NewRunner()
	ctx := context.Background()

	counts, err := runner.AgainstHead(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := counts["bezig"]; got != (BaseCount{Ahead: 1, Behind: 1}) {
		t.Errorf("bezig = %+v, want 1 ahead and 1 behind", got)
	}
	if got := counts["klaar"]; got != (BaseCount{Ahead: 0, Behind: 1}) {
		t.Errorf("klaar = %+v, want merged and 1 behind", got)
	}
	if got := counts["origin/main"]; got != (BaseCount{Ahead: 0, Behind: 1}) {
		t.Errorf("origin/main = %+v, want 1 behind", got)
	}
	if got := counts["origin/bezig"]; got.Ahead != 1 {
		t.Errorf("origin/bezig = %+v, want 1 ahead", got)
	}

	if err := runner.DeleteRemoteBranch(ctx, dir, "origin", "bezig"); err != nil {
		t.Fatal(err)
	}
	if out := trim(git(t, remote, "branch", "--list", "bezig")); out != "" {
		t.Errorf("bezig is still on the remote: %q", out)
	}
	if out := trim(git(t, dir, "branch", "--remotes", "--list", "origin/bezig")); out != "" {
		t.Errorf("origin/bezig is still here: %q", out)
	}
	if err := runner.DeleteRemoteBranch(ctx, dir, "-x", "bezig"); err == nil {
		t.Error("DeleteRemoteBranch refuses an option as remote")
	}
}
